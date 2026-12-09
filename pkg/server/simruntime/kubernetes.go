package simruntime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

const (
	managedByLabel   = "sim-gui.io/managed-by"
	instanceLabel    = "sim-gui.io/instance"
	claimAnnotation  = "sim-gui.io/claim"
	bundleAnnotation = "sim-gui.io/bundle"
)

// KubernetesConfig describes a single in-cluster installation. DataDir must
// be mounted at the root of ClaimName in the sim-gui Pod.
type KubernetesConfig struct {
	Namespace             string
	ClaimName             string
	DataDir               string
	NodeName              string
	NodeHost              string
	Image                 string
	EditorBasePath        string
	SimulatorDomain       string
	SimulatorEntryPoint   string
	SimulatorIngressClass string
	RouteClient           dynamic.Interface
}

type Kubernetes struct {
	client kubernetes.Interface
	rest   *rest.Config
	config KubernetesConfig
	routes dynamic.Interface
}

func NewKubernetes(client kubernetes.Interface, restConfig *rest.Config, config KubernetesConfig) (*Kubernetes, error) {
	if client == nil {
		return nil, fmt.Errorf("kubernetes client is required")
	}
	if config.Namespace == "" || config.ClaimName == "" || config.NodeName == "" || config.NodeHost == "" || config.Image == "" {
		return nil, fmt.Errorf("namespace, claim, node name, node host and simulator image are required")
	}
	if config.RouteClient == nil || config.SimulatorEntryPoint == "" ||
		len(validation.IsDNS1123Subdomain(config.SimulatorDomain)) != 0 ||
		len(validation.IsDNS1123Subdomain(config.SimulatorIngressClass)) != 0 ||
		len(config.SimulatorDomain) > 189 {
		return nil, fmt.Errorf("a route client, simulator domain, entrypoint and ingress class are required")
	}
	if !filepath.IsAbs(config.DataDir) {
		return nil, fmt.Errorf("data directory must be an absolute path")
	}
	if config.EditorBasePath != "" && config.EditorBasePath != "/editor/" {
		return nil, fmt.Errorf("editor base path must be /editor/ when configured")
	}
	config.DataDir = filepath.Clean(config.DataDir)
	return &Kubernetes{client: client, rest: restConfig, config: config, routes: config.RouteClient}, nil
}

func (k *Kubernetes) objectName(name string) string {
	sum := sha256.Sum256([]byte(k.config.ClaimName + "\x00" + name))
	var slug strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			slug.WriteRune(r)
			lastDash = false
		} else if slug.Len() > 0 && !lastDash {
			slug.WriteByte('-')
			lastDash = true
		}
		if slug.Len() >= 37 {
			break
		}
	}
	safeName := strings.Trim(slug.String(), "-")
	if safeName == "" {
		safeName = "instance"
	}
	return "sim-gui-" + safeName + "-" + hex.EncodeToString(sum[:8])
}

func (k *Kubernetes) labels(name string) map[string]string {
	return map[string]string{managedByLabel: "sim-gui", instanceLabel: k.objectName(name)}
}

