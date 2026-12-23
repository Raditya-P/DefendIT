package shell

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/moby/moby/client"
)

const (
	readChunk = 32 << 10
	// outputRate bounds how fast a terminal is read. A shell that writes faster is held back by its own pty, as
	// by a slow screen, so that endless output costs the server a fixed share.
	outputRate  = 4 << 20
	outputBurst = 1 << 20
	// maxViewers bounds the connections one terminal serves at once.
	maxViewers = 8
	// maxPendingInput is how much input a program that does not read may leave waiting.
	maxPendingInput = 1 << 20
)

var (
	ErrTooManyViewers = errors.New("the terminal is open in too many windows")
	ErrInputFull      = errors.New("the program in the terminal does not read its input")
	ErrEnded          = errors.New("the terminal has ended")
)

// Terminal is one shell and its recent output.
type Terminal struct {
	id          string
	flowID      int64
	userID      int64
	containerID string
	execID      string
	conn        client.HijackedResponse
	sandbox     Sandbox

	// title and createdAt are guarded by the lock of the manager.
	title     string
	createdAt time.Time

	mx      sync.Mutex
	output  *buffer
	viewers map[*Viewer]struct{}
	ended   bool
	code    int

	input        chan []byte
	pendingInput int
	done         chan struct{}
}

func newTerminal(id, containerID, execID string, conn client.HijackedResponse, sandbox Sandbox) *Terminal {
	t := &Terminal{
		id:          id,
		containerID: containerID,
		execID:      execID,
		conn:        conn,
		sandbox:     sandbox,
		output:      newBuffer(BufferSize),
		viewers:     make(map[*Viewer]struct{}),
		input:       make(chan []byte, 4096),
		done:        make(chan struct{}),
	}
	go t.writeInput()

	return t
}

func (t *Terminal) info() Info {
	return Info{ID: t.id, Title: t.title, CreatedAt: t.createdAt}
}

// pump copies the output into the buffer until the stream ends and returns the exit code of the shell, or -1
// when it is not known.
func (t *Terminal) pump() int {
	chunk := make([]byte, readChunk)
	allowance, last := float64(outputBurst), time.Now()

	for {
		n, err := t.conn.Reader.Read(chunk)
		if n > 0 {
			t.append(chunk[:n])

			now := time.Now()
			allowance = min(outputBurst, allowance+now.Sub(last).Seconds()*outputRate) - float64(n)
			last = now
			if allowance < 0 {
				time.Sleep(time.Duration(-allowance / outputRate * float64(time.Second)))
			}
		}
		if err != nil {
			break
		}
	}
	t.conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), closeLimit)
	defer cancel()
	inspect, err := t.sandbox.ContainerExecInspect(ctx, t.execID)
	if err != nil || inspect.Running {
		return -1
	}

	return inspect.ExitCode
}

func (t *Terminal) append(p []byte) {
	t.mx.Lock()
	defer t.mx.Unlock()

	t.output.write(p)
	for v := range t.viewers {
		v.signal()
	}
}

func (t *Terminal) finish(code int) {
	t.mx.Lock()
	defer t.mx.Unlock()

	t.ended, t.code = true, code
	close(t.done)
	for v := range t.viewers {
		v.signal()
	}
}

// Done is closed when the shell has ended and all its output is in the buffer.
func (t *Terminal) Done() <-chan struct{} { return t.done }

// Write queues input for the shell. It never blocks.
func (t *Terminal) Write(p []byte) error {
	t.mx.Lock()
	defer t.mx.Unlock()

	if t.ended {
		return ErrEnded
	}
	if t.pendingInput+len(p) > maxPendingInput {
		return ErrInputFull
	}
	data := append([]byte(nil), p...)
	select {
	case t.input <- data:
		t.pendingInput += len(data)
		return nil
	default:
		return ErrInputFull
	}
}

func (t *Terminal) writeInput() {
	for {
		select {
		case <-t.done:
			return
		case data := <-t.input:
			// A failed write leaves the reading side to notice that the stream is gone.
			_, _ = t.conn.Conn.Write(data)

			t.mx.Lock()
			t.pendingInput -= len(data)
			t.mx.Unlock()
		}
	}
}

// Resize sets the window of the shell; the last viewer to ask wins.
func (t *Terminal) Resize(ctx context.Context, cols, rows uint) error {
	cols, rows = clampSize(cols, rows)
	return t.sandbox.ContainerExecResize(ctx, t.execID, rows, cols)
}

// Viewer reads the output of a terminal from the oldest byte the terminal still holds.
type Viewer struct {
	terminal *Terminal
	next     int64
	ready    chan struct{}
}

// Attach adds a reader and returns how many bytes of earlier output it will get first.
func (t *Terminal) Attach() (*Viewer, int, error) {
	t.mx.Lock()
	defer t.mx.Unlock()

	if len(t.viewers) >= maxViewers {
		return nil, 0, ErrTooManyViewers
	}
	v := &Viewer{terminal: t, next: t.output.resume(), ready: make(chan struct{}, 1)}
	t.viewers[v] = struct{}{}
	v.signal()

	return v, int(t.output.end - v.next), nil
}

func (v *Viewer) Detach() {
	v.terminal.mx.Lock()
	defer v.terminal.mx.Unlock()

	delete(v.terminal.viewers, v)
}

func (v *Viewer) signal() {
	select {
	case v.ready <- struct{}{}:
	default:
	}
}

// Ready receives whenever there may be something new to read.
func (v *Viewer) Ready() <-chan struct{} { return v.ready }

// Chunk is what a viewer reads next.
type Chunk struct {
	Data []byte
	// Lost tells that output was dropped before Data because the viewer fell behind by more than the buffer.
	Lost bool
	// Ended is set, with the exit code, once the shell has ended and every byte has been read.
	Ended bool
	Code  int
}

func (v *Viewer) Read(limit int) Chunk {
	t := v.terminal
	t.mx.Lock()
	defer t.mx.Unlock()

	var chunk Chunk
	if v.next < t.output.start() {
		v.next, chunk.Lost = t.output.resume(), true
	}
	chunk.Data = t.output.read(v.next, limit)
	v.next += int64(len(chunk.Data))
	if t.ended && v.next == t.output.end {
		chunk.Ended, chunk.Code = true, t.code
	}

	return chunk
}
