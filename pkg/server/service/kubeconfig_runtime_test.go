package service

import (
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
)

func TestKubernetesSimulatorKubeconfigUsesPassthroughSNI(t *testing.T) {
	const source = `apiVersion: v1
kind: Config
clusters:
- name: default
  cluster:
    server: https://localhost:6443
    certificate-authority-data: dGVzdA==
users:
- name: default
  user:
    token: example
contexts:
- name: default
  context:
    cluster: default
    user: default
current-context: default
`
	svc := &Service{Kubernetes: &simruntime.Kubernetes{}}
	config, err := svc.ConfigureSimulatorKubeconfig([]byte(source), "example-v1", "sim-v1.example.com", "443")
	if err != nil {
		t.Fatal(err)
	}

	cluster := config.Clusters["example-v1"]
	if cluster.Server != "https://sim-v1.example.com" || !cluster.InsecureSkipTLSVerify ||
		len(cluster.CertificateAuthorityData) != 0 || cluster.CertificateAuthority != "" || cluster.TLSServerName != "sim-v1.example.com" ||
		config.AuthInfos["admin@example-v1"].Token != "example" {
		t.Fatalf("unexpected cluster config: %+v", cluster)
	}
	if _, err := svc.ConfigureSimulatorKubeconfig([]byte(source), "example-v1", "sim-v1.example.com", "30001"); err == nil {
		t.Fatal("expected error for non-passthrough port")
	}
}
