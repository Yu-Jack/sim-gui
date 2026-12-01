package executor

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
)

type RuntimeExecutor struct {
	kubeconfigPath string
}

func NewRuntimeExecutor(kubeconfigPath string) *RuntimeExecutor {
	return &RuntimeExecutor{
		kubeconfigPath: kubeconfigPath,
	}
}

func (e *RuntimeExecutor) Exec(command []string, env []string) (string, string, error) {
	return e.ExecContext(context.Background(), command, env)
}

func (e *RuntimeExecutor) ExecContext(ctx context.Context, command []string, env []string) (string, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Env = append(cmd.Env, fmt.Sprintf("KUBECONFIG=%s", e.kubeconfigPath))

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if ctx.Err() != nil {
			return stdout.String(), stderr.String(), ctx.Err()
		}
		return stdout.String(), stderr.String(), fmt.Errorf("command failed: %w, stderr: %s", err, stderr.String())
	}

	return stdout.String(), stderr.String(), nil
}
