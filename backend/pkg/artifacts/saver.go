// Package artifacts keeps the files a flow makes in its sandbox: it copies what is new or changed under /work
// into the storage of the flow and puts it back into a sandbox that has to be created again.
package artifacts

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/docker"
	"defendit/pkg/flowfiles"
	"defendit/pkg/graph/model"
	"defendit/pkg/graph/subscriptions"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"github.com/sirupsen/logrus"
)

const (
	// manifestEvery is how many copied files a server stopping in the middle may have to copy again.
	manifestEvery = 50
	// backgroundLimit bounds one save nobody waits for, so a stuck daemon cannot pin the queue of a flow.
	backgroundLimit = 10 * time.Minute
	maxQueued       = 16
)

// ErrNoSandbox is a save asked for on a flow whose sandbox is gone.
var ErrNoSandbox = errors.New("the sandbox of the flow is gone")

// Sandbox is the part of the Docker client that saving and restoring files need.
type Sandbox interface {
	IsContainerRunning(ctx context.Context, containerID string) (bool, error)
	ContainerExecCreate(ctx context.Context, container string, config client.ExecCreateOptions) (client.ExecCreateResult, error)
	ContainerExecAttach(ctx context.Context, execID string, config client.ExecAttachOptions) (client.HijackedResponse, error)
	ContainerExecInspect(ctx context.Context, execID string) (client.ExecInspectResult, error)
	CopyToContainer(ctx context.Context, containerID string, dstPath string, content io.Reader, options client.CopyToContainerOptions) error
	CopyFromContainer(ctx context.Context, containerID string, srcPath string) (io.ReadCloser, container.PathStat, error)
}

// Database is what the saver reads of the database.
type Database interface {
	GetFlow(ctx context.Context, id int64) (database.Flow, error)
	GetFlowPrimaryContainer(ctx context.Context, flowID int64) (database.Container, error)
}

// Limits bound what one flow keeps.
type Limits struct {
	MaxFileBytes int64
	MaxFlowBytes int64
	MaxFiles     int
}

// Saver serializes every change to the saved files of a flow.
type Saver struct {
	sandbox   Sandbox
	db        Database
	publisher subscriptions.SubscriptionsController
	dataDir   string
	limits    Limits
	automatic bool

	mx    sync.Mutex
	flows map[int64]*flowQueue
}

type flowQueue struct {
	// busy is held while the files of the flow are read or written.
	busy    chan struct{}
	pending []Origin
	running bool
}

func NewSaver(
	cfg *config.Config, sandbox Sandbox, db Database, publisher subscriptions.SubscriptionsController,
) *Saver {
	return &Saver{
		sandbox:   sandbox,
		db:        db,
		publisher: publisher,
		dataDir:   cfg.DataDir,
		limits: Limits{
			MaxFileBytes: int64(cfg.ArtifactsMaxFileMB) << 20,
			MaxFlowBytes: int64(cfg.ArtifactsMaxFlowMB) << 20,
			MaxFiles:     cfg.ArtifactsMaxFiles,
		},
		automatic: cfg.ArtifactsAutosaveEnabled,
		flows:     make(map[int64]*flowQueue),
	}
}

// Enabled reports whether files are saved without being asked for.
func (s *Saver) Enabled() bool { return s.automatic }

func (s *Saver) Limits() Limits { return s.limits }

func (s *Saver) queue(flowID int64) *flowQueue {
	s.mx.Lock()
	defer s.mx.Unlock()

	q, ok := s.flows[flowID]
	if !ok {
		q = &flowQueue{busy: make(chan struct{}, 1)}
		s.flows[flowID] = q
	}
	return q
}

