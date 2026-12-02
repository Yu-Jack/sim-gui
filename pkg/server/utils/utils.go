package utils

import (
	"github.com/Yu-Jack/sim-gui/pkg/executor"
)

func ExecKubectl(exec executor.Executor, args ...string) (string, string, error) {
	cmd := append([]string{"kubectl"}, args...)
	env := []string{"KUBECONFIG=/root/.sim/admin.kubeconfig"}
	return exec.Exec(cmd, env)
}
