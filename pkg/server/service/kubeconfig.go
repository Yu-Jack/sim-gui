package service

import (
	"fmt"
	"os"

	"github.com/Yu-Jack/sim-gui/pkg/kubeconfig"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/clientcmd/api"
)

func (s *Service) BuildWorkspaceKubeconfig(name, versionIDFilter string) ([]byte, []string, error) {
	ws, err := s.Store.GetWorkspace(name)
	if err != nil {
		return nil, nil, err
	}

	if len(ws.Versions) == 0 {
		return nil, nil, fmt.Errorf("no versions found in workspace %s", name)
	}

	var kubeconfigs []*api.Config
	var contexts []string

	for _, version := range ws.Versions {
		if versionIDFilter != "" && version.ID != versionIDFilter {
			continue
		}

		instanceName := fmt.Sprintf("%s-%s", name, version.ID)

		if version.Type == model.VersionTypeRuntime {
			content, err := os.ReadFile(version.KubeconfigPath)
			if err != nil {
				continue
			}
			config, err := kubeconfig.ConfigureRuntimeKubeConfig(content, instanceName)
			if err != nil {
				continue
			}
			kubeconfigs = append(kubeconfigs, config)
			contexts = append(contexts, instanceName)
			continue
		}

		containers, err := s.Docker.FindRunningContainer(instanceName)
		if err != nil || len(containers) == 0 {
			continue
		}

		content, err := s.Docker.ReadFile(instanceName, "/root/.sim/admin.kubeconfig")
		if err != nil {
			continue
		}

		endpoint, port, err := s.Docker.QueryExposedMapping(instanceName)
		if err != nil {
			continue
		}

		config, err := kubeconfig.ConfigureKubeConfig(content, instanceName, endpoint, port)
		if err != nil {
			continue
		}

		kubeconfigs = append(kubeconfigs, config)
		contexts = append(contexts, instanceName)
	}

	if len(kubeconfigs) == 0 {
		return nil, nil, fmt.Errorf("no running versions found in workspace %s", name)
	}

	mergedConfig := kubeconfig.MergeAllConfigs(kubeconfigs)
	data, err := clientcmd.Write(*mergedConfig)
	if err != nil {
		return nil, nil, err
	}
	return data, contexts, nil
}
