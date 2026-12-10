package simruntime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/wait"
)

func (k *Kubernetes) deployment(ctx context.Context, name string) (bool, error) {
	deployment, err := k.client.AppsV1().Deployments(k.config.Namespace).Get(ctx, k.objectName(name), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get simulator deployment: %w", err)
	}
	if err := k.checkOwnership(deployment.Labels, deployment.Annotations, name); err != nil {
		return false, err
	}
	return deployment.Spec.Replicas == nil || *deployment.Spec.Replicas > 0, nil
}

// Active reports whether a simulator deployment is configured to run.
func (k *Kubernetes) Active(ctx context.Context, name string) (bool, error) {
	return k.deployment(ctx, name)
}

func (k *Kubernetes) pod(ctx context.Context, name string) (*corev1.Pod, error) {
	pods, err := k.client.CoreV1().Pods(k.config.Namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labels.Set(k.labels(name)).AsSelector().String(),
	})
	if err != nil {
		return nil, fmt.Errorf("list simulator pods: %w", err)
	}
	var result *corev1.Pod
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.DeletionTimestamp != nil {
			continue
		}
		if result != nil {
			return nil, fmt.Errorf("multiple simulator pods found for %s", name)
		}
		result = pod
	}
	return result, nil
}

func (k *Kubernetes) Running(ctx context.Context, name string) (bool, error) {
	return k.containerRunning(ctx, name, "simulator")
}

func (k *Kubernetes) containerRunning(ctx context.Context, name, containerName string) (bool, error) {
	running, err := k.deployment(ctx, name)
	if err != nil || !running {
		return false, err
	}
	pod, err := k.pod(ctx, name)
	if err != nil || pod == nil {
		return false, err
	}
	for _, status := range pod.Status.ContainerStatuses {
		if status.Name == containerName {
			return status.State.Running != nil, nil
		}
	}
	return false, nil
}

// Ready reports the current Pod's readiness rather than a persisted readiness
// flag, which may refer to a previous Pod.
func (k *Kubernetes) Ready(ctx context.Context, name string) (bool, error) {
	running, err := k.deployment(ctx, name)
	if err != nil || !running {
		return false, err
	}
	pod, err := k.pod(ctx, name)
	if err != nil || pod == nil {
		return false, err
	}
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			return condition.Status == corev1.ConditionTrue, nil
		}
	}
	return false, nil
}

// Readiness returns current readiness for a batch of simulator names using
// one deployment list and one pod list.
func (k *Kubernetes) Readiness(ctx context.Context, names []string) (map[string]bool, error) {
	result := make(map[string]bool, len(names))
	wanted := make(map[string]string, len(names))
	for _, name := range names {
		result[name] = false
		wanted[k.objectName(name)] = name
	}
	if len(names) == 0 {
		return result, nil
	}
	selector := managedByLabel + "=sim-gui"
	deployments, err := k.client.AppsV1().Deployments(k.config.Namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, fmt.Errorf("list simulator deployments: %w", err)
	}
	active := make(map[string]bool)
	for _, deployment := range deployments.Items {
		name, ok := wanted[deployment.Name]
		if !ok {
			continue
		}
		if err := k.checkOwnership(deployment.Labels, deployment.Annotations, name); err != nil {
			return nil, err
		}
		active[deployment.Name] = deployment.Spec.Replicas == nil || *deployment.Spec.Replicas > 0
	}
	pods, err := k.client.CoreV1().Pods(k.config.Namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, fmt.Errorf("list simulator pods: %w", err)
	}
	seen := make(map[string]bool)
	for _, pod := range pods.Items {
		instance := pod.Labels[instanceLabel]
		name, ok := wanted[instance]
		if !ok || !active[instance] || pod.DeletionTimestamp != nil {
			continue
		}
		if seen[instance] {
			return nil, fmt.Errorf("multiple simulator pods found for %s", name)
		}
		seen[instance] = true
		for _, condition := range pod.Status.Conditions {
			if condition.Type == corev1.PodReady {
				result[name] = condition.Status == corev1.ConditionTrue
				break
			}
		}
	}
	return result, nil
}

func (k *Kubernetes) Stop(ctx context.Context, name string) error {
	deployments := k.client.AppsV1().Deployments(k.config.Namespace)
	deployment, err := deployments.Get(ctx, k.objectName(name), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get simulator deployment: %w", err)
	}
	if err := k.checkOwnership(deployment.Labels, deployment.Annotations, name); err != nil {
		return err
	}
	zero := int32(0)
	deployment.Spec.Replicas = &zero
	if _, err := deployments.Update(ctx, deployment, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("stop simulator deployment: %w", err)
	}
	return nil
}

