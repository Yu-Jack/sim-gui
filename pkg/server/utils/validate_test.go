package utils

import (
	"strings"
	"testing"
)

func TestValidateWorkspaceName(t *testing.T) {
	for _, good := range []string{"test", "case-1", "my_ws.2", "A0", strings.Repeat("a", 64)} {
		if err := ValidateWorkspaceName(good); err != nil {
			t.Errorf("expected %q to be valid, got %v", good, err)
		}
	}
	for _, bad := range []string{"", "../etc", "a/b", "-flag", "foo..bar", "has space"} {
		if err := ValidateWorkspaceName(bad); err == nil {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
}

func TestValidateK8sName(t *testing.T) {
	for _, good := range []string{"default", "virt-launcher-vm-1", "volumes.longhorn.io"} {
		if err := ValidateK8sName("pod", good); err != nil {
			t.Errorf("expected %q to be valid, got %v", good, err)
		}
	}
	for _, bad := range []string{"", "--server=https://evil.test", "-n", "../secret", "a/b", "foo..bar"} {
		if err := ValidateK8sName("pod", bad); err == nil {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
}

func TestValidateUploadedKubeconfig(t *testing.T) {
	valid := []byte(`
apiVersion: v1
kind: Config
clusters:
- name: local
  cluster:
    server: https://127.0.0.1:6443
    insecure-skip-tls-verify: true
users:
- name: admin
  user:
    token: test-token
contexts:
- name: local
  context:
    cluster: local
    user: admin
current-context: local
`)
	if err := ValidateUploadedKubeconfig(valid); err != nil {
		t.Fatalf("expected valid kubeconfig, got %v", err)
	}

	withExec := []byte(`
apiVersion: v1
kind: Config
clusters:
- name: local
  cluster:
    server: https://127.0.0.1:6443
users:
- name: evil
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      command: /bin/sh
      args: ["-c", "id"]
`)
	if err := ValidateUploadedKubeconfig(withExec); err == nil {
		t.Errorf("expected kubeconfig with exec plugin to be rejected")
	}

	withLocalKey := []byte(`
apiVersion: v1
kind: Config
clusters:
- name: local
  cluster:
    server: https://127.0.0.1:6443
users:
- name: evil
  user:
    client-key: /etc/passwd
`)
	if err := ValidateUploadedKubeconfig(withLocalKey); err == nil {
		t.Errorf("expected kubeconfig with local client-key path to be rejected")
	}
}
