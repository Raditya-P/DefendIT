package artifacts

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"defendit/pkg/database"
	"defendit/pkg/docker"

	"github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// boxDocker removes and creates containers by emptying /work.
type boxDocker struct {
	docker.DockerClient
	box *dirSandbox
}

func (b boxDocker) RemoveContainer(context.Context, string, int64) error {
	return os.RemoveAll(b.box.work)
}

func (b boxDocker) RunContainer(
	_ context.Context, _ string, kind database.ContainerType, flowID int64, _ *container.Config, _ *container.HostConfig,
) (database.Container, error) {
	return database.Container{Type: kind, FlowID: flowID, LocalID: sql.NullString{String: "next", Valid: true}},
		os.MkdirAll(b.box.work, 0o755)
}

func TestClient_RemoveContainer_SavesFirstAndRunContainerPutsBack(t *testing.T) {
	r := newRig(t)
	r.db.containers = []database.Container{{
		ID: 1, FlowID: testFlow, Type: database.ContainerTypePrimary, Status: database.ContainerStatusRunning,
	}}
	wrapped := Wrap(boxDocker{box: r.sandbox}, r.saver, r.db)
	r.sandbox.write(t, "a.txt", "one")

	require.NoError(t, wrapped.RemoveContainer(context.Background(), "box", 1))
	assert.Equal(t, []string{"a.txt"}, r.saved(t))

	_, err := wrapped.RunContainer(context.Background(), "n", database.ContainerTypePrimary, testFlow, nil, nil)
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(r.sandbox.work, "a.txt"))
	require.NoError(t, err)
	assert.Equal(t, "one", string(data))
}
