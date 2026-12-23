package shell

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTerminal_Attach_ReplaysWhatWasPrintedWithNobodyThere(t *testing.T) {
	p := &pipeSandbox{}
	m := NewManager(p)
	terminal, program := openShell(t, m, p)
	first, _, err := terminal.Attach()
	require.NoError(t, err)
	print(t, program, []byte("hello \xff\x00 world"))
	got, _ := readUntil(t, first, 14)
	assert.Equal(t, "hello \xff\x00 world", got)
	first.Detach()

	again, replay, err := terminal.Attach()
	require.NoError(t, err)

	assert.Equal(t, 14, replay)
	got, _ = readUntil(t, again, replay)
	assert.Equal(t, "hello \xff\x00 world", got)
}

func TestTerminal_Read_TellsASlowViewerThatOutputWasDropped(t *testing.T) {
	p := &pipeSandbox{}
	m := NewManager(p)
	terminal, program := openShell(t, m, p)
	slow, _, err := terminal.Attach()
	require.NoError(t, err)

	print(t, program, []byte(strings.Repeat("a", BufferSize)+strings.Repeat("b", 100)))
	require.Eventually(t, func() bool {
		terminal.mx.Lock()
		defer terminal.mx.Unlock()
		return terminal.output.end == BufferSize+100
	}, 20*time.Second, 10*time.Millisecond)

	chunk := slow.Read(10)
	assert.True(t, chunk.Lost)
	assert.Equal(t, "aaaaaaaaaa", string(chunk.Data))
}

func TestTerminal_Pump_HoldsBackEndlessOutput(t *testing.T) {
	p := &pipeSandbox{}
	m := NewManager(p)
	_, program := openShell(t, m, p)
	chunk := []byte(strings.Repeat("y", 1<<20))

	start := time.Now()
	for range 9 {
		print(t, program, chunk)
	}

	// 9 MiB at 4 MiB/s after a burst of 1 MiB.
	assert.GreaterOrEqual(t, time.Since(start), 1500*time.Millisecond)
}

func TestTerminal_Write_RefusesInputAProgramDoesNotRead(t *testing.T) {
	p := &pipeSandbox{}
	m := NewManager(p)
	terminal, program := openShell(t, m, p)
	paste := []byte(strings.Repeat("p", 1<<19))

	require.NoError(t, terminal.Write(paste))
	require.NoError(t, terminal.Write(paste))
	assert.ErrorIs(t, terminal.Write([]byte("x")), ErrInputFull)

	got := make([]byte, len(paste))
	_, err := io.ReadFull(program, got)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return terminal.Write([]byte("x")) == nil }, 10*time.Second, 10*time.Millisecond)
}

func TestTerminal_Pump_EndsWithTheExitCodeAfterTheLastByte(t *testing.T) {
	p := &pipeSandbox{exitCode: 3}
	m := NewManager(p)
	terminal, program := openShell(t, m, p)
	viewer, _, err := terminal.Attach()
	require.NoError(t, err)

	print(t, program, []byte("bye"))
	require.NoError(t, program.Close())
	got, last := readUntil(t, viewer, 0)

	assert.Equal(t, "bye", got)
	assert.Equal(t, 3, last.Code)
	assert.Empty(t, m.List(1), "an ended terminal is not listed")
	assert.ErrorIs(t, terminal.Write([]byte("x")), ErrEnded)
}

func TestTerminal_Attach_ServesEightViewers(t *testing.T) {
	p := &pipeSandbox{}
	terminal, _ := openShell(t, NewManager(p), p)
	for range 8 {
		_, _, err := terminal.Attach()
		require.NoError(t, err)
	}

	_, _, err := terminal.Attach()
	assert.ErrorIs(t, err, ErrTooManyViewers)
}

func TestTerminal_Resize_BoundsTheSize(t *testing.T) {
	p := &pipeSandbox{}
	terminal, _ := openShell(t, NewManager(p), p)

	require.NoError(t, terminal.Resize(context.Background(), 1_000_000, 40))
	require.NoError(t, terminal.Resize(context.Background(), 0, 0))

	assert.Equal(t, []string{"1000x40", "80x24"}, p.sizes)
}
