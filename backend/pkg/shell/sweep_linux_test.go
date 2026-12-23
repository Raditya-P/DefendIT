package shell

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The sweep runs here as it runs in a sandbox, against real processes that carry a marker of this test.
func TestSweep_Script_KillsWhatCarriesTheMarkerAndSparesNohup(t *testing.T) {
	marker := "sweep-test-" + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "")
	start := func(script string, marked bool) <-chan error {
		cmd := exec.Command("sh", "-c", script)
		cmd.Env = os.Environ()
		if marked {
			cmd.Env = append(cmd.Env, markerName+"="+marker)
		}
		require.NoError(t, cmd.Start())
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		return done
	}
	plain := start("exec sleep 60", true)
	nohup := start("trap '' HUP; exec sleep 60", true)
	other := start("exec sleep 60", false)
	time.Sleep(300 * time.Millisecond)

	out, err := exec.Command("sh", "-c", sweepScript, "sh", marker).CombinedOutput()
	require.NoError(t, err, string(out))

	select {
	case <-plain:
	case <-time.After(10 * time.Second):
		t.Fatal("the marked process is still running")
	}
	select {
	case <-nohup:
		t.Fatal("the process that ignores a hang-up was killed")
	case <-other:
		t.Fatal("a process without the marker was killed")
	case <-time.After(500 * time.Millisecond):
	}
}

type runningBoxes []database.Container

func (r runningBoxes) GetRunningContainers(context.Context) ([]database.Container, error) {
	return r, nil
}

func TestSweep_SweepOrphans_SweepsThePrimarySandboxes(t *testing.T) {
	p := &pipeSandbox{}
	primary := database.Container{Type: database.ContainerTypePrimary}
	primary.LocalID.String, primary.LocalID.Valid = "box", true

	SweepOrphans(context.Background(), runningBoxes{primary, {Type: database.ContainerTypeSecondary}}, p)

	require.Len(t, p.created, 1)
	assert.Equal(t, "", p.sweptMarkers(), "every marker is swept")
}
