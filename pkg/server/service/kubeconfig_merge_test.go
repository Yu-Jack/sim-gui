package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
	"k8s.io/client-go/tools/clientcmd"
)

type kubeconfigTestRuntime struct{ *fakeSimulatorRuntime }

func (k kubeconfigTestRuntime) ReadFile(context.Context, string, string) ([]byte, error) {
	return []byte(`apiVersion: v1
kind: Config
clusters:
- name: default
  cluster:
    server: https://localhost:6443
    certificate-authority-data: ZmFrZQ==
users:
- name: default
  user:
    client-certificate-data: ZmFrZQ==
    client-key-data: ZmFrZQ==
contexts:
- name: default
  context:
    cluster: default
    user: default
current-context: default
`), nil
}

func (k kubeconfigTestRuntime) Endpoint(_ context.Context, name string) (string, string, error) {
	return name + ".example.com", "443", nil
}

func TestWorkspaceKubeconfigKeepsDistinctEndpointsAndRuntimeTLS(t *testing.T) {
	dir := t.TempDir()
	runtimePath := filepath.Join(dir, "runtime.kubeconfig")
	runtimeConfig := `apiVersion: v1
kind: Config
clusters:
- name: cluster
  cluster:
    server: https://runtime.example.com
    certificate-authority-data: ZmFrZQ==
users:
- name: user
  user:
    token: example
contexts:
- name: context
  context:
    cluster: cluster
    user: user
current-context: context
`
	if err := os.WriteFile(runtimePath, []byte(runtimeConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := jsonstore.NewJSONStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateWorkspace(model.Workspace{Name: "example", Versions: []model.Version{
		{ID: "v1", Type: model.VersionTypeSupportBundle},
		{ID: "v2", Type: model.VersionTypeSupportBundle},
		{ID: "v3", Type: model.VersionTypeRuntime, KubeconfigPath: runtimePath},
	}}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: st, UserKey: "github-101", Kubernetes: &simruntime.Kubernetes{},
		Runtime: kubeconfigTestRuntime{&fakeSimulatorRuntime{running: true}}}
	data, contexts, err := svc.BuildWorkspaceKubeconfig("example", "")
	if err != nil {
		t.Fatal(err)
	}
	config, err := clientcmd.Load(data)
	if err != nil || len(contexts) != 3 || len(config.Contexts) != 3 {
		t.Fatalf("invalid merged config: contexts=%v err=%v", contexts, err)
	}
	for _, version := range []string{"v1", "v2"} {
		host := svc.InstanceName("example", version) + ".example.com"
		cluster := config.Clusters["example-"+version]
		if cluster == nil || cluster.Server != "https://"+host || cluster.TLSServerName != host ||
			!cluster.InsecureSkipTLSVerify || len(cluster.CertificateAuthorityData) != 0 {
			t.Fatalf("invalid simulator cluster %s: %+v", version, cluster)
		}
		auth := config.AuthInfos[config.Contexts["example-"+version].AuthInfo]
		if string(auth.ClientCertificateData) != "fake" || string(auth.ClientKeyData) != "fake" {
			t.Fatalf("simulator credentials lost: %+v", auth)
		}
	}
	cluster := config.Clusters["example-v3"]
	if cluster == nil || cluster.Server != "https://runtime.example.com" || cluster.InsecureSkipTLSVerify ||
		string(cluster.CertificateAuthorityData) != "fake" {
		t.Fatalf("runtime TLS changed: %+v", cluster)
	}
}
