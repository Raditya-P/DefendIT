package shell

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManager_Open_StartsAShellInWorkAndNumbersIt(t *testing.T) {
	p := &pipeSandbox{}
	m := NewManager(p)
	terminal, _ := openShell(t, m, p)
	openShell(t, m, p)

	options := p.created[0]
	assert.True(t, options.TTY)
	assert.Equal(t, "/work", options.WorkingDir)
	assert.Contains(t, options.Env, "DEFENDIT_SHELL="+terminal.id)
	assert.Equal(t, uint(100), options.ConsoleSize.Width)
	list := m.List(1)
	require.Len(t, list, 2)
	assert.Equal(t, []string{"Shell 1", "Shell 2"}, []string{list[0].Title, list[1].Title})
}

func TestManager_Open_HoldsAFlowToEightTerminals(t *testing.T) {
	p := &pipeSandbox{}
	m := NewManager(p)
	for range 8 {
		openShell(t, m, p)
	}

	_, err := m.Open(context.Background(), 1, 2, "box", "", 80, 24)
	assert.ErrorIs(t, err, ErrTooMany)
	_, err = m.Open(context.Background(), 2, 2, "box", "", 80, 24)
	assert.NoError(t, err, "another flow has its own count")
}

func TestManager_Open_RefusesAStoppedSandboxAndABadTitle(t *testing.T) {
	p := &pipeSandbox{stopped: true}
	m := NewManager(p)

	_, err := m.Open(context.Background(), 1, 2, "box", "", 80, 24)
	assert.ErrorIs(t, err, ErrNoSandbox)
	for _, title := range []string{"  ", "a\x1b[2J", strings.Repeat("x", 61)} {
		_, err = m.Open(context.Background(), 1, 2, "box", title, 80, 24)
		assert.ErrorIs(t, err, ErrTitle, "%q", title)
	}
	assert.Empty(t, p.created)
}

func TestManager_Get_NeverAnswersTheTerminalOfAnotherFlow(t *testing.T) {
	p := &pipeSandbox{}
	m := NewManager(p)
	terminal, _ := openShell(t, m, p)

	_, err := m.Get(2, terminal.id)
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = m.Rename(2, terminal.id, "mine")
	assert.ErrorIs(t, err, ErrNotFound)
	assert.ErrorIs(t, m.Close(context.Background(), 2, terminal.id), ErrNotFound)

	renamed, err := m.Rename(1, terminal.id, " scan ")
	require.NoError(t, err)
	assert.Equal(t, "scan", renamed.Title)
}

func TestManager_Close_EndsTheProcessesOfThatTerminalOnly(t *testing.T) {
	p := &pipeSandbox{}
	m := NewManager(p)
	closed, _ := openShell(t, m, p)
	kept, _ := openShell(t, m, p)

	require.NoError(t, m.Close(context.Background(), 1, closed.id))

	assert.Equal(t, closed.id, p.sweptMarkers())
	select {
	case <-closed.Done():
	case <-kept.Done():
		t.Fatal("the other terminal ended")
	}
	list := m.List(1)
	require.Len(t, list, 1)
	assert.Equal(t, kept.id, list[0].ID)
}
