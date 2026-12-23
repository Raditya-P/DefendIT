package shell

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
)

// pipeSandbox hands the program side of every shell to the test.
type pipeSandbox struct {
	mx       sync.Mutex
	stopped  bool
	exitCode int
	created  []client.ExecCreateOptions
	shells   []net.Conn
	swept    []string
	sizes    []string
}

func (p *pipeSandbox) IsContainerRunning(ctx context.Context, _ string) (bool, error) {
	p.mx.Lock()
	defer p.mx.Unlock()
	return !p.stopped, ctx.Err()
}

func (p *pipeSandbox) ContainerExecCreate(
	ctx context.Context, _ string, options client.ExecCreateOptions,
) (client.ExecCreateResult, error) {
	p.mx.Lock()
	defer p.mx.Unlock()
	p.created = append(p.created, options)
	return client.ExecCreateResult{ID: strconv.Itoa(len(p.created) - 1)}, ctx.Err()
}

func (p *pipeSandbox) ContainerExecAttach(
	ctx context.Context, id string, _ client.ExecAttachOptions,
) (client.HijackedResponse, error) {
	p.mx.Lock()
	defer p.mx.Unlock()
	n, _ := strconv.Atoi(id)
	ours, theirs := net.Pipe()
	if !p.created[n].TTY {
		p.swept = append(p.swept, p.created[n].Cmd[len(p.created[n].Cmd)-1])
		theirs.Close()
		return client.HijackedResponse{Conn: ours, Reader: bufio.NewReader(bytes.NewReader(nil))}, ctx.Err()
	}
	p.shells = append(p.shells, theirs)
	return client.HijackedResponse{Conn: ours, Reader: bufio.NewReader(ours)}, ctx.Err()
}

func (p *pipeSandbox) ContainerExecInspect(context.Context, string) (client.ExecInspectResult, error) {
	p.mx.Lock()
	defer p.mx.Unlock()
	return client.ExecInspectResult{ExitCode: p.exitCode}, nil
}

func (p *pipeSandbox) ContainerExecResize(ctx context.Context, _ string, rows, cols uint) error {
	p.mx.Lock()
	defer p.mx.Unlock()
	p.sizes = append(p.sizes, strconv.Itoa(int(cols))+"x"+strconv.Itoa(int(rows)))
	return ctx.Err()
}

func (p *pipeSandbox) sweptMarkers() string {
	p.mx.Lock()
	defer p.mx.Unlock()
	return strings.Join(p.swept, ",")
}

// openShell opens a terminal and answers it with the program side of its stream.
func openShell(t *testing.T, m *Manager, p *pipeSandbox) (*Terminal, net.Conn) {
	t.Helper()
	info, err := m.Open(context.Background(), 1, 2, "box", "", 100, 30)
	require.NoError(t, err)
	terminal, err := m.Get(1, info.ID)
	require.NoError(t, err)

	p.mx.Lock()
	defer p.mx.Unlock()
	program := p.shells[len(p.shells)-1]
	t.Cleanup(func() { program.Close() })

	return terminal, program
}

func print(t *testing.T, program net.Conn, data []byte) {
	t.Helper()
	require.NoError(t, program.SetWriteDeadline(time.Now().Add(20*time.Second)))
	_, err := program.Write(data)
	require.NoError(t, err)
}

// readUntil reads a viewer until it has want bytes or the terminal has ended.
func readUntil(t *testing.T, v *Viewer, want int) (string, Chunk) {
	t.Helper()
	var got []byte
	deadline := time.After(20 * time.Second)
	for {
		chunk := v.Read(4096)
		got = append(got, chunk.Data...)
		if chunk.Ended || (want > 0 && len(got) >= want) {
			return string(got), chunk
		}
		if len(chunk.Data) > 0 {
			continue
		}
		select {
		case <-v.Ready():
		case <-deadline:
			t.Fatalf("read %d bytes of %d and no end", len(got), want)
		}
	}
}
