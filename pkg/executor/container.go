package executor

import (
	"context"

	"github.com/Yu-Jack/sim-gui/pkg/docker"
)

type ContainerExecutor struct {
	client        *docker.Client
	containerName string
}

func NewContainerExecutor(client *docker.Client, containerName string) *ContainerExecutor {
	return &ContainerExecutor{
		client:        client,
		containerName: containerName,
	}
}

func (e *ContainerExecutor) Exec(command []string, env []string) (string, string, error) {
	return e.client.ExecContainer(e.containerName, command, env)
}

func (e *ContainerExecutor) ExecContext(ctx context.Context, command []string, env []string) (string, string, error) {
	return e.client.ExecContainerContext(ctx, e.containerName, command, env)
}