func (s *Saver) lock(ctx context.Context, flowID int64) (func(), error) {
	q := s.queue(flowID)
	select {
	case q.busy <- struct{}{}:
		return func() { <-q.busy }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// SaveLater saves in the background and never blocks: the work of an agent must not wait for it or fail by it.
func (s *Saver) SaveLater(flowID int64, taskID, subtaskID *int64) {
	if !s.automatic {
		return
	}
	q := s.queue(flowID)

	s.mx.Lock()
	defer s.mx.Unlock()

	if len(q.pending) >= maxQueued {
		q.pending = q.pending[1:]
	}
	q.pending = append(q.pending, Origin{TaskID: taskID, SubtaskID: subtaskID})
	if !q.running {
		q.running = true
		go s.drain(flowID, q)
	}
}

func (s *Saver) drain(flowID int64, q *flowQueue) {
	for {
		s.mx.Lock()
		if len(q.pending) == 0 {
			q.running = false
			s.mx.Unlock()
			return
		}
		origin := q.pending[0]
		q.pending = q.pending[1:]
		s.mx.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), backgroundLimit)
		if err := s.saveCurrent(ctx, flowID, origin); err != nil && !errors.Is(err, ErrNoSandbox) {
			logrus.WithError(err).WithField("flow_id", flowID).Warn("failed to save the files of the sandbox")
		}
		cancel()
	}
}

func (s *Saver) saveCurrent(ctx context.Context, flowID int64, origin Origin) error {
	containerID, err := s.primaryContainer(ctx, flowID)
	if err != nil {
		return err
	}
	return s.save(ctx, flowID, containerID, origin, false)
}

// SaveNow saves on request of the user; unlike an automatic save it also brings back files the user deleted
// that the sandbox still holds.
func (s *Saver) SaveNow(ctx context.Context, flowID int64) error {
	containerID, err := s.primaryContainer(ctx, flowID)
	if err != nil {
		return err
	}
	return s.save(ctx, flowID, containerID, Origin{}, true)
}

func (s *Saver) primaryContainer(ctx context.Context, flowID int64) (string, error) {
	cnt, err := s.db.GetFlowPrimaryContainer(ctx, flowID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoSandbox
	}
	if err != nil {
		return "", fmt.Errorf("failed to get the sandbox of flow %d: %w", flowID, err)
	}
	if cnt.Status == database.ContainerStatusDeleted || !cnt.LocalID.Valid {
		return "", ErrNoSandbox
	}
	return cnt.LocalID.String, nil
}

func (s *Saver) openRoot(flowID int64) (*os.Root, error) {
	dir := flowfiles.FlowDataDir(s.dataDir, uint64(flowID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create the storage of the flow: %w", err)
	}
	return os.OpenRoot(dir)
}

type saving struct {
	saver   *Saver
	flowID  int64
	userID  int64
	root    *os.Root
	list    manifest
	origin  Origin
	force   bool
	bytes   int64
	count   int
	unsaved int
}

func (s *Saver) save(ctx context.Context, flowID int64, containerID string, origin Origin, force bool) error {
	unlock, err := s.lock(ctx, flowID)
	if err != nil {
		return err
	}
	defer unlock()

	flow, err := s.db.GetFlow(ctx, flowID)
	if err != nil {
		return fmt.Errorf("failed to get flow %d: %w", flowID, err)
	}

	running, err := s.sandbox.IsContainerRunning(ctx, containerID)
	if err != nil {
		return fmt.Errorf("failed to inspect the sandbox: %w", err)
	}

	root, err := s.openRoot(flowID)
	if err != nil {
		return err
	}
	defer root.Close()

	// Whatever is left there is the half of a copy that a stop interrupted.
	if err := root.RemoveAll(stagingDir); err != nil {
		return fmt.Errorf("failed to clear the staging directory: %w", err)
	}
	if err := root.MkdirAll(stagingDir, 0o755); err != nil {
		return fmt.Errorf("failed to create the staging directory: %w", err)
	}

	run := &saving{
		saver: s, flowID: flowID, userID: flow.UserID, root: root,
		list: readManifest(root), origin: origin, force: force,
	}
	for rel := range run.list.Files {
		if info, err := root.Lstat(savedPath(rel)); err == nil && info.Mode().IsRegular() {
			run.bytes += info.Size()
			run.count++
		}
	}
	run.list.Skipped, run.list.SkippedMore = nil, 0

	if running {
		err = run.fromRunning(ctx, containerID)
	} else {
		err = run.fromStopped(ctx, containerID)
	}
	if err == nil {
		now := time.Now().UTC()
		run.list.SavedAt = &now
	}

	return errors.Join(err, writeManifest(root, run.list))
}

func savedPath(rel string) string { return flowfiles.ArtifactsDirName + "/" + rel }

func (r *saving) fromRunning(ctx context.Context, containerID string) error {
	listing, err := scanRunning(ctx, r.saver.sandbox, containerID)
	if err != nil {
		return err
	}
	for _, skipped := range listing.skipped {
		r.list.skip(skipped.Path, skipped.Size, skipped.Reason)
	}
	if listing.truncated {
		r.list.skip("", 0, "/work holds too many files to list all of them")
	}

	for _, file := range listing.files {
		if err := ctx.Err(); err != nil {
			return err
		}
		previous, known := r.list.Files[file.rel]
		if known && previous.Stamp == file.stamp && !(r.force && !r.exists(file.rel)) {
			continue
		}
		if !r.admit(file) {
			continue
		}
		if err := r.copyFrom(ctx, containerID, file); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logrus.WithContext(ctx).WithError(err).WithFields(logrus.Fields{"flow_id": r.flowID, "path": file.rel}).
				Warn("failed to save a file of the sandbox")
			r.list.skip(file.rel, file.size, "it could not be copied")
		}
	}

	return nil
}

