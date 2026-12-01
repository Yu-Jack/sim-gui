package executor

import "context"

type Executor interface {
	Exec(command []string, env []string) (string, string, error)
}

// ContextExecutor is an optional extension of Executor that honors context cancellation.
type ContextExecutor interface {
	Executor
	ExecContext(ctx context.Context, command []string, env []string) (string, string, error)
}

type boundContextExecutor struct {
	ctx   context.Context
	inner Executor
}

// WithContext returns an Executor that forwards Exec calls to inner.ExecContext(ctx, ...)
// when inner implements ContextExecutor, and checks ctx.Err() before executing.
func WithContext(ctx context.Context, inner Executor) Executor {
	if ctx == nil || inner == nil {
		return inner
	}
	return &boundContextExecutor{ctx: ctx, inner: inner}
}

func (b *boundContextExecutor) Exec(command []string, env []string) (string, string, error) {
	return b.ExecContext(b.ctx, command, env)
}

func (b *boundContextExecutor) ExecContext(ctx context.Context, command []string, env []string) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if ce, ok := b.inner.(ContextExecutor); ok {
		return ce.ExecContext(ctx, command, env)
	}
	return b.inner.Exec(command, env)
}
