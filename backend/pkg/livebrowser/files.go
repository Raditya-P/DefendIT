package livebrowser

import (
	"archive/tar"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/docker"
	"defendit/pkg/flowfiles"
	"defendit/pkg/graph/model"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/moby/moby/client"
	"github.com/sirupsen/logrus"
)

const (
	maxFileBytes   = 50 << 20
	maxFlowBytes   = 500 << 20
	maxFlowFiles   = 500
	maxUploadBytes = 20 << 20
	maxDownloads   = 100
)

const (
	downloadsDir   = "downloads"
	screenshotsDir = "screenshots"
	pdfDir         = "pdf"
)

var errTooLarge = fmt.Errorf("the file is larger than %d MB", maxFileBytes>>20)

type download struct {
	name     string
	url      string
	state    string
	received float64
}

type FileRequest struct {
	Action   string
	Ref      string
	Path     string
	FullPage bool
}

// Origin is the task an agent works on, under which its screenshots are listed.
type Origin struct {
	TaskID    *int64
	SubtaskID *int64
}

// storeFile keeps content with the files of the flow under browser/<dir>/ and copies it to
// /work of the sandbox. It returns the path of the file in the flow's file list.
func (s *Session) storeFile(ctx context.Context, dir, name string, content io.Reader) (string, error) {
	s.m.filesMx.Lock()
	defer s.m.filesMx.Unlock()

	root := filepath.Join(flowfiles.FlowDataDir(s.m.cfg.DataDir, uint64(s.flowID)), flowfiles.BrowserDirName)
	var total int64
	count := 0
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			total += info.Size()
			count++
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("failed to measure the stored files: %w", err)
	}
	if count >= maxFlowFiles || total >= maxFlowBytes {
		return "", fmt.Errorf("the browser files of this flow reached their limit of %d files or %d MB: delete some",
			maxFlowFiles, maxFlowBytes>>20)
	}

	if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
		return "", fmt.Errorf("failed to create the directory: %w", err)
	}
	file, name, err := createUnique(filepath.Join(root, dir), name)
	if err != nil {
		return "", err
	}
	local := filepath.Join(root, dir, name)
	limit := min(int64(maxFileBytes), maxFlowBytes-total)
	written, err := io.Copy(file, io.LimitReader(content, limit+1))
	err = errors.Join(err, file.Close())
	if err == nil && written > limit {
		err = errTooLarge
	}
	if err != nil {
		_ = os.Remove(local)
		return "", fmt.Errorf("failed to store %s: %w", name, err)
	}

	relative := path.Join(flowfiles.BrowserDirName, dir, name)
	s.m.publisher(s.userID, s.flowID).FlowFileAdded(ctx, &model.FlowFile{
		ID: flowfiles.ID(relative), FlowID: s.flowID, Name: name, Path: relative,
		Size: int(written), ModifiedAt: time.Now(),
	})
	if err := s.m.copyToSandbox(ctx, s.flowID, local, relative); err != nil {
		logrus.WithError(err).WithField("flow_id", s.flowID).Debug("a browser file was not copied to the sandbox")
	}
	return relative, nil
}

func createUnique(dir, name string) (*os.File, string, error) {
	name, err := flowfiles.SanitizeFileName(name)
	if err != nil {
		name = "file"
	}
	ext := filepath.Ext(name)
	if len(ext) > 20 {
		ext = ""
	}
	stem := clipName(strings.TrimSuffix(name, ext), 120)
	for i := 1; i <= maxFlowFiles+1; i++ {
		candidate := stem + ext
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		file, err := os.OpenFile(filepath.Join(dir, candidate), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", fmt.Errorf("failed to create %s: %w", candidate, err)
		}
		return file, candidate, nil
	}
	return nil, "", fmt.Errorf("too many files are named %s", name)
}

func clipName(name string, size int) string {
	part, _ := window(name, 0, size)
	return part
}