func (r *saving) fromStopped(ctx context.Context, containerID string) error {
	var listing scan
	err := walkArchive(ctx, r.saver.sandbox, containerID, &listing, func(file found, content io.Reader) error {
		previous, known := r.list.Files[file.rel]
		if known && previous.Size == file.size && previous.ModTime == file.modTime {
			return nil
		}
		if !r.admit(file) {
			return nil
		}
		if err := r.store(ctx, file, content); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r.list.skip(file.rel, file.size, "it could not be copied")
		}
		return nil
	})
	for _, skipped := range listing.skipped {
		r.list.skip(skipped.Path, skipped.Size, skipped.Reason)
	}
	return err
}

func (r *saving) exists(rel string) bool {
	info, err := r.root.Lstat(savedPath(rel))
	return err == nil && info.Mode().IsRegular()
}

// admit holds a file against the limits and the files already saved, and notes why it does not fit.
func (r *saving) admit(file found) bool {
	limits := r.saver.limits

	var replaced int64
	info, err := r.root.Lstat(savedPath(file.rel))
	exists := err == nil && info.Mode().IsRegular()
	if exists {
		replaced = info.Size()
	}

	var reason string
	switch {
	case file.size > limits.MaxFileBytes:
		reason = "it is larger than the limit of " + megabytes(limits.MaxFileBytes) + " for one file"
	case r.bytes-replaced+file.size > limits.MaxFlowBytes:
		reason = "the flow would keep more than " + megabytes(limits.MaxFlowBytes)
	case !exists && r.count >= limits.MaxFiles:
		reason = "the flow already keeps " + strconv.Itoa(limits.MaxFiles) + " files"
	case err == nil && info.IsDir():
		reason = "a folder of the same name is already saved"
	case errors.Is(err, fs.ErrNotExist):
		return true
	case err != nil:
		reason = "a file of the same name as one of its folders is already saved"
	default:
		return true
	}
	r.list.skip(file.rel, file.size, reason)

	return false
}

func megabytes(size int64) string { return strconv.FormatInt(size>>20, 10) + " MB" }

