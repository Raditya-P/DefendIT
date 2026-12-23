package shell

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"defendit/pkg/database"

	"github.com/moby/moby/client"
	"github.com/sirupsen/logrus"
)

// sweepScript hangs up the processes that carry the marker given as $1, or any marker when it is empty, and
// then kills those that are still there and do not ignore the hang-up, as a nohup command does.
const sweepScript = `want=$1
marked() {
  for p in /proc/[0-9]*; do
    [ "${p#/proc/}" = "$$" ] && continue
    value=$(tr '\000' '\n' 2>/dev/null <"$p/environ" | sed -n 's/^` + markerName + `=//p' | head -n 1)
    [ -n "$value" ] || continue
    [ -z "$want" ] || [ "$value" = "$want" ] || continue
    echo "${p#/proc/}"
  done
}
found=$(marked)
[ -n "$found" ] || exit 0
kill -HUP $found 2>/dev/null
sleep 1
for pid in $(marked); do
  ignored=$(sed -n 's/^SigIgn:[[:space:]]*//p' "/proc/$pid/status" 2>/dev/null)
  case "$ignored" in *[13579bdf]) continue ;; esac
  kill -KILL "$pid" 2>/dev/null
done
exit 0`

func sweep(ctx context.Context, sandbox Execer, containerID, marker string) error {
	running, err := sandbox.IsContainerRunning(ctx, containerID)
	if err != nil || !running {
		return err
	}

	created, err := sandbox.ContainerExecCreate(ctx, containerID, client.ExecCreateOptions{
		Cmd:          []string{"sh", "-c", sweepScript, "sh", marker},
		AttachStdout: true,
		AttachStderr: true,
	})
	if err != nil {
		return fmt.Errorf("failed to create the sweep: %w", err)
	}
	resp, err := sandbox.ContainerExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return fmt.Errorf("failed to start the sweep: %w", err)
	}
	defer resp.Close()

	stop := context.AfterFunc(ctx, resp.Close)
	defer stop()

	// The stream ends when the script does.
	if _, err := io.Copy(io.Discard, resp.Reader); err != nil {
		return errors.Join(ctx.Err(), fmt.Errorf("failed to run the sweep: %w", err))
	}

	return ctx.Err()
}

// Containers lists the sandboxes that may hold shells.
type Containers interface {
	GetRunningContainers(ctx context.Context) ([]database.Container, error)
}

// SweepOrphans ends the shells an earlier run of the server left in the sandboxes: their streams died with it,
// so nobody can reach them again. Call it before terminals can be opened.
func SweepOrphans(ctx context.Context, containers Containers, sandbox Execer) {
	ctx, cancel := context.WithTimeout(ctx, closeLimit)
	defer cancel()

	running, err := containers.GetRunningContainers(ctx)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).Warn("failed to list the sandboxes to end orphaned shells in")
		return
	}
	var wg sync.WaitGroup
	for _, cnt := range running {
		if cnt.Type != database.ContainerTypePrimary || !cnt.LocalID.Valid {
			continue
		}
		wg.Go(func() {
			if err := sweep(ctx, sandbox, cnt.LocalID.String, ""); err != nil {
				logrus.WithContext(ctx).WithError(err).WithField("flow_id", cnt.FlowID).
					Warn("failed to end orphaned shells")
			}
		})
	}
	wg.Wait()
}
