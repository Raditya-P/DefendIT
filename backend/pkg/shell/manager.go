// Package shell runs the terminals users open in the sandboxes of their flows. A terminal belongs to the
// server: it goes on without a browser and replays its last output to whoever comes back.
package shell

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/moby/moby/client"
	"github.com/sirupsen/logrus"
)

const (
	MaxPerFlow = 8
	// BufferSize is how much output a terminal replays.
	BufferSize = 1 << 20
	MaxTitle   = 60

	maxColumns = 1000
	maxRows    = 500
	// markerName is set in the environment of a shell and inherited by all it starts; it is how the processes
	// of one terminal are found again.
	markerName = "DEFENDIT_SHELL"

	closeLimit = 15 * time.Second
)

var (
	ErrNotFound  = errors.New("terminal not found")
	ErrTooMany   = errors.New("the flow already has the highest number of terminals")
	ErrNoSandbox = errors.New("the sandbox of the flow is not running")
	ErrTitle     = errors.New("a title must have 1 to 60 printable characters")
)

// Execer runs commands in a sandbox.
type Execer interface {
	IsContainerRunning(ctx context.Context, containerID string) (bool, error)
	ContainerExecCreate(ctx context.Context, container string, config client.ExecCreateOptions) (client.ExecCreateResult, error)
	ContainerExecAttach(ctx context.Context, execID string, config client.ExecAttachOptions) (client.HijackedResponse, error)
}

// Sandbox is the part of the Docker client a terminal needs.
type Sandbox interface {
	Execer
	ContainerExecInspect(ctx context.Context, execID string) (client.ExecInspectResult, error)
	ContainerExecResize(ctx context.Context, execID string, rows, cols uint) error
}

// Info describes one open terminal.
type Info struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

// Manager holds the open terminals of every flow.
type Manager struct {
	sandbox Sandbox

	mx    sync.Mutex
	flows map[int64][]*Terminal
	// opening counts the terminals being started, which hold their slot before they are listed.
	opening map[int64]int
}

func NewManager(sandbox Sandbox) *Manager {
	return &Manager{sandbox: sandbox, flows: make(map[int64][]*Terminal), opening: make(map[int64]int)}
}

// SandboxRunning tells whether a terminal could be opened in the container.
func (m *Manager) SandboxRunning(ctx context.Context, containerID string) (bool, error) {
	return m.sandbox.IsContainerRunning(ctx, containerID)
}

func cleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > MaxTitle ||
		!utf8.ValidString(title) || strings.ContainsFunc(title, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", ErrTitle
	}
	return title, nil
}

func clampSize(cols, rows uint) (uint, uint) {
	if cols == 0 || rows == 0 {
		return 80, 24
	}
	return min(cols, maxColumns), min(rows, maxRows)
}

func (m *Manager) reserve(flowID int64) (func(), error) {
	m.mx.Lock()
	defer m.mx.Unlock()

	if len(m.flows[flowID])+m.opening[flowID] >= MaxPerFlow {
		return nil, ErrTooMany
	}
	m.opening[flowID]++

	return func() {
		m.mx.Lock()
		defer m.mx.Unlock()
		if m.opening[flowID]--; m.opening[flowID] == 0 {
			delete(m.opening, flowID)
		}
	}, nil
}

func (m *Manager) nextTitle(flowID int64) string {
	for n := 1; ; n++ {
		title := fmt.Sprintf("Shell %d", n)
		if !slices.ContainsFunc(m.flows[flowID], func(t *Terminal) bool { return t.title == title }) {
			return title
		}
	}
}

