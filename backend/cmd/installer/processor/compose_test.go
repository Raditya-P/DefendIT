package processor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"defendit/cmd/installer/checker"
	"defendit/cmd/installer/state"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompose_IsComposeMissingError_RecognisesOnlyAMissingFile(t *testing.T) {
	c := &composeOperationsImpl{}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"no error", nil, false},
		{"a file that does not exist", os.ErrNotExist, true},
		{"a path that does not exist", &os.PathError{Op: "open", Path: "/path/to/file", Err: os.ErrNotExist}, true},
		{"docker compose naming a missing file", errors.New("open docker-compose-graphiti.yml: no such file or directory"), true},
		{"permission denied", os.ErrPermission, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, c.isComposeMissingError(tc.err))
		})
	}
}

func TestCompose_PerformStackOperation_SkipsATearDownWithNoComposeFile(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), ".env")
	require.NoError(t, os.WriteFile(envPath, []byte("GRAPHITI_URL=http://localhost:8000\n"), 0o644))
	appState, err := state.NewState(envPath)
	require.NoError(t, err)

	c := newComposeOperations(&processor{state: appState}).(*composeOperationsImpl)
	require.False(t, c.composeFileExists(ProductStackGraphiti), "no docker-compose-graphiti.yml was written")

	opState := testOperationState(t)
	require.NoError(t, c.performStackOperation(t.Context(), ProductStackGraphiti, opState, ProcessorOperationStop, "stop"))
	assert.Empty(t, opState.msgs, "the stop was announced, so compose was about to run without its file")
}

// Subtests are keyed by unit: the two that fetch write the server's references, the two that tear down none.
func TestCompose_OnlyTheFetchingOperationsWriteThePullReferences(t *testing.T) {
	chosen := map[string]string{"DEFENDIT_IMAGE": "ghcr.io/raditya-p/defendit:2.3.4"}
	for _, tc := range []struct {
		name string
		run  func(composeOperations, context.Context, ProductStack, *operationState) error
		want map[string]string
	}{
		{"an update writes the reference before pulling", composeOperations.updateStack, chosen},
		{"a download writes the reference before pulling", composeOperations.downloadStack, chosen},
		{"a removal writes nothing", composeOperations.removeStack, nil},
		{"a purge writes nothing", composeOperations.purgeStack, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, state := processorWithPullReference(t)
			// No compose file exists, so `.env` is asserted as it stood when compose was reached.
			_ = tc.run(p.composeOps, t.Context(), ProductStackDefendit, testOperationState(t))
			assert.Equal(t, tc.want, state.written)
		})
	}
}

// The gateway image exists on no registry: a pull that does not leave it out fails.
func TestCompose_PerformStackOperation_NeverPullsTheImageBuiltHere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the docker stand-in is a shell script")
	}
	bin := t.TempDir()
	record := filepath.Join(bin, "args")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker"),
		[]byte("#!/bin/sh\necho \"$@\" >> '"+record+"'\n"), 0o755))
	t.Setenv("PATH", bin)

	appState := newMockState(t)
	dir := filepath.Dir(appState.envPath)
	for _, name := range []string{".env", "docker-compose-mcp.yml", "docker-compose-graphiti.yml"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("\n"), 0o644))
	}
	require.NoError(t, appState.SetVar("MCP_GATEWAY_URL", "http://mcp-gateway:8000"))
	require.NoError(t, appState.SetVar("GRAPHITI_URL", "http://graphiti:8000"))
	c := newComposeOperations(&processor{
		state:   appState,
		checker: &checker.CheckResult{MCPConnected: true, GraphitiConnected: true},
	})

	for _, tc := range []struct {
		name  string
		run   func(context.Context, ProductStack, *operationState) error
		stack ProductStack
		want  string
	}{
		{"a download of the gateway", c.downloadStack, ProductStackMCP, "docker-compose-mcp.yml pull --ignore-buildable"},
		{"an update of the gateway builds it", c.updateStack, ProductStackMCP, "docker-compose-mcp.yml up -d --build"},
		{"a download of a published stack", c.downloadStack, ProductStackGraphiti, "docker-compose-graphiti.yml pull"},
		{"an update of a published stack", c.updateStack, ProductStackGraphiti, "docker-compose-graphiti.yml up -d"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(record, nil, 0o644))
			require.NoError(t, tc.run(t.Context(), tc.stack, testOperationState(t)))
			got, err := os.ReadFile(record)
			require.NoError(t, err)
			assert.True(t, strings.HasSuffix(string(got), tc.want+"\n"), "docker ran %q, want %q", got, tc.want)
		})
	}
}