func (m *Manager) sandbox(flowID int64) string {
	return fmt.Sprintf("%s%s%d", m.cfg.TenantPrefix(), docker.PrimaryTerminalNamePrefix, flowID)
}

func (m *Manager) copyToSandbox(ctx context.Context, flowID int64, local, relative string) error {
	if m.docker == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	name := m.sandbox(flowID)
	running, err := m.docker.IsContainerRunning(ctx, name)
	if err != nil || !running {
		return err
	}

	reader, writer := io.Pipe()
	go func() {
		writer.CloseWithError(flowfiles.WriteFilesTar(writer, []flowfiles.TarEntry{{LocalPath: local, TarPath: relative}}))
	}()
	defer reader.Close()
	return m.docker.CopyToContainer(ctx, name, docker.WorkFolderPathInContainer, reader, client.CopyToContainerOptions{})
}

// sandboxFile reads one regular file of the sandbox of the flow.
func (m *Manager) sandboxFile(ctx context.Context, flowID int64, filePath string) ([]byte, error) {
	if m.docker == nil {
		return nil, errors.New("the flow has no sandbox")
	}
	if !path.IsAbs(filePath) {
		filePath = path.Join(docker.WorkFolderPathInContainer, filePath)
	}
	stream, stat, err := m.docker.CopyFromContainer(ctx, m.sandbox(flowID), filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s from the sandbox: %w", filePath, err)
	}
	defer stream.Close()
	if !stat.Mode.IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", filePath)
	}
	if stat.Size > maxUploadBytes {
		return nil, fmt.Errorf("%s is larger than %d MB", filePath, maxUploadBytes>>20)
	}

	archive := tar.NewReader(stream)
	header, err := archive.Next()
	if err != nil || header.Typeflag != tar.TypeReg {
		return nil, fmt.Errorf("failed to read %s from the sandbox", filePath)
	}
	return io.ReadAll(io.LimitReader(archive, maxUploadBytes))
}

// File takes a screenshot or a PDF of the current tab, uploads a file of the sandbox into a
// file field, or lists the downloads.
func (s *Session) File(ctx context.Context, req FileRequest) (Result, error) {
	t, err := s.current()
	if err != nil {
		return Result{}, err
	}

	var note string
	switch req.Action {
	case "screenshot":
		note, err = s.screenshot(ctx, t, req.FullPage)
	case "pdf":
		var data []byte
		err = t.run(ctx, func(ctx context.Context) error {
			res, err := cdp.Call(ctx, t.target, page.PrintToPDF, page.PrintToPDFParams{PrintBackground: ptr(true)})
			if err == nil {
				data = res.Data
			}
			return err
		})
		if err == nil {
			var stored string
			stored, err = s.storeFile(ctx, pdfDir, fileStem(t)+".pdf", bytes.NewReader(data))
			note = "Printed the page to " + stored + " (in the sandbox: " + sandboxPath(stored) + ")."
		}
	case "upload":
		var data []byte
		data, err = s.m.sandboxFile(ctx, s.flowID, req.Path)
		if err == nil {
			name := path.Base(req.Path)
			kind := mime.TypeByExtension(path.Ext(name))
			if kind == "" {
				kind = "application/octet-stream"
			}
			err = t.run(ctx, func(ctx context.Context) error {
				return t.eval(ctx, "upload", map[string]any{
					"ref": req.Ref, "name": name, "type": kind, "data": base64.StdEncoding.EncodeToString(data),
				}, nil)
			})
			note = fmt.Sprintf("Put %s (%d bytes) into %s. Submit the form to send it.", name, len(data), req.Ref)
		}
	case "downloads":
		return Result{Note: "Downloads of this session.", Page: s.downloadList()}, nil
	default:
		return Result{}, fmt.Errorf("unknown file action %q: use screenshot, pdf, upload or downloads", req.Action)
	}
	if errors.Is(err, errDialogOpen) {
		return s.describeDialog(t), nil
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Note: note, Page: s.tabLine(t)}, nil
}

