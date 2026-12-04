package service

import (
	"context"
	"fmt"
	"net/url"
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

		running, err := s.Runtime.Running(context.Background(), instanceName)
		if err != nil {
			return nil, nil, fmt.Errorf("check simulator %s: %w", instanceName, err)
		}
		if !running {
			continue
		}

		content, err := s.Runtime.ReadFile(context.Background(), instanceName, "/root/.sim/admin.kubeconfig")
		if err != nil {
			return nil, nil, fmt.Errorf("read simulator %s kubeconfig: %w", instanceName, err)
		}

		endpoint, port, err := s.Runtime.Endpoint(context.Background(), instanceName)
		if err != nil {
			return nil, nil, fmt.Errorf("get simulator %s endpoint: %w", instanceName, err)
		}

		config, err := s.ConfigureSimulatorKubeconfig(content, instanceName, endpoint, port)
		if err != nil {
			return nil, nil, fmt.Errorf("configure simulator %s kubeconfig: %w", instanceName, err)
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

// ConfigureSimulatorKubeconfig keeps the simulator CA and original TLS name
// for Kubernetes NodePort access. Docker retains its existing configuration.
func (s *Service) ConfigureSimulatorKubeconfig(content []byte, name, endpoint, port string) (*api.Config, error) {
	config, err := kubeconfig.ConfigureKubeConfig(content, name, endpoint, port)
	if err != nil {
		return nil, err
	}
	if s.Kubernetes == nil {
		return config, nil
	}
	original, err := clientcmd.Load(content)
	if err != nil {
		return nil, fmt.Errorf("load simulator kubeconfig: %w", err)
	}
	cluster := original.Clusters["default"]
	if cluster == nil || cluster.InsecureSkipTLSVerify || len(cluster.CertificateAuthorityData) == 0 {
		return nil, fmt.Errorf("simulator kubeconfig does not provide a trusted certificate authority")
	}
	serverName := cluster.TLSServerName
	if serverName == "" {
		serverURL, err := url.Parse(cluster.Server)
		if err != nil || serverURL.Hostname() == "" {
			return nil, fmt.Errorf("simulator kubeconfig contains an invalid server address")
		}
		serverName = serverURL.Hostname()
	}
	config.Clusters[name].InsecureSkipTLSVerify = false
	config.Clusters[name].CertificateAuthorityData = cluster.CertificateAuthorityData
	config.Clusters[name].TLSServerName = serverName
	return config, nil
}
