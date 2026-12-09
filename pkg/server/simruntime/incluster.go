package simruntime

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func NewInCluster(ctx context.Context, dataDir string) (*Kubernetes, error) {
	podName := strings.TrimSpace(os.Getenv("SIM_GUI_POD_NAME"))
	containerName := strings.TrimSpace(os.Getenv("SIM_GUI_CONTAINER_NAME"))
	if containerName == "" {
		containerName = "sim-gui"
	}
	claimName := strings.TrimSpace(os.Getenv("SIM_GUI_PVC_NAME"))
	nodeHost := strings.TrimSpace(os.Getenv("SIM_GUI_NODE_HOST"))
	image := strings.TrimSpace(os.Getenv("SIM_GUI_SIMULATOR_IMAGE"))
	if podName == "" || claimName == "" || nodeHost == "" || image == "" {
		return nil, fmt.Errorf("SIM_GUI_POD_NAME, SIM_GUI_PVC_NAME, SIM_GUI_NODE_HOST and SIM_GUI_SIMULATOR_IMAGE are required")
	}
	if net.ParseIP(nodeHost) == nil && len(validation.IsDNS1123Subdomain(nodeHost)) != 0 {
		return nil, fmt.Errorf("SIM_GUI_NODE_HOST must be an IP address or DNS name without a port")
	}
	namespaceBytes, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace")
	if err != nil {
		return nil, fmt.Errorf("read Kubernetes namespace: %w", err)
	}
	namespace := strings.TrimSpace(string(namespaceBytes))
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("load in-cluster configuration: %w", err)
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create Kubernetes client: %w", err)
	}
	routes, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create Kubernetes dynamic client: %w", err)
	}
	pod, err := client.CoreV1().Pods(namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("get sim-gui pod: %w", err)
	}
	if pod.Spec.NodeName == "" {
		return nil, fmt.Errorf("sim-gui pod has not been scheduled")
	}
	claim, err := client.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, claimName, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("get data PVC: %w", err)
	}
	rwo := false
	for _, mode := range claim.Spec.AccessModes {
		if mode == corev1.ReadWriteOnce {
			rwo = true
		}
	}
	if !rwo {
		return nil, fmt.Errorf("data PVC must support ReadWriteOnce")
	}
	if err := validateDataMount(pod, containerName, claimName, dataDir); err != nil {
		return nil, err
	}
	rt, err := NewKubernetes(client, config, KubernetesConfig{
		Namespace: namespace, ClaimName: claimName, DataDir: dataDir,
		NodeName: pod.Spec.NodeName, NodeHost: nodeHost, Image: image,
		EditorBasePath:        strings.TrimSpace(os.Getenv("SIM_GUI_CODE_SERVER_BASE_PATH")),
		SimulatorDomain:       strings.TrimSpace(os.Getenv("SIM_GUI_SIMULATOR_DOMAIN")),
		SimulatorEntryPoint:   strings.TrimSpace(os.Getenv("SIM_GUI_SIMULATOR_ENTRYPOINT")),
		SimulatorIngressClass: strings.TrimSpace(os.Getenv("SIM_GUI_SIMULATOR_INGRESS_CLASS")),
		RouteClient:           routes,
	})
	if err != nil {
		return nil, err
	}
	if err := rt.ReconcileNode(ctx); err != nil {
		return nil, err
	}
	return rt, nil
}

func validateDataMount(pod *corev1.Pod, containerName, claimName, dataDir string) error {
	volumeNames := make(map[string]bool)
	for _, volume := range pod.Spec.Volumes {
		if volume.PersistentVolumeClaim != nil && volume.PersistentVolumeClaim.ClaimName == claimName &&
			!volume.PersistentVolumeClaim.ReadOnly {
			volumeNames[volume.Name] = true
		}
	}
	for _, container := range pod.Spec.Containers {
		if container.Name != containerName {
			continue
		}
		for _, mount := range container.VolumeMounts {
			if volumeNames[mount.Name] && filepath.Clean(mount.MountPath) == filepath.Clean(dataDir) &&
				mount.SubPath == "" && mount.SubPathExpr == "" && !mount.ReadOnly {
				return nil
			}
		}
	}
	return fmt.Errorf("data directory %s must mount the root of PVC %s read-write", dataDir, claimName)
}

// ReconcileNode moves managed deployments to the node hosting this sim-gui
// instance after it has been rescheduled.
func (k *Kubernetes) ReconcileNode(ctx context.Context) error {
	deployments := k.client.AppsV1().Deployments(k.config.Namespace)
	list, err := deployments.List(ctx, metav1.ListOptions{
		LabelSelector: managedByLabel + "=sim-gui",
	})
	if err != nil {
		return fmt.Errorf("list managed deployments: %w", err)
	}
	for i := range list.Items {
		deployment := &list.Items[i]
		if deployment.Annotations[claimAnnotation] != k.config.ClaimName ||
			deployment.Labels[instanceLabel] != deployment.Name ||
			deployment.Spec.Template.Spec.NodeName == k.config.NodeName {
			continue
		}
		deployment.Spec.Template.Spec.NodeName = k.config.NodeName
		if _, err := deployments.Update(ctx, deployment, metav1.UpdateOptions{}); err != nil {
			return fmt.Errorf("move deployment %s to node %s: %w", deployment.Name, k.config.NodeName, err)
		}
	}
	return nil
}
