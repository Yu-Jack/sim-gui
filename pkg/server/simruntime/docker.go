package simruntime

import (
	"context"
	"fmt"

	"github.com/Yu-Jack/sim-gui/pkg/docker"
)

const simulatorImage = "rancher/support-bundle-kit:master-head"

type Docker struct {
	client  *docker.Client
	cleaner *docker.Cleaner
}

func NewDocker(client *docker.Client) *Docker {
	return &Docker{client: client, cleaner: docker.NewCleaner(client)}
}

func (d *Docker) Start(ctx context.Context, name, bundlePath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	containers, err := d.client.FindContainer(name)
	if err != nil {
		return err
	}
	if len(containers) > 0 {
		if containers[0].State == "running" {
			return nil
		}
		if err := d.client.StartContainer(containers[0].ID); err != nil {
			return fmt.Errorf("failed to start existing container: %w", err)
		}
		return nil
	}
	if err := d.client.CreateImage(name, bundlePath, simulatorImage); err != nil {
		return fmt.Errorf("failed to create image: %w", err)
	}
	if err := d.client.RunContainer(name, bundlePath); err != nil {
		return fmt.Errorf("failed to run container: %w", err)
	}
	return nil
}

func (d *Docker) Running(ctx context.Context, name string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	containers, err := d.client.FindRunningContainer(name)
	return len(containers) > 0, err
}

func (d *Docker) Stop(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return d.client.StopContainer(name)
}

func (d *Docker) Clean(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return d.cleaner.CleanInstance(name)
}

func (d *Docker) Exec(ctx context.Context, name string, command, env []string) (string, string, error) {
	return d.client.ExecContainerContext(ctx, name, command, env)
}

func (d *Docker) ReadFile(ctx context.Context, name, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return d.client.ReadFile(name, path)
}

func (d *Docker) Endpoint(ctx context.Context, name string) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	return d.client.QueryExposedMapping(name)
}

func (d *Docker) WaitReady(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return d.client.WaitForLogMessageContext(ctx, name, "All resources loaded successfully")
}