func (r *saving) copyFrom(ctx context.Context, containerID string, file found) error {
	stream, _, err := r.saver.sandbox.CopyFromContainer(ctx, containerID, path.Join(docker.WorkFolderPathInContainer, file.rel))
	if err != nil {
		return err
	}
	defer stream.Close()

	reader := tar.NewReader(stream)
	header, err := reader.Next()
	if err != nil {
		return fmt.Errorf("failed to read the copy: %w", err)
	}
	// The file may have become a link or grown since it was listed.
	if header.Typeflag != tar.TypeReg || path.Base(header.Name) != path.Base(file.rel) {
		return errors.New("it is no longer a regular file")
	}
	if header.Size != file.size {
		return errors.New("it changed while it was copied")
	}

	return r.store(ctx, file, reader)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// store writes beside the saved files and renames into them, so that no half of a file is ever listed. os.Root
// keeps every path below the storage of the flow, whatever the sandbox named it.
func (r *saving) store(ctx context.Context, file found, content io.Reader) error {
	name := make([]byte, 12)
	if _, err := rand.Read(name); err != nil {
		return err
	}
	temp := stagingDir + "/" + hex.EncodeToString(name)

	out, err := r.root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = r.root.Remove(temp) }()

	sum := sha256.New()
	_, err = io.CopyN(io.MultiWriter(out, sum), contextReader{ctx, content}, file.size)
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	digest := hex.EncodeToString(sum.Sum(nil))

	target := savedPath(file.rel)
	previous, known := r.list.Files[file.rel]
	entry := Entry{
		Size: file.size, ModTime: file.modTime, Stamp: file.stamp, SHA256: digest, Mode: file.mode,
		TaskID: r.origin.TaskID, SubtaskID: r.origin.SubtaskID, SavedAt: time.Now().UTC(),
	}

	info, statErr := r.root.Lstat(target)
	exists := statErr == nil && info.Mode().IsRegular()
	// Only its state changed, as after a restore: it stays with the work that wrote its content.
	if known && exists && previous.SHA256 == digest {
		entry.TaskID, entry.SubtaskID, entry.SavedAt = previous.TaskID, previous.SubtaskID, previous.SavedAt
		r.list.Files[file.rel] = entry
		return nil
	}

	if err := r.root.MkdirAll(path.Dir(target), 0o755); err != nil {
		return err
	}
	when := time.Unix(file.modTime, 0)
	if err := r.root.Chtimes(temp, when, when); err != nil {
		return err
	}
	if err := r.root.Rename(temp, target); err != nil {
		return err
	}
	r.list.Files[file.rel] = entry

	if exists {
		r.bytes += file.size - info.Size()
	} else {
		r.bytes += file.size
		r.count++
	}
	r.publish(ctx, file, exists)

	r.unsaved++
	if r.unsaved >= manifestEvery {
		r.unsaved = 0
		return writeManifest(r.root, r.list)
	}

	return nil
}

func (r *saving) publish(ctx context.Context, file found, updated bool) {
	cached := savedPath(file.rel)
	announced := &model.FlowFile{
		ID:         flowfiles.ID(cached),
		Name:       flowfiles.BaseName(cached),
		Path:       cached,
		Size:       int(file.size),
		ModifiedAt: time.Unix(file.modTime, 0),
	}
	publisher := r.saver.publisher.NewFlowPublisher(r.userID, r.flowID)
	if updated {
		publisher.FlowFileUpdated(ctx, announced)
	} else {
		publisher.FlowFileAdded(ctx, announced)
	}
}

// File is one saved file that still exists, with the path it has among the files of the flow.
type File struct {
	Path string
	Entry
}

// Status is what the user is told about the saved files of a flow.
type Status struct {
	Files       []File
	Skipped     []Skipped
	SkippedMore int
	SavedAt     *time.Time
}

// Status reads without waiting for a running save: the manifest is replaced in one step.
func (s *Saver) Status(flowID int64) (Status, error) {
	root, err := os.OpenRoot(flowfiles.FlowDataDir(s.dataDir, uint64(flowID)))
	if errors.Is(err, fs.ErrNotExist) {
		return Status{}, nil
	}
	if err != nil {
		return Status{}, err
	}
	defer root.Close()

	list := readManifest(root)
	status := Status{Skipped: list.Skipped, SkippedMore: list.SkippedMore, SavedAt: list.SavedAt}
	for rel, entry := range list.Files {
		if info, err := root.Lstat(savedPath(rel)); err == nil && info.Mode().IsRegular() {
			status.Files = append(status.Files, File{Path: savedPath(rel), Entry: entry})
		}
	}
	slices.SortFunc(status.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })

	return status, nil
}
