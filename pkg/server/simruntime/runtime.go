package simruntime

import "context"

// Runtime manages support-bundle simulator instances independently of the
// transport used by the server.
type Runtime interface {
	Start(ctx context.Context, name, bundlePath string) error
	Running(ctx context.Context, name string) (bool, error)
	Stop(ctx context.Context, name string) error
	Clean(ctx context.Context, name string) error
	Exec(ctx context.Context, name string, command, env []string) (string, string, error)
	ReadFile(ctx context.Context, name, path string) ([]byte, error)
	Endpoint(ctx context.Context, name string) (host, port string, err error)
	WaitReady(ctx context.Context, name string) error
}