func sandboxPath(stored string) string { return path.Join(docker.WorkFolderPathInContainer, stored) }

func fileStem(t *tab) string {
	address, _ := t.address()
	address = t.s.secrets.redact(address)
	_, rest, found := strings.Cut(address, "://")
	if found {
		address = rest
	}
	address, _, _ = strings.Cut(address, "?")
	stem := strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, strings.Trim(address, "/"))
	if stem == "" {
		stem = "page"
	}
	return clipName(stem, 80) + "-" + time.Now().UTC().Format("150405")
}

func (s *Session) capture(ctx context.Context, t *tab, full bool) ([]byte, error) {
	var data []byte
	err := t.run(ctx, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, commandTimeout)
		defer cancel()
		res, err := cdp.Call(ctx, t.target, page.CaptureScreenshot, page.CaptureScreenshotParams{
			Format: page.CaptureScreenshotFormatPng, CaptureBeyondViewport: &full,
		})
		if err == nil {
			data = res.Data
		}
		return err
	})
	return data, err
}

func (s *Session) screenshot(ctx context.Context, t *tab, full bool) (string, error) {
	data, err := s.capture(ctx, t, full)
	if err != nil {
		return "", err
	}
	if err := s.listScreenshot(ctx, t, data); err != nil {
		return "", err
	}
	stored, err := s.storeFile(ctx, screenshotsDir, fileStem(t)+".png", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	return "Took a screenshot: it is in the Screenshots tab and at " + sandboxPath(stored) + " in the sandbox.", nil
}

// keepScreenshot records in the Screenshots tab what an agent arrived at.
func (s *Session) keepScreenshot(ctx context.Context, t *tab) {
	if address, _ := t.address(); address == blankPage {
		return
	}
	data, err := s.capture(ctx, t, false)
	if err == nil {
		err = s.listScreenshot(ctx, t, data)
	}
	if err != nil {
		logrus.WithError(err).WithField("flow_id", s.flowID).Debug("failed to keep a screenshot of the live browser")
	}
}

func (s *Session) listScreenshot(ctx context.Context, t *tab, data []byte) error {
	dir := filepath.Join(s.m.cfg.DataDir, "screenshots", fmt.Sprintf("flow-%d", s.flowID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create the screenshot directory: %w", err)
	}
	name := "live-" + randomName() + ".png"
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		return fmt.Errorf("failed to write the screenshot: %w", err)
	}
	address, _ := t.address()
	row, err := s.m.db.CreateScreenshot(ctx, database.CreateScreenshotParams{
		Name:      name,
		Url:       s.secrets.redact(address),
		FlowID:    s.flowID,
		TaskID:    nullID(s.origin.TaskID),
		SubtaskID: nullID(s.origin.SubtaskID),
	})
	if err != nil {
		return fmt.Errorf("failed to record the screenshot: %w", err)
	}
	s.m.publisher(s.userID, s.flowID).ScreenshotAdded(ctx, row)
	return nil
}

func nullID(id *int64) sql.NullInt64 {
	if id == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *id, Valid: true}
}

// setupDownloads lets the browser save to a directory that this process shares with it.
func (s *Session) setupDownloads(ctx context.Context) error {
	connected := chromedp.FromContext(s.ctx).Browser
	params := browser.SetDownloadBehaviorParams{
		Behavior: browser.SetDownloadBehaviorBehaviorDeny, BrowserContextID: s.context, EventsEnabled: ptr(true),
	}

	var setupErr error
	if shared := s.m.cfg.LiveBrowserDownloadsDir; shared != "" {
		dir := filepath.Join(shared, randomName())
		// The browser runs as another user.
		if setupErr = errors.Join(os.MkdirAll(dir, 0o777), os.Chmod(dir, 0o777)); setupErr == nil {
			s.downDir = dir
			params.Behavior, params.DownloadPath = browser.SetDownloadBehaviorBehaviorAllowAndName, dir
		}
	}

	_, err := cdp.Call(ctx, connected, browser.SetDownloadBehavior, params)
	return errors.Join(setupErr, err)
}

