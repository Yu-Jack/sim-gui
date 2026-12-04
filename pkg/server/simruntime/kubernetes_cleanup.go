package simruntime

import (
	"context"
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
)

func (k *Kubernetes) cleanLegacyState(ctx context.Context, stateSubPath string) (result error) {
	root := int64(0)
	deadline := int64(120)
	pods := k.client.CoreV1().Pods(k.config.Namespace)
	pod, err := pods.Create(ctx, &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: "sim-gui-state-cleanup-",
			Labels:       map[string]string{"sim-gui.io/state-cleanup": "true"},
		},
		Spec: corev1.PodSpec{
			NodeName: k.config.NodeName, RestartPolicy: corev1.RestartPolicyNever,
			AutomountServiceAccountToken: boolPtr(false),
			ActiveDeadlineSeconds:        &deadline,
			Containers: []corev1.Container{{
				Name: "cleanup", Image: k.config.Image,
				Command: []string{"find", "/state", "-mindepth", "1", "-delete"},
				SecurityContext: &corev1.SecurityContext{
					RunAsUser: &root, RunAsGroup: &root,
					AllowPrivilegeEscalation: boolPtr(false),
					ReadOnlyRootFilesystem:   boolPtr(true),
					Capabilities: &corev1.Capabilities{
						Drop: []corev1.Capability{"ALL"},
						Add:  []corev1.Capability{"DAC_OVERRIDE", "FOWNER"},
					},
				},
				VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/state", SubPath: stateSubPath}},
			}},
			Volumes: []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: k.config.ClaimName},
			}}},
		},
	}, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("create legacy state cleanup pod: %w", err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := pods.Delete(cleanupCtx, pod.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			result = errors.Join(result, fmt.Errorf("delete legacy state cleanup pod: %w", err))
			return
		}
		if err := wait.PollUntilContextCancel(cleanupCtx, 200*time.Millisecond, true, func(ctx context.Context) (bool, error) {
			_, err := pods.Get(ctx, pod.Name, metav1.GetOptions{})
			if apierrors.IsNotFound(err) {
				return true, nil
			}
			return false, err
		}); err != nil {
			result = errors.Join(result, fmt.Errorf("wait for legacy state cleanup pod deletion: %w", err))
		}
	}()

	waitCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := wait.PollUntilContextCancel(waitCtx, 200*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		current, err := pods.Get(ctx, pod.Name, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		switch current.Status.Phase {
		case corev1.PodSucceeded:
			return true, nil
		case corev1.PodFailed:
			for _, status := range current.Status.ContainerStatuses {
				if terminated := status.State.Terminated; terminated != nil {
					return false, fmt.Errorf("cleanup pod failed with exit code %d: %s %s",
						terminated.ExitCode, terminated.Reason, terminated.Message)
				}
			}
			return false, fmt.Errorf("cleanup pod failed: %s %s", current.Status.Reason, current.Status.Message)
		default:
			return false, nil
		}
	}); err != nil {
		return fmt.Errorf("wait for legacy state cleanup: %w", err)
	}
	return nil
}
