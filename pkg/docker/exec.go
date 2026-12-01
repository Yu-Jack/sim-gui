package docker

import (
	"bytes"
	"context"
	"fmt"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
)

func (c *Client) ExecContainer(containerName string, command []string, env []string) (string, string, error) {
	return c.ExecContainerContext(c.ctx, containerName, command, env)
}

func (c *Client) ExecContainerContext(ctx context.Context, containerName string, command []string, env []string) (string, string, error) {
	if ctx == nil {
		ctx = c.ctx
	}
	execConfig := container.ExecOptions{
		Cmd:          command,
		Env:          env,
		AttachStdout: true,
		AttachStderr: true,
	}

	execIDResp, err := c.APIClient.ContainerExecCreate(ctx, containerName, execConfig)
	if err != nil {
		return "", "", fmt.Errorf("failed to create exec configuration: %w", err)
	}

	resp, err := c.APIClient.ContainerExecAttach(ctx, execIDResp.ID, container.ExecStartOptions{})
	if err != nil {
		return "", "", fmt.Errorf("failed to attach to exec process: %w", err)
	}
	defer resp.Close()

	// Unblock stdcopy.StdCopy promptly if the caller cancels ctx.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			resp.Close()
		case <-done:
		}
	}()

	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, resp.Reader); err != nil {
		if ctx.Err() != nil {
			return stdout.String(), stderr.String(), ctx.Err()
		}
		return "", "", fmt.Errorf("failed to copy output: %w", err)
	}

	if ctx.Err() != nil {
		return stdout.String(), stderr.String(), ctx.Err()
	}

	inspect, err := c.APIClient.ContainerExecInspect(ctx, execIDResp.ID)
	if err != nil {
		return stdout.String(), stderr.String(), fmt.Errorf("failed to inspect exec process: %w", err)
	}

	if inspect.ExitCode != 0 {
		return stdout.String(), stderr.String(), fmt.Errorf("command failed with exit code %d: %s", inspect.ExitCode, stderr.String())
	}

	return stdout.String(), stderr.String(), nil
}