func (k *Kubernetes) Clean(ctx context.Context, name string) error {
	deployments := k.client.AppsV1().Deployments(k.config.Namespace)
	services := k.client.CoreV1().Services(k.config.Namespace)
	objectName := k.objectName(name)
	deployment, err := deployments.Get(ctx, objectName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("get simulator deployment: %w", err)
	}
	deploymentExists := err == nil
	if deploymentExists {
		if err := k.checkOwnership(deployment.Labels, deployment.Annotations, name); err != nil {
			return err
		}
	}
	service, err := services.Get(ctx, objectName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("get simulator service: %w", err)
	}
	serviceExists := err == nil
	if serviceExists {
		if err := k.checkOwnership(service.Labels, service.Annotations, name); err != nil {
			return err
		}
	}
	routes := k.routes.Resource(simulatorRouteResource).Namespace(k.config.Namespace)
	route, err := routes.Get(ctx, objectName, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("get simulator route: %w", err)
	}
	routeExists := err == nil
	if routeExists {
		if err := k.validateSimulatorRoute(route, name, route.GetAnnotations()[bundleAnnotation]); err != nil {
			return err
		}
	}
	bundleRel := ""
	if deploymentExists {
		bundleRel = deployment.Annotations[bundleAnnotation]
	}
	if serviceExists {
		serviceBundle := service.Annotations[bundleAnnotation]
		if bundleRel != "" && bundleRel != serviceBundle {
			return fmt.Errorf("simulator deployment and service reference different bundles")
		}
		bundleRel = serviceBundle
	}
	if routeExists {
		routeBundle := route.GetAnnotations()[bundleAnnotation]
		if bundleRel != "" && bundleRel != routeBundle {
			return fmt.Errorf("simulator resources reference different bundles")
		}
		bundleRel = routeBundle
	}
	if deploymentExists {
		policy := metav1.DeletePropagationForeground
		if err := deployments.Delete(ctx, objectName, metav1.DeleteOptions{PropagationPolicy: &policy}); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("delete simulator deployment: %w", err)
		}
	}
	if deploymentExists || serviceExists || routeExists {
		waitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := wait.PollUntilContextCancel(waitCtx, 200*time.Millisecond, true, func(ctx context.Context) (bool, error) {
			pods, err := k.client.CoreV1().Pods(k.config.Namespace).List(ctx, metav1.ListOptions{
				LabelSelector: labels.Set(k.labels(name)).AsSelector().String(),
			})
			return err == nil && len(pods.Items) == 0, err
		}); err != nil {
			return fmt.Errorf("wait for simulator pods to stop: %w", err)
		}

		bundleRel = filepath.FromSlash(bundleRel)
		parts := strings.Split(bundleRel, string(os.PathSeparator))
		if len(parts) < 6 || parts[0] != "users" || parts[2] != "workspaces" ||
			parts[1] == "." || parts[1] == ".." || parts[3] == "." || parts[3] == ".." ||
			parts[4] == "." || parts[4] == ".." || parts[5] != "extracted" {
			return fmt.Errorf("invalid simulator bundle path %q", bundleRel)
		}
		dataDir, err := filepath.EvalSymlinks(k.config.DataDir)
		if err != nil {
			return fmt.Errorf("resolve data directory: %w", err)
		}
		versionDir := filepath.Join(k.config.DataDir, "users", parts[1], "workspaces", parts[3], parts[4])
		resolvedVersionDir, err := filepath.EvalSymlinks(versionDir)
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("resolve simulator version directory: %w", err)
		}
		if err == nil && resolvedVersionDir != filepath.Join(dataDir, "users", parts[1], "workspaces", parts[3], parts[4]) {
			return fmt.Errorf("simulator version directory contains a symbolic link")
		}
		statePath := filepath.Join(versionDir, ".sim-runtime")
		if err := os.RemoveAll(statePath); err != nil {
			if !os.IsPermission(err) {
				return fmt.Errorf("remove simulator state: %w", err)
			}
			info, statErr := os.Lstat(statePath)
			if statErr != nil {
				return fmt.Errorf("inspect simulator state after removal failed (%v): %w", err, statErr)
			}
			if !info.IsDir() {
				return fmt.Errorf("simulator state is not a directory after removal failed: %w", err)
			}
			stateSubPath := filepath.ToSlash(filepath.Join("users", parts[1], "workspaces", parts[3], parts[4], ".sim-runtime"))
			if repairErr := k.cleanLegacyState(ctx, stateSubPath); repairErr != nil {
				return fmt.Errorf("remove simulator state: %w; legacy cleanup: %w", err, repairErr)
			}
			if err := os.RemoveAll(statePath); err != nil {
				return fmt.Errorf("remove simulator state after legacy cleanup: %w", err)
			}
		}
	}
	if routeExists {
		if err := routes.Delete(ctx, objectName, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("delete simulator route: %w", err)
		}
	}
	if !serviceExists {
		return nil
	}
	if err := services.Delete(ctx, objectName, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete simulator service: %w", err)
	}
	return nil
}

func (k *Kubernetes) Endpoint(ctx context.Context, name string) (string, string, error) {
	service, err := k.client.CoreV1().Services(k.config.Namespace).Get(ctx, k.objectName(name), metav1.GetOptions{})
	if err != nil {
		return "", "", fmt.Errorf("get simulator service: %w", err)
	}
	if err := k.checkOwnership(service.Labels, service.Annotations, name); err != nil {
		return "", "", err
	}
	if err := k.validateSimulatorService(service, name); err != nil {
		return "", "", err
	}
	route, err := k.routes.Resource(simulatorRouteResource).Namespace(k.config.Namespace).Get(ctx, k.objectName(name), metav1.GetOptions{})
	if err != nil {
		return "", "", fmt.Errorf("get simulator route: %w", err)
	}
	if err := k.validateSimulatorRoute(route, name, service.Annotations[bundleAnnotation]); err != nil {
		return "", "", err
	}
	return k.simulatorHostname(name), "443", nil
}

func (k *Kubernetes) WaitReady(ctx context.Context, name string) error {
	return wait.PollUntilContextCancel(ctx, time.Second, true, func(ctx context.Context) (bool, error) {
		started, err := k.deployment(ctx, name)
		if err != nil {
			return false, err
		}
		if !started {
			return false, fmt.Errorf("simulator %s was stopped before becoming ready", name)
		}
		return k.Ready(ctx, name)
	})
}
