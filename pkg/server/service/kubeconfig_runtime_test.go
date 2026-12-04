package service

import (
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
)

func TestKubernetesSimulatorKubeconfigKeepsTLSVerification(t *testing.T) {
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
	config, err := svc.ConfigureSimulatorKubeconfig([]byte(source), "example-v1", "2001:db8::1", "30001")
	if err != nil {
		t.Fatal(err)
	}
	cluster := config.Clusters["example-v1"]
	if cluster.Server != "https://[2001:db8::1]:30001" || cluster.InsecureSkipTLSVerify ||
		string(cluster.CertificateAuthorityData) != "test" || cluster.TLSServerName != "localhost" {
		t.Fatalf("unexpected cluster config: %+v", cluster)
	}
	invalid := strings.Replace(source, "    certificate-authority-data: dGVzdA==\n", "", 1)
	if _, err := svc.ConfigureSimulatorKubeconfig([]byte(invalid), "example-v1", "192.0.2.1", "30001"); err == nil {
		t.Fatal("expected error for missing certificate authority")
	}
}
