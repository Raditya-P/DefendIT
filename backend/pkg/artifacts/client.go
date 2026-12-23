package artifacts

import (
	"context"
	"errors"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/docker"

	"github.com/moby/moby/api/types/container"
	"github.com/sirupsen/logrus"
)

// lastSaveLimit bounds the save before a removal, so that closing a flow is delayed and never held up.
const lastSaveLimit = 3 * time.Minute

// Containers finds the flow of a container that is about to be removed.
type Containers interface {
	GetContainers(ctx context.Context) ([]database.Container, error)
}

// Client is the Docker client of the server with the saved files attached to the life of a sandbox: they are
// saved before a flow's container is removed and put back into one that is created.
type Client struct {
	docker.DockerClient
	*Saver
	containers Containers
}

var _ docker.DockerClient = (*Client)(nil)

func Wrap(dockerClient docker.DockerClient, saver *Saver, containers Containers) *Client {
	return &Client{DockerClient: dockerClient, Saver: saver, containers: containers}
}

// ContainerExecResize forwards what the interface of the Docker client leaves out.
func (c *Client) ContainerExecResize(ctx context.Context, execID string, rows, cols uint) error {
	resizer, ok := c.DockerClient.(interface {
		ContainerExecResize(ctx context.Context, execID string, rows, cols uint) error
	})
	if !ok {
		return errors.ErrUnsupported
	}
	return resizer.ContainerExecResize(ctx, execID, rows, cols)
}

func (c *Client) RunContainer(
	ctx context.Context,
	name string,
	containerType database.ContainerType,
	flowID int64,
	config *container.Config,
	hostConfig *container.HostConfig,
) (database.Container, error) {
	created, err := c.DockerClient.RunContainer(ctx, name, containerType, flowID, config, hostConfig)
	if err != nil || containerType != database.ContainerTypePrimary {
		return created, err
	}
	if err := c.Restore(ctx, flowID, created.LocalID.String); err != nil {
		logrus.WithContext(ctx).WithError(err).WithField("flow_id", flowID).
			Warn("failed to put the saved files back into the new sandbox")
	}

	return created, nil
}

func (c *Client) RemoveContainer(ctx context.Context, containerID string, dbID int64) error {
	c.saveBeforeRemoval(ctx, containerID, dbID)

	return c.DockerClient.RemoveContainer(ctx, containerID, dbID)
}

func (c *Client) saveBeforeRemoval(ctx context.Context, containerID string, dbID int64) {
	if !c.Enabled() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, lastSaveLimit)
	defer cancel()

	all, err := c.containers.GetContainers(ctx)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).Warn("failed to find the flow of a sandbox that is being removed")
		return
	}
	for _, cnt := range all {
		if cnt.ID != dbID || cnt.Type != database.ContainerTypePrimary || cnt.Status == database.ContainerStatusDeleted {
			continue
		}
		if err := c.save(ctx, cnt.FlowID, containerID, Origin{}, false); err != nil {
			logrus.WithContext(ctx).WithError(err).WithField("flow_id", cnt.FlowID).
				Warn("failed to save the files of a sandbox before its removal")
		}
		return
	}
}
