package artifacts

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/graph/subscriptions"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
)

const testFlow, testUser = int64(7), int64(3)

// dirSandbox is a container whose /work is a local directory: commands really run there, so the shell
// scripts are tested with a real find and stat.
type dirSandbox struct {
	work string

	mx       sync.Mutex
	stopped  bool
	commands map[string][]string
	copies   []string
}

func (d *dirSandbox) local(p string) string {
	if p == "/work" || strings.HasPrefix(p, "/work/") {
		return d.work + strings.TrimPrefix(p, "/work")
	}
	return p
}

func (d *dirSandbox) IsContainerRunning(ctx context.Context, _ string) (bool, error) {
	d.mx.Lock()
	defer d.mx.Unlock()
	return !d.stopped, ctx.Err()
}

func (d *dirSandbox) ContainerExecCreate(
	ctx context.Context, _ string, options client.ExecCreateOptions,
) (client.ExecCreateResult, error) {
	d.mx.Lock()
	defer d.mx.Unlock()
	if d.commands == nil {
		d.commands = map[string][]string{}
	}
	id := strconv.Itoa(len(d.commands))
	d.commands[id] = options.Cmd
	return client.ExecCreateResult{ID: id}, ctx.Err()
}

func (d *dirSandbox) ContainerExecAttach(
	ctx context.Context, id string, _ client.ExecAttachOptions,
) (client.HijackedResponse, error) {
	d.mx.Lock()
	command := append([]string(nil), d.commands[id]...)
	d.mx.Unlock()
	for i := 4; i < len(command); i++ {
		command[i] = d.local(command[i])
	}

	out, err := exec.CommandContext(ctx, command[0], command[1:]...).Output()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return client.HijackedResponse{}, err
	}
	out = bytes.ReplaceAll(out, []byte(d.work+"/"), []byte("/work/"))

	frame := make([]byte, 8, 8+len(out))
	frame[0] = 1
	binary.BigEndian.PutUint32(frame[4:], uint32(len(out)))
	conn, _ := net.Pipe()

	return client.HijackedResponse{Conn: conn, Reader: bufio.NewReader(bytes.NewReader(append(frame, out...)))}, ctx.Err()
}

func (d *dirSandbox) ContainerExecInspect(context.Context, string) (client.ExecInspectResult, error) {
	return client.ExecInspectResult{}, nil
}

func (d *dirSandbox) CopyFromContainer(
	ctx context.Context, _ string, src string,
) (io.ReadCloser, container.PathStat, error) {
	d.mx.Lock()
	d.copies = append(d.copies, src)
	d.mx.Unlock()

	local := d.local(src)
	var out bytes.Buffer
	archive := tar.NewWriter(&out)
	err := filepath.WalkDir(local, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		name := path.Join(path.Base(src), strings.TrimPrefix(p, local))
		if err := archive.WriteHeader(&tar.Header{
			Typeflag: tar.TypeReg, Name: name, Size: int64(len(data)), Mode: int64(info.Mode().Perm()), ModTime: info.ModTime(),
		}); err != nil {
			return err
		}
		_, err = archive.Write(data)
		return err
	})
	if err == nil {
		err = archive.Close()
	}
	if err == nil {
		err = ctx.Err()
	}

	return io.NopCloser(&out), container.PathStat{}, err
}

func (d *dirSandbox) CopyToContainer(
	ctx context.Context, _ string, dst string, content io.Reader, _ client.CopyToContainerOptions,
) error {
	reader := tar.NewReader(content)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		target := filepath.Join(d.local(dst), header.Name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		data, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, data, fs.FileMode(header.Mode)); err != nil {
			return err
		}
		if err := os.Chtimes(target, header.ModTime, header.ModTime); err != nil {
			return err
		}
	}
}

func (d *dirSandbox) write(t *testing.T, name, content string) {
	t.Helper()
	target := filepath.Join(d.work, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.WriteFile(target, []byte(content), 0o644))
}

type flowDB struct {
	gone       bool
	containers []database.Container
}

func (f *flowDB) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	return database.Flow{ID: id, UserID: testUser}, ctx.Err()
}

func (f *flowDB) GetFlowPrimaryContainer(ctx context.Context, flowID int64) (database.Container, error) {
	if f.gone {
		return database.Container{}, sql.ErrNoRows
	}
	return database.Container{
		ID: 1, FlowID: flowID, Type: database.ContainerTypePrimary, Status: database.ContainerStatusRunning,
		LocalID: sql.NullString{String: "box", Valid: true},
	}, ctx.Err()
}

func (f *flowDB) GetContainers(ctx context.Context) ([]database.Container, error) {
	return f.containers, ctx.Err()
}

type rig struct {
	sandbox *dirSandbox
	db      *flowDB
	events  subscriptions.SubscriptionsController
	saver   *Saver
	stored  string
}

func newRig(t *testing.T, change ...func(*config.Config)) rig {
	t.Helper()
	cfg := &config.Config{
		DataDir: t.TempDir(), ArtifactsAutosaveEnabled: true,
		ArtifactsMaxFileMB: 1, ArtifactsMaxFlowMB: 2, ArtifactsMaxFiles: 100,
	}
	for _, apply := range change {
		apply(cfg)
	}
	sandbox, db := &dirSandbox{work: t.TempDir()}, &flowDB{}
	events := subscriptions.NewSubscriptionsController()

	return rig{
		sandbox: sandbox, db: db, events: events, saver: NewSaver(cfg, sandbox, db, events),
		stored: filepath.Join(cfg.DataDir, "flow-7-data"),
	}
}

func (r rig) save(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, r.saver.SaveNow(ctx, testFlow))
}

// autosave waits for the background save it asks for.
func (r rig) autosave(t *testing.T, taskID, subtaskID *int64) {
	t.Helper()
	before, err := r.saver.Status(testFlow)
	require.NoError(t, err)
	r.saver.SaveLater(testFlow, taskID, subtaskID)
	require.Eventually(t, func() bool {
		status, err := r.saver.Status(testFlow)
		return err == nil && status.SavedAt != nil && (before.SavedAt == nil || status.SavedAt.After(*before.SavedAt))
	}, 30*time.Second, 10*time.Millisecond, "the background save did not finish")
}

func (r rig) saved(t *testing.T) []string {
	t.Helper()
	status, err := r.saver.Status(testFlow)
	require.NoError(t, err)
	paths := []string{}
	for _, file := range status.Files {
		paths = append(paths, strings.TrimPrefix(file.Path, "artifacts/"))
	}
	return paths
}

func (r rig) content(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.stored, "artifacts", name))
	require.NoError(t, err)
	return string(data)
}