// Open starts a shell in the running container of a flow. An empty title gets the next free number.
func (m *Manager) Open(
	ctx context.Context, flowID, userID int64, containerID, title string, cols, rows uint,
) (Info, error) {
	if title != "" {
		cleaned, err := cleanTitle(title)
		if err != nil {
			return Info{}, err
		}
		title = cleaned
	}

	release, err := m.reserve(flowID)
	if err != nil {
		return Info{}, err
	}
	defer release()

	running, err := m.sandbox.IsContainerRunning(ctx, containerID)
	if err != nil {
		return Info{}, fmt.Errorf("failed to inspect the sandbox: %w", err)
	}
	if !running {
		return Info{}, ErrNoSandbox
	}

	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return Info{}, err
	}
	id := hex.EncodeToString(random)
	cols, rows = clampSize(cols, rows)

	created, err := m.sandbox.ContainerExecCreate(ctx, containerID, client.ExecCreateOptions{
		Cmd:          []string{"sh", "-c", "command -v bash >/dev/null 2>&1 && exec bash -i; exec sh -i"},
		Env:          []string{"TERM=xterm-256color", "LANG=C.UTF-8", markerName + "=" + id},
		WorkingDir:   "/work",
		TTY:          true,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		ConsoleSize:  client.ConsoleSize{Height: rows, Width: cols},
	})
	if err != nil {
		return Info{}, fmt.Errorf("failed to create the shell: %w", err)
	}
	// The stream outlives the request that opens it.
	conn, err := m.sandbox.ContainerExecAttach(context.WithoutCancel(ctx), created.ID, client.ExecAttachOptions{
		TTY:         true,
		ConsoleSize: client.ConsoleSize{Height: rows, Width: cols},
	})
	if err != nil {
		return Info{}, fmt.Errorf("failed to start the shell: %w", err)
	}

	t := newTerminal(id, containerID, created.ID, conn, m.sandbox)
	t.flowID, t.userID = flowID, userID

	m.mx.Lock()
	if title == "" {
		title = m.nextTitle(flowID)
	}
	t.title = title
	t.createdAt = time.Now().UTC()
	m.flows[flowID] = append(m.flows[flowID], t)
	info := t.info()
	m.mx.Unlock()

	logrus.WithFields(logrus.Fields{"flow_id": flowID, "user_id": userID, "terminal": id}).Info("user terminal opened")

	go m.run(t)

	return info, nil
}

// run reads the terminal until its shell exits or its sandbox goes.
func (m *Manager) run(t *Terminal) {
	code := t.pump()
	m.remove(t)
	t.finish(code)

	logrus.WithFields(logrus.Fields{"flow_id": t.flowID, "user_id": t.userID, "terminal": t.id}).
		Info("user terminal closed")
}

func (m *Manager) remove(t *Terminal) bool {
	m.mx.Lock()
	defer m.mx.Unlock()

	list := m.flows[t.flowID]
	i := slices.Index(list, t)
	if i < 0 {
		return false
	}
	if list = slices.Delete(list, i, i+1); len(list) == 0 {
		delete(m.flows, t.flowID)
	} else {
		m.flows[t.flowID] = list
	}

	return true
}

// List returns the open terminals of a flow in the order they were opened.
func (m *Manager) List(flowID int64) []Info {
	m.mx.Lock()
	defer m.mx.Unlock()

	infos := make([]Info, 0, len(m.flows[flowID]))
	for _, t := range m.flows[flowID] {
		infos = append(infos, t.info())
	}

	return infos
}

// Get returns an open terminal of the flow; a terminal is never found under another flow.
func (m *Manager) Get(flowID int64, id string) (*Terminal, error) {
	m.mx.Lock()
	defer m.mx.Unlock()

	for _, t := range m.flows[flowID] {
		if t.id == id {
			return t, nil
		}
	}

	return nil, ErrNotFound
}

func (m *Manager) Rename(flowID int64, id, title string) (Info, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return Info{}, err
	}

	m.mx.Lock()
	defer m.mx.Unlock()

	for _, t := range m.flows[flowID] {
		if t.id == id {
			t.title = title
			return t.info(), nil
		}
	}

	return Info{}, ErrNotFound
}

// Close ends a terminal and the processes it started that do not ignore a hang-up.
func (m *Manager) Close(ctx context.Context, flowID int64, id string) error {
	t, err := m.Get(flowID, id)
	if err != nil {
		return err
	}
	if !m.remove(t) {
		return ErrNotFound
	}
	m.stop(ctx, t)

	return nil
}

func (m *Manager) stop(ctx context.Context, t *Terminal) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeLimit)
	defer cancel()

	if err := sweep(ctx, m.sandbox, t.containerID, t.id); err != nil {
		logrus.WithContext(ctx).WithError(err).WithField("flow_id", t.flowID).
			Warn("failed to end the processes of a user terminal")
	}
	t.conn.Close()
}
