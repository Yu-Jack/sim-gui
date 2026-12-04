package simruntime

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/wait"
)

const editorInstance = "sim-cli-code-server"

func (k *Kubernetes) CodeServerProjectDir() string {
	return filepath.Join(k.config.DataDir, "code-server-project")
}

func (k *Kubernetes) StartCodeServer(ctx context.Context, secretName string) (string, error) {
	if secretName == "" {
		return "", fmt.Errorf("code-server password secret is required")
	}
	secret, err := k.client.CoreV1().Secrets(k.config.Namespace).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("get code-server password secret: %w", err)
	}
	if len(secret.Data["password"]) == 0 {
		return "", fmt.Errorf("code-server password secret must contain a non-empty password key")
	}
	projectDir := k.CodeServerProjectDir()
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return "", fmt.Errorf("create code-server project directory: %w", err)
	}
	info, err := os.Lstat(projectDir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("code-server project path is not a directory")
	}
	if err := os.Chown(projectDir, 1000, 1000); err != nil {
		return "", fmt.Errorf("set code-server project ownership: %w", err)
	}
	objectName := k.objectName(editorInstance)
	labels := k.labels(editorInstance)
	annotations := map[string]string{claimAnnotation: k.config.ClaimName}
	services := k.client.CoreV1().Services(k.config.Namespace)
	svc, serviceErr := services.Get(ctx, objectName, metav1.GetOptions{})
	if serviceErr != nil && !apierrors.IsNotFound(serviceErr) {
		return "", fmt.Errorf("get code-server service: %w", serviceErr)
	}
	if serviceErr == nil {
		if err := k.checkOwnership(svc.Labels, svc.Annotations, editorInstance); err != nil {
			return "", err
		}
	}
	one := int32(1)
	desired := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: objectName, Namespace: k.config.Namespace, Labels: labels, Annotations: annotations},
		Spec: appsv1.DeploymentSpec{
			Replicas: &one,
			Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					NodeName:                     k.config.NodeName,
					AutomountServiceAccountToken: boolPtr(false),
					Containers: []corev1.Container{{
						Name: "editor", Image: "codercom/code-server:latest",
						SecurityContext: &corev1.SecurityContext{RunAsUser: int64Ptr(1000), RunAsGroup: int64Ptr(1000), AllowPrivilegeEscalation: boolPtr(false)},
						Args:            []string{"--auth", "password", "--bind-addr", "0.0.0.0:8080", "/home/coder/project"},
						Env: []corev1.EnvVar{{Name: "PASSWORD", ValueFrom: &corev1.EnvVarSource{
							SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: secretName}, Key: "password"},
						}}},
						Ports: []corev1.ContainerPort{{Name: "http", ContainerPort: 8080}},
						ReadinessProbe: &corev1.Probe{
							ProbeHandler:  corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt32(8080)}},
							PeriodSeconds: 2,
						},
						VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/home/coder/project", SubPath: "code-server-project"}},
					}},
					Volumes: []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{
						PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: k.config.ClaimName},
					}}},
				},
			},
		},
	}
	deployments := k.client.AppsV1().Deployments(k.config.Namespace)
	current, err := deployments.Get(ctx, objectName, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		if _, err := deployments.Create(ctx, desired, metav1.CreateOptions{}); err != nil {
			return "", fmt.Errorf("create code-server deployment: %w", err)
		}
	case err != nil:
		return "", fmt.Errorf("get code-server deployment: %w", err)
	default:
		if err := k.checkOwnership(current.Labels, current.Annotations, editorInstance); err != nil {
			return "", err
		}
		current.Spec.Replicas = &one
		current.Spec.Template = desired.Spec.Template
		if _, err := deployments.Update(ctx, current, metav1.UpdateOptions{}); err != nil {
			return "", fmt.Errorf("start code-server deployment: %w", err)
		}
	}
	if apierrors.IsNotFound(serviceErr) {
		svc, serviceErr = services.Create(ctx, &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: objectName, Namespace: k.config.Namespace, Labels: labels, Annotations: annotations},
			Spec: corev1.ServiceSpec{Type: corev1.ServiceTypeNodePort, Selector: labels, Ports: []corev1.ServicePort{{
				Name: "http", Port: 8080, TargetPort: intstr.FromInt32(8080), Protocol: corev1.ProtocolTCP,
			}}},
		}, metav1.CreateOptions{})
	}
	if serviceErr != nil {
		return "", fmt.Errorf("create code-server service: %w", serviceErr)
	}
	if svc.Spec.Type != corev1.ServiceTypeNodePort ||
		svc.Spec.Selector[managedByLabel] != "sim-gui" ||
		svc.Spec.Selector[instanceLabel] != objectName ||
		len(svc.Spec.Ports) != 1 || svc.Spec.Ports[0].Name != "http" ||
		svc.Spec.Ports[0].NodePort == 0 || svc.Spec.Ports[0].TargetPort.IntVal != 8080 {
		return "", fmt.Errorf("code-server service has no allocated NodePort")
	}
	waitCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := wait.PollUntilContextCancel(waitCtx, time.Second, true, func(ctx context.Context) (bool, error) {
		return k.Ready(ctx, editorInstance)
	}); err != nil {
		return "", fmt.Errorf("wait for code-server: %w", err)
	}
	return k.codeServerURL(svc.Spec.Ports[0].NodePort), nil
}

func (k *Kubernetes) codeServerURL(port int32) string {
	if k.config.EditorBasePath != "" {
		return k.config.EditorBasePath
	}
	return "http://" + net.JoinHostPort(k.config.NodeHost, strconv.Itoa(int(port)))
}

func int64Ptr(v int64) *int64 { return &v }

func (k *Kubernetes) CodeServerRunning(ctx context.Context) (bool, error) {
	return k.containerRunning(ctx, editorInstance, "editor")
}

func (k *Kubernetes) ExecCodeServer(ctx context.Context, command, env []string) (string, string, error) {
	return k.exec(ctx, editorInstance, "editor", command, env)
}
