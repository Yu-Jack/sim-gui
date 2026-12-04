package docker

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
)

type readinessClient struct {
	client.APIClient
	logs string
}

func (c *readinessClient) ContainerList(ctx context.Context, _ container.ListOptions) ([]container.Summary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []container.Summary{{ID: "example"}}, nil
}

func (c *readinessClient) ContainerLogs(_ context.Context, _ string, _ container.LogsOptions) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(c.logs)), nil
}

type failingImageClient struct {
	client.APIClient
}

func (*failingImageClient) ImageList(context.Context, image.ListOptions) ([]image.Summary, error) {
	return nil, errors.New("image list unavailable")
}

func TestRemoveImagesReportsListFailure(t *testing.T) {
	c := &Client{APIClient: &failingImageClient{}, ctx: context.Background()}
	err := c.RemoveImages("example")
	if err == nil || !strings.Contains(err.Error(), "image list unavailable") {
		t.Fatalf("got error %v, want image listing failure", err)
	}
}

func TestWaitForLogMessageContext(t *testing.T) {
	for _, tc := range []struct {
		name, logs string
		wantErr    bool
	}{
		{name: "ready", logs: "All resources loaded successfully\n"},
		{name: "logs end before ready", logs: "loading\n", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &Client{APIClient: &readinessClient{logs: tc.logs}}
			err := c.WaitForLogMessageContext(context.Background(), "example", "All resources loaded successfully")
			if (err != nil) != tc.wantErr {
				t.Fatalf("got error %v, wantErr %v", err, tc.wantErr)
			}
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &Client{APIClient: &readinessClient{}}
	if err := c.WaitForLogMessageContext(ctx, "example", "ready"); !errors.Is(err, context.Canceled) {
		t.Fatalf("got error %v, want context cancellation", err)
	}
}
