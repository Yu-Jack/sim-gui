package kubeconfig

import (
	"fmt"
	"net"
	"os"

	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/clientcmd/api"
)

// AddContext will attempt to merge the context of the new instance kubeconfig into your existing
// kubeconfig file
func AddContext(fileName string, name, endpoint, port string, contents []byte) error {
	existingContent, err := os.ReadFile(fileName)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to read existing kubeconfig file %s: %w", fileName, err)
	}

	existingConfig := &api.Config{}
	if len(existingContent) > 0 {
		existingConfig, err = clientcmd.Load(existingContent)
		if err != nil {
			return fmt.Errorf("failed to load existing kubeconfig file %s: %w", fileName, err)
		}
	}

	newConfig, err := ConfigureKubeConfig(contents, name, endpoint, port)
	if err != nil {
		return fmt.Errorf("failed to configure kubeconfig for instance %s: %w", name, err)
	}

	mergedConfig := mergeKubeConfig(existingConfig, newConfig)
	return clientcmd.WriteToFile(*mergedConfig, fileName)
}

// ConfigureKubeConfig will massage the data for new instance kubeconfig to make it easier to merge
// and utilize once the kubeconfig's are merged
func ConfigureKubeConfig(contents []byte, name, endpoint, port string) (*api.Config, error) {
	config, err := clientcmd.Load(contents)
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig: %w", err)
	}
	if config.Clusters["default"] == nil || config.AuthInfos["default"] == nil || config.Contexts["default"] == nil {
		return nil, fmt.Errorf("kubeconfig must contain the default cluster, user and context")
	}

	// rename user to admin@name
	config.Clusters["default"].Server = "https://" + net.JoinHostPort(endpoint, port)
	newAuthInfoName := fmt.Sprintf("admin@%s", name)
	config.AuthInfos[newAuthInfoName] = config.AuthInfos["default"]
	delete(config.AuthInfos, "default")

	// rename cluster from default to name
	config.Clusters[name] = config.Clusters["default"]
	delete(config.Clusters, "default")

	// rename context from default to clustername
	config.Contexts[name] = config.Contexts["default"]
	delete(config.Contexts, "default")

	// update context with new values for cluster and user
	config.Contexts[name].AuthInfo = newAuthInfoName
	config.Contexts[name].Cluster = name

	// set current-context to new context name
	config.CurrentContext = name
	config.Clusters[name].InsecureSkipTLSVerify = true
	config.Clusters[name].CertificateAuthorityData = nil
	return config, nil
}

// mergeKubeConfig will merge the new config into an existing config, if existing config is empty then the new config is returned
func mergeKubeConfig(existing, new *api.Config) *api.Config {
	// input kubeconfig was empty, so return new config
	if existing == nil {
		return new
	}

	// initialize maps if they are nil
	if existing.Clusters == nil {
		existing.Clusters = make(map[string]*api.Cluster)
	}
	if existing.AuthInfos == nil {
		existing.AuthInfos = make(map[string]*api.AuthInfo)
	}
	if existing.Contexts == nil {
		existing.Contexts = make(map[string]*api.Context)
	}

	// append new config to existing config
	for name, value := range new.Clusters {
		existing.Clusters[name] = value
	}

	for name, value := range new.AuthInfos {
		existing.AuthInfos[name] = value
	}

	for name, value := range new.Contexts {
		existing.Contexts[name] = value
	}
	return existing
}

// ConfigureRuntimeKubeConfig configures a runtime kubeconfig by renaming the current context
func ConfigureRuntimeKubeConfig(contents []byte, name string) (*api.Config, error) {
	config, err := clientcmd.Load(contents)
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig: %w", err)
	}

	currentCtxName := config.CurrentContext
	if currentCtxName == "" {
		for k := range config.Contexts {
			currentCtxName = k
			break
		}
	}
	if currentCtxName == "" {
		return nil, fmt.Errorf("no context found in kubeconfig")
	}

	ctx := config.Contexts[currentCtxName]
	clusterName := ctx.Cluster
	userName := ctx.AuthInfo

	finalConfig := api.NewConfig()
	finalConfig.CurrentContext = name

	// Copy and rename context
	newCtx := ctx.DeepCopy()
	newCtx.Cluster = name
	newCtx.AuthInfo = fmt.Sprintf("admin@%s", name)
	finalConfig.Contexts[name] = newCtx

	// Copy and rename cluster
	if cluster, ok := config.Clusters[clusterName]; ok {
		finalConfig.Clusters[name] = cluster.DeepCopy()
	}

	// Copy and rename user
	if user, ok := config.AuthInfos[userName]; ok {
		finalConfig.AuthInfos[newCtx.AuthInfo] = user.DeepCopy()
	}

	return finalConfig, nil
}

// MergeAllConfigs merges multiple kubeconfigs into a single config
// Each config should already be configured with ConfigureKubeConfig
func MergeAllConfigs(configs []*api.Config) *api.Config {
	if len(configs) == 0 {
		return &api.Config{}
	}

	merged := &api.Config{
		Clusters:  make(map[string]*api.Cluster),
		AuthInfos: make(map[string]*api.AuthInfo),
		Contexts:  make(map[string]*api.Context),
	}

	for _, config := range configs {
		merged = mergeKubeConfig(merged, config)
	}

	// Set the first context as the current context
	if len(merged.Contexts) > 0 {
		for name := range merged.Contexts {
			merged.CurrentContext = name
			break
		}
	}

	return merged
}

// RemoveContext is called during instance deletion and will remove the context associated with instanceName from the kubeconfig file
func RemoveContext(fileName, instanceName string) error {
	existingContent, err := os.ReadFile(fileName)
	if err != nil {
		if os.IsNotExist(err) {
			// no fileName found, no further action needed
			return nil
		}
		return fmt.Errorf("failed to read existing kubeconfig file %s: %w", fileName, err)
	}
	config, err := clientcmd.Load(existingContent)
	if err != nil {
		return fmt.Errorf("error loading kubeconfig: %w", err)
	}
	delete(config.Contexts, instanceName)
	delete(config.Clusters, instanceName)
	delete(config.AuthInfos, instanceName)
	return clientcmd.WriteToFile(*config, fileName)
}
