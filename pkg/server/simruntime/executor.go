package simruntime

import "context"

type Executor struct {
	Runtime Runtime
	Name    string
}

func (e *Executor) Exec(command, env []string) (string, string, error) {
	return e.ExecContext(context.Background(), command, env)
}

func (e *Executor) ExecContext(ctx context.Context, command, env []string) (string, string, error) {
	return e.Runtime.Exec(ctx, e.Name, command, env)
}

type CodeServerExecutor struct {
	Runtime *Kubernetes
}

func (e *CodeServerExecutor) Exec(command, env []string) (string, string, error) {
	return e.ExecContext(context.Background(), command, env)
}

func (e *CodeServerExecutor) ExecContext(ctx context.Context, command, env []string) (string, string, error) {
	return e.Runtime.ExecCodeServer(ctx, command, env)
}