func (k *Kubernetes) bundlePaths(bundlePath string) (string, string, error) {
	bundlePath = filepath.Clean(bundlePath)
	rel, err := filepath.Rel(k.config.DataDir, bundlePath)
	if err != nil {
		return "", "", fmt.Errorf("resolve bundle path: %w", err)
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	if len(parts) != 6 || parts[0] != "users" || parts[2] != "workspaces" ||
		parts[1] == "." || parts[1] == ".." || parts[3] == "." || parts[3] == ".." ||
		parts[4] == "." || parts[4] == ".." || parts[5] == "." || parts[5] == ".." {
		return "", "", fmt.Errorf("bundle path %q is not a workspace version bundle", bundlePath)
	}
	extracted := filepath.Join(k.config.DataDir, "users", parts[1], "workspaces", parts[3], parts[4], "extracted")
	realDataDir, err := filepath.EvalSymlinks(k.config.DataDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve data directory: %w", err)
	}
	realExtracted, err := filepath.EvalSymlinks(extracted)
	if err != nil {
		return "", "", fmt.Errorf("resolve extracted bundle: %w", err)
	}
	expectedExtracted := filepath.Join(realDataDir, "users", parts[1], "workspaces", parts[3], parts[4], "extracted")
	if realExtracted != expectedExtracted {
		return "", "", fmt.Errorf("bundle directory contains a symbolic link")
	}
	entries, err := os.ReadDir(extracted)
	if err != nil {
		return "", "", fmt.Errorf("read extracted bundle: %w", err)
	}
	var valid []os.DirEntry
	for _, entry := range entries {
		if entry.Name() != "__MACOSX" && entry.Name() != ".DS_Store" {
			valid = append(valid, entry)
		}
	}
	if len(valid) == 1 && valid[0].IsDir() {
		extracted = filepath.Join(extracted, valid[0].Name())
	}
	extractedRel, err := filepath.Rel(k.config.DataDir, extracted)
	if err != nil {
		return "", "", err
	}
	stateRel := filepath.Join("users", parts[1], "workspaces", parts[3], parts[4], ".sim-runtime")
	statePath := filepath.Join(k.config.DataDir, stateRel)
	if info, err := os.Lstat(statePath); err == nil && !info.IsDir() {
		return "", "", fmt.Errorf("simulator state path is not a directory")
	} else if err != nil && !os.IsNotExist(err) {
		return "", "", fmt.Errorf("inspect simulator state directory: %w", err)
	}
	if err := os.MkdirAll(statePath, 0o700); err != nil {
		return "", "", fmt.Errorf("create simulator state directory: %w", err)
	}
	return filepath.ToSlash(extractedRel), filepath.ToSlash(stateRel), nil
}

func (k *Kubernetes) Start(ctx context.Context, name, bundlePath string) error {
	bundleSubPath, stateSubPath, err := k.bundlePaths(bundlePath)
	if err != nil {
		return err
	}
	objectName := k.objectName(name)
	labels := k.labels(name)
	annotations := map[string]string{claimAnnotation: k.config.ClaimName, bundleAnnotation: bundleSubPath}
	services := k.client.CoreV1().Services(k.config.Namespace)
	existingService, serviceErr := services.Get(ctx, objectName, metav1.GetOptions{})
	if serviceErr != nil && !apierrors.IsNotFound(serviceErr) {
		return fmt.Errorf("get simulator service: %w", serviceErr)
	}
	if serviceErr == nil {
		if err := k.checkOwnership(existingService.Labels, existingService.Annotations, name); err != nil {
			return err
		}
		if existingService.Annotations[bundleAnnotation] != bundleSubPath {
			return fmt.Errorf("simulator service %s belongs to a different bundle", objectName)
		}
		if err := k.validateSimulatorService(existingService, name); err != nil {
			return err
		}
	}
	if err := k.checkSimulatorRoute(ctx, name, bundleSubPath); err != nil {
		return err
	}
	one := int32(1)
	uid, gid := int64(os.Geteuid()), int64(os.Getegid())
	root := int64(0)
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
					InitContainers: []corev1.Container{{
						Name: "prepare-state", Image: k.config.Image,
						Command: []string{"chown", "-R", fmt.Sprintf("%d:%d", uid, gid), "/state"},
						SecurityContext: &corev1.SecurityContext{
							RunAsUser: &root, RunAsGroup: &root,
							AllowPrivilegeEscalation: boolPtr(false),
							ReadOnlyRootFilesystem:   boolPtr(true),
							Capabilities: &corev1.Capabilities{
								Drop: []corev1.Capability{"ALL"},
								Add:  []corev1.Capability{"CHOWN", "DAC_OVERRIDE", "FOWNER"},
							},
						},
						VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/state", SubPath: stateSubPath}},
					}},
					Containers: []corev1.Container{{
						Name: "simulator", Image: k.config.Image,
						Env: []corev1.EnvVar{{Name: "HOME", Value: "/root"}},
						SecurityContext: &corev1.SecurityContext{
							RunAsUser: &uid, RunAsGroup: &gid,
							AllowPrivilegeEscalation: boolPtr(false),
						},
						Command: []string{"/bin/sh", "-c", `mkdir -p /tmp/sim-gui; : > /tmp/sim-gui/simulator.log; tail -n +1 -F /tmp/sim-gui/simulator.log & exec support-bundle-kit simulator reset --bundle-path /bundle >> /tmp/sim-gui/simulator.log 2>&1`},
						Ports:   []corev1.ContainerPort{{Name: "api", ContainerPort: 6443}},
						ReadinessProbe: &corev1.Probe{
							ProbeHandler:  corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"grep", "-Fq", "All resources loaded successfully", "/tmp/sim-gui/simulator.log"}}},
							PeriodSeconds: 2,
						},
						VolumeMounts: []corev1.VolumeMount{
							{Name: "data", MountPath: "/bundle", SubPath: bundleSubPath, ReadOnly: true},
							{Name: "data", MountPath: "/root/.sim", SubPath: stateSubPath},
							{Name: "home", MountPath: "/root"},
						},
					}},
					Volumes: []corev1.Volume{
						{Name: "data", VolumeSource: corev1.VolumeSource{
							PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: k.config.ClaimName},
						}},
						{Name: "home", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
					},
				},
			},
		},
	}
	deployments := k.client.AppsV1().Deployments(k.config.Namespace)
	current, err := deployments.Get(ctx, objectName, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		if _, err := deployments.Create(ctx, desired, metav1.CreateOptions{}); err != nil {
			return fmt.Errorf("create simulator deployment: %w", err)
		}
	case err != nil:
		return fmt.Errorf("get simulator deployment: %w", err)
	default:
		if err := k.checkOwnership(current.Labels, current.Annotations, name); err != nil {
			return err
		}
		if current.Annotations[bundleAnnotation] != bundleSubPath {
			return fmt.Errorf("simulator deployment %s belongs to a different bundle", objectName)
		}
		current.Spec.Replicas = &one
		current.Spec.Template = desired.Spec.Template
		current.Annotations = annotations
		if _, err := deployments.Update(ctx, current, metav1.UpdateOptions{}); err != nil {
			return fmt.Errorf("start simulator deployment: %w", err)
		}
	}
	if apierrors.IsNotFound(serviceErr) {
		_, err = services.Create(ctx, &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: objectName, Namespace: k.config.Namespace, Labels: labels, Annotations: annotations},
			Spec: corev1.ServiceSpec{Type: corev1.ServiceTypeClusterIP, Selector: labels, Ports: []corev1.ServicePort{{
				Name: "api", Port: 6443, TargetPort: intstr.FromInt32(6443), Protocol: corev1.ProtocolTCP,
			}}},
		}, metav1.CreateOptions{})
		if err != nil {
			return fmt.Errorf("create simulator service: %w", err)
		}
	}
	return k.ensureSimulatorRoute(ctx, name, bundleSubPath)
}

func boolPtr(v bool) *bool { return &v }

func (k *Kubernetes) checkOwnership(labels, annotations map[string]string, name string) error {
	if labels[managedByLabel] != "sim-gui" || labels[instanceLabel] != k.objectName(name) || annotations[claimAnnotation] != k.config.ClaimName {
		return fmt.Errorf("kubernetes object %s is not owned by this sim-gui installation", k.objectName(name))
	}
	return nil
}
