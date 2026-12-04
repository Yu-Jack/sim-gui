package simruntime

import (
	"bytes"
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"
)

func (k *Kubernetes) Exec(ctx context.Context, name string, command, env []string) (string, string, error) {
	return k.exec(ctx, name, "simulator", command, env)
}

func (k *Kubernetes) exec(ctx context.Context, name, container string, command, env []string) (string, string, error) {
	if len(command) == 0 {
		return "", "", fmt.Errorf("command is required")
	}
	if k.rest == nil {
		return "", "", fmt.Errorf("kubernetes REST configuration is required for exec")
	}
	running, err := k.containerRunning(ctx, name, container)
	if err != nil {
		return "", "", err
	}
	if !running {
		return "", "", fmt.Errorf("%s container %s is not running", container, name)
	}
	pod, err := k.pod(ctx, name)
	if err != nil {
		return "", "", err
	}
	if pod == nil {
		return "", "", fmt.Errorf("simulator pod %s no longer exists", name)
	}
	if len(env) > 0 {
		cmd := make([]string, 0, len(env)+len(command)+1)
		cmd = append(cmd, "env")
		cmd = append(cmd, env...)
		command = append(cmd, command...)
	}
	restClient := k.client.CoreV1().RESTClient()
	if restClient == nil {
		return "", "", fmt.Errorf("kubernetes REST client is required for exec")
	}
	req := restClient.Post().Resource("pods").Name(pod.Name).Namespace(k.config.Namespace).SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: container, Command: command, Stdout: true, Stderr: true,
		}, scheme.ParameterCodec)
	exec, err := remotecommand.NewSPDYExecutor(k.rest, "POST", req.URL())
	if err != nil {
		return "", "", fmt.Errorf("create simulator exec: %w", err)
	}
	var stdout, stderr bytes.Buffer
	if err := exec.StreamWithContext(ctx, remotecommand.StreamOptions{Stdout: &stdout, Stderr: &stderr}); err != nil {
		return stdout.String(), stderr.String(), fmt.Errorf("execute in simulator %s: %w", name, err)
	}
	return stdout.String(), stderr.String(), nil
}

func (k *Kubernetes) ReadFile(ctx context.Context, name, path string) ([]byte, error) {
	stdout, _, err := k.Exec(ctx, name, []string{"cat", "--", path}, nil)
	if err != nil {
		return nil, err
	}
	return []byte(stdout), nil
}
