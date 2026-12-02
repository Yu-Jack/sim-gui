package utils

import (
	"fmt"

	"github.com/Yu-Jack/sim-gui/pkg/docker"
	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func FindLatestAvailableExecutor(name string, ws *model.Workspace, dockerCli *docker.Client) (executor.Executor, error) {
	for i := len(ws.Versions) - 1; i >= 0; i-- {
		v := ws.Versions[i]
		if v.Type == model.VersionTypeRuntime {
			return executor.NewRuntimeExecutor(v.KubeconfigPath), nil
		}

		iname := fmt.Sprintf("%s-%s", name, v.ID)
		containers, err := dockerCli.FindRunningContainer(iname)
		if err == nil && len(containers) > 0 {
			return executor.NewContainerExecutor(dockerCli, iname), nil
		}
	}
	return nil, fmt.Errorf("no running simulator or runtime cluster found")
}

func ExecKubectl(exec executor.Executor, args ...string) (string, string, error) {
	cmd := append([]string{"kubectl"}, args...)
	env := []string{"KUBECONFIG=/root/.sim/admin.kubeconfig"}
	return exec.Exec(cmd, env)
}