func (s *Session) removeDownloads() {
	if s.downDir != "" {
		_ = os.RemoveAll(s.downDir)
	}
}

func (s *Session) downloadStarted(e *browser.EventDownloadWillBegin) {
	s.mx.Lock()
	defer s.mx.Unlock()
	if !s.ownsFrame(e.FrameID) {
		return
	}
	state := "in progress"
	if s.downDir == "" {
		state = "refused: downloads are not set up (LIVE_BROWSER_DOWNLOADS_DIR)"
	}
	if len(s.downloads) >= maxDownloads {
		return
	}
	s.downloads[e.GUID] = &download{name: e.SuggestedFilename, url: e.URL, state: state}
}

// ownsFrame tells the downloads of this session from those of others: the events of the browser
// reach every listener. The caller holds s.mx.
func (s *Session) ownsFrame(frame cdp.FrameID) bool {
	for _, t := range s.tabs {
		t.mx.Lock()
		_, ok := t.frames[frame]
		t.mx.Unlock()
		if ok {
			return true
		}
	}
	return false
}

func (s *Session) downloadProgressed(e *browser.EventDownloadProgress) {
	s.mx.Lock()
	d, ok := s.downloads[e.GUID]
	if !ok || d.state != "in progress" {
		s.mx.Unlock()
		return
	}
	d.received = e.ReceivedBytes
	cancel := e.ReceivedBytes > maxFileBytes || e.TotalBytes > maxFileBytes
	switch {
	case cancel:
		d.state = "cancelled: " + errTooLarge.Error()
	case e.State == browser.DownloadProgressStateCanceled:
		d.state = "cancelled"
	case e.State == browser.DownloadProgressStateCompleted:
		d.state = "storing"
		go s.keepDownload(e.GUID, d)
	}
	s.mx.Unlock()

	if cancel {
		go func() {
			ctx, done := context.WithTimeout(s.ctx, commandTimeout)
			defer done()
			_, _ = cdp.Call(ctx, chromedp.FromContext(s.ctx).Browser, browser.CancelDownload,
				browser.CancelDownloadParams{GUID: e.GUID, BrowserContextID: s.context})
		}()
	}
}

// keepDownload moves a finished download to the files of the flow. The browser is not trusted
// with what lies in the shared directory, so only a regular file inside it is read.
func (s *Session) keepDownload(guid string, d *download) {
	stored, err := func() (string, error) {
		root, err := os.OpenRoot(s.downDir)
		if err != nil {
			return "", err
		}
		defer root.Close()
		defer func() { _ = root.RemoveAll(guid) }()

		info, err := root.Lstat(guid)
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("the downloaded file is not there")
		}
		if info.Size() > maxFileBytes {
			return "", errTooLarge
		}
		file, err := root.Open(guid)
		if err != nil {
			return "", err
		}
		defer file.Close()

		return s.storeFile(context.WithoutCancel(s.ctx), downloadsDir, d.name, file)
	}()

	s.mx.Lock()
	defer s.mx.Unlock()
	if err != nil {
		d.state = "failed: " + err.Error()
		s.notes = append(s.notes, fmt.Sprintf("A download failed: %v", err))
		return
	}
	d.state = "stored at " + sandboxPath(stored)
	s.notes = append(s.notes, "A file was downloaded to "+sandboxPath(stored)+".")
}

func (s *Session) downloadList() string {
	s.mx.Lock()
	defer s.mx.Unlock()
	lines := make([]string, 0, len(s.downloads))
	for _, d := range s.downloads {
		lines = append(lines, fmt.Sprintf("%s: %s (%d bytes) from %s",
			clipText(d.name, 120), d.state, int64(d.received), clipText(d.url, 200)))
	}
	slices.Sort(lines)
	if len(lines) == 0 {
		return "(none)"
	}
	return strings.Join(lines, "\n")
}
