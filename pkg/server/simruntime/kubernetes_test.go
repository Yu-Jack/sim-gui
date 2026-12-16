package simruntime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

func testKubernetes(t *testing.T) (*Kubernetes, *fake.Clientset, string) {
	t.Helper()
	dataDir := t.TempDir()
	bundlePath := filepath.Join(dataDir, "users", "local", "workspaces", "example", "v1", "bundle.zip")
	if err := os.MkdirAll(filepath.Join(filepath.Dir(bundlePath), "extracted", "bundle"), 0o755); err != nil {
		t.Fatal(err)
	}
	client := fake.NewSimpleClientset()
	rt, err := NewKubernetes(client, nil, KubernetesConfig{
		Namespace: "default", ClaimName: "example-data", DataDir: dataDir,
		NodeName: "node-1", Image: "example/simulator:v1", EditorBasePath: "/editor/", EditorOAuthEnabled: true,
		SimulatorDomain: "example.com", SimulatorEntryPoint: "websecure", SimulatorIngressClass: "traefik",
		RouteClient: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()),
	})
	if err != nil {
		t.Fatal(err)
	}
	return rt, client, bundlePath
}

func TestKubernetesObjectNamesAreReadableAndDistinct(t *testing.T) {
	rt, _, _ := testKubernetes(t)
	first := rt.objectName("Example_One-v1")
	second := rt.objectName("example.one-v1")
	if !strings.HasPrefix(first, "sim-gui-example-one-v1-") || first == second {
		t.Fatalf("unexpected object names: %q, %q", first, second)
	}
	longName := rt.objectName(strings.Repeat("a", 100))
	if len(longName) > 63 || len(validation.IsDNS1123Label(longName)) != 0 {
		t.Fatalf("invalid Kubernetes name %q", longName)
	}
}

func TestKubernetesSimulatorLifecycle(t *testing.T) {
	ctx := context.Background()
	rt, client, bundlePath := testKubernetes(t)
	if err := rt.Start(ctx, "example-v1", bundlePath); err != nil {
		t.Fatal(err)
	}
	if active, err := rt.Active(ctx, "example-v1"); err != nil || !active {
		t.Fatalf("deployment should be active while waiting for a pod: active=%v err=%v", active, err)
	}
	if running, err := rt.Running(ctx, "example-v1"); err != nil || running {
		t.Fatalf("simulator should not be running before a pod starts: running=%v err=%v", running, err)
	}
	name := rt.objectName("example-v1")
	deployment, err := client.AppsV1().Deployments("default").Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	podSpec := deployment.Spec.Template.Spec
	if podSpec.NodeName != "node-1" || podSpec.Volumes[0].PersistentVolumeClaim.ClaimName != "example-data" {
		t.Fatalf("unexpected pod placement or volume: %+v", podSpec)
	}
	mounts := podSpec.Containers[0].VolumeMounts
	if mounts[0].MountPath != "/bundle" || mounts[0].SubPath != "users/local/workspaces/example/v1/extracted/bundle" || !mounts[0].ReadOnly ||
		mounts[1].MountPath != "/root/.sim" || mounts[1].SubPath != "users/local/workspaces/example/v1/.sim-runtime" ||
		mounts[2].Name != "home" || mounts[2].MountPath != "/root" {
		t.Fatalf("unexpected mounts: %+v", mounts)
	}
	container := podSpec.Containers[0]
	if container.SecurityContext == nil || *container.SecurityContext.RunAsUser != int64(os.Geteuid()) ||
		*container.SecurityContext.RunAsGroup != int64(os.Getegid()) ||
		len(container.Env) != 1 || container.Env[0].Name != "HOME" || container.Env[0].Value != "/root" {
		t.Fatalf("simulator does not use server identity and accessible home: %+v", container)
	}
	svc, err := client.CoreV1().Services("default").Get(ctx, name, metav1.GetOptions{})
	if err != nil || svc.Spec.Type != corev1.ServiceTypeClusterIP {
		t.Fatalf("ClusterIP service missing: service=%+v err=%v", svc, err)
	}
	route, err := rt.routes.Resource(simulatorRouteResource).Namespace("default").Get(ctx, name, metav1.GetOptions{})
	if err != nil || route.GetAnnotations()["kubernetes.io/ingress.class"] != "traefik" {
		t.Fatalf("route missing ingress class: route=%v err=%v", route, err)
	}
	host, port, err := rt.Endpoint(ctx, "example-v1")
	if err != nil || host != name+".example.com" || port != "443" {
		t.Fatalf("unexpected endpoint %s:%s: %v", host, port, err)
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "example-pod", Labels: rt.labels("example-v1")},
		Status: corev1.PodStatus{
			ContainerStatuses: []corev1.ContainerStatus{{Name: "simulator", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}},
			Conditions:        []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}},
		},
	}
	if _, err := client.CoreV1().Pods("default").Create(ctx, pod, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if running, err := rt.Running(ctx, "example-v1"); err != nil || !running {
		t.Fatalf("running=%v err=%v", running, err)
	}
	if err := rt.WaitReady(ctx, "example-v1"); err != nil {
		t.Fatal(err)
	}
	pod.Status.Conditions[0].Status = corev1.ConditionFalse
	if _, err := client.CoreV1().Pods("default").Update(ctx, pod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if ready, err := rt.Ready(ctx, "example-v1"); err != nil || ready {
		t.Fatalf("recreated or restarting pod reported ready: ready=%v err=%v", ready, err)
	}
	readiness, err := rt.Readiness(ctx, []string{"example-v1"})
	if err != nil || readiness["example-v1"] {
		t.Fatalf("batch readiness retained stale state: %v, %v", readiness, err)
	}
	if err := rt.Stop(ctx, "example-v1"); err != nil {
		t.Fatal(err)
	}
	if active, err := rt.Active(ctx, "example-v1"); err != nil || active {
		t.Fatalf("stopped deployment must be inactive: active=%v err=%v", active, err)
	}
	if _, err := rt.routes.Resource(simulatorRouteResource).Namespace("default").Get(ctx, name, metav1.GetOptions{}); err != nil {
		t.Fatalf("stop removed route: %v", err)
	}
	if running, err := rt.Running(ctx, "example-v1"); err != nil || running {
		t.Fatalf("stopped running=%v err=%v", running, err)
	}
	if err := client.CoreV1().Pods("default").Delete(ctx, pod.Name, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, "example-v1", bundlePath); err != nil {
		t.Fatal(err)
	}
	if _, port, err := rt.Endpoint(ctx, "example-v1"); err != nil || port != "443" {
		t.Fatalf("endpoint changed after restart: port=%s err=%v", port, err)
	}
	if err := rt.Clean(ctx, "example-v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.routes.Resource(simulatorRouteResource).Namespace("default").Get(ctx, name, metav1.GetOptions{}); err == nil {
		t.Fatal("clean left route")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(bundlePath), "extracted", "bundle")); err != nil {
		t.Fatalf("clean removed bundle: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(bundlePath), ".sim-runtime")); !os.IsNotExist(err) {
		t.Fatalf("clean left simulator state: %v", err)
	}
}

func TestValidateDataMount(t *testing.T) {
	pod := &corev1.Pod{Spec: corev1.PodSpec{
		Volumes: []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "example-data"},
		}}},
		Containers: []corev1.Container{{Name: "sim-gui", VolumeMounts: []corev1.VolumeMount{{
			Name: "data", MountPath: "/data",
		}}}},
	}}
	if err := validateDataMount(pod, "sim-gui", "example-data", "/data"); err != nil {
		t.Fatal(err)
	}
	pod.Spec.Containers[0].VolumeMounts[0].SubPath = "nested"
	if err := validateDataMount(pod, "sim-gui", "example-data", "/data"); err == nil {
		t.Fatal("expected subPath mount to be rejected")
	}
	pod.Spec.Containers[0].VolumeMounts[0].SubPath = ""
	if err := validateDataMount(pod, "other", "example-data", "/data"); err == nil {
		t.Fatal("expected another container's mount to be rejected")
	}
}

func TestDataVolumeNode(t *testing.T) {
	tests := []struct {
		name    string
		modes   []corev1.PersistentVolumeAccessMode
		want    string
		wantErr bool
	}{
		{name: "RWO", modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}, want: "node-1"},
		{name: "RWX", modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}},
		{name: "RWX preferred", modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce, corev1.ReadWriteMany}},
		{name: "read only", modes: []corev1.PersistentVolumeAccessMode{corev1.ReadOnlyMany}, wantErr: true},
		{name: "single pod", modes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOncePod}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dataVolumeNode(tt.modes, "node-1")
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("dataVolumeNode() = %q, %v; want %q, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestRWXDeploymentPlacement(t *testing.T) {
	ctx := context.Background()
	rt, client, bundlePath := testKubernetes(t)
	rt.config.NodeName = ""
	var err error
	rt, err = NewKubernetes(client, nil, rt.config)
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, "example-v1", bundlePath); err != nil {
		t.Fatal(err)
	}
	name := rt.objectName("example-v1")
	deployment, err := client.AppsV1().Deployments("default").Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if deployment.Spec.Template.Spec.NodeName != "" || rt.codeServerDeployment().Spec.Template.Spec.NodeName != "" {
		t.Fatal("RWX simulator and editor must be scheduled without a node pin")
	}

	deployment.Spec.Template.Spec.NodeName = "node-1"
	if _, err := client.AppsV1().Deployments("default").Update(ctx, deployment, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := rt.ReconcileNodePlacement(ctx); err != nil {
		t.Fatal(err)
	}
	deployment, err = client.AppsV1().Deployments("default").Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if deployment.Spec.Template.Spec.NodeName != "" {
		t.Fatalf("RWX reconciliation retained node pin %q", deployment.Spec.Template.Spec.NodeName)
	}

	rt.config.NodeName = "node-2"
	if err := rt.ReconcileNodePlacement(ctx); err != nil {
		t.Fatal(err)
	}
	deployment, err = client.AppsV1().Deployments("default").Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if deployment.Spec.Template.Spec.NodeName != "node-2" {
		t.Fatalf("RWO reconciliation did not pin deployment: %q", deployment.Spec.Template.Spec.NodeName)
	}
}

func TestKubernetesCleanRetriesAfterDeploymentDeletion(t *testing.T) {
	ctx := context.Background()
	rt, client, bundlePath := testKubernetes(t)
	if err := rt.Start(ctx, "example-v1", bundlePath); err != nil {
		t.Fatal(err)
	}
	if err := client.AppsV1().Deployments("default").Delete(ctx, rt.objectName("example-v1"), metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Clean(ctx, "example-v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(bundlePath), ".sim-runtime")); !os.IsNotExist(err) {
		t.Fatalf("clean retry did not remove simulator state: %v", err)
	}
}

func TestKubernetesStartRejectsUnownedObjects(t *testing.T) {
	ctx := context.Background()
	rt, client, bundlePath := testKubernetes(t)
	if _, err := client.CoreV1().Services("default").Create(ctx, &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: rt.objectName("example-v1")},
	}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, "example-v1", bundlePath); err == nil {
		t.Fatal("expected ownership error")
	}
	if _, err := client.AppsV1().Deployments("default").Get(ctx, rt.objectName("example-v1"), metav1.GetOptions{}); err == nil {
		t.Fatal("created deployment despite unowned service")
	}
}

func TestKubernetesRouteFailureCanBeRetried(t *testing.T) {
	ctx := context.Background()
	rt, _, bundlePath := testKubernetes(t)
	routes := rt.routes.(*dynamicfake.FakeDynamicClient)
	failed := false
	routes.PrependReactor("create", "ingressroutetcps", func(ktesting.Action) (bool, runtime.Object, error) {
		if !failed {
			failed = true
			return true, nil, errors.New("route creation failed")
		}
		return false, nil, nil
	})
	if err := rt.Start(ctx, "example-v1", bundlePath); err == nil {
		t.Fatal("expected route creation failure")
	}
	if err := rt.Start(ctx, "example-v1", bundlePath); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if err := rt.Start(ctx, "example-v1", bundlePath); err != nil {
		t.Fatalf("repeated start failed: %v", err)
	}
}

func TestKubernetesRejectsUnownedRoute(t *testing.T) {
	ctx := context.Background()
	rt, client, bundlePath := testKubernetes(t)
	route := rt.simulatorRoute("example-v1", "other")
	route.SetLabels(nil)
	if _, err := rt.routes.Resource(simulatorRouteResource).Namespace("default").Create(ctx, route, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, "example-v1", bundlePath); err == nil {
		t.Fatal("expected unowned route error")
	}
	if _, err := client.AppsV1().Deployments("default").Get(ctx, rt.objectName("example-v1"), metav1.GetOptions{}); err == nil {
		t.Fatal("created deployment despite unowned route")
	}
	if err := rt.Clean(ctx, "example-v1"); err == nil {
		t.Fatal("expected clean to reject unowned route")
	}
}

func TestKubernetesInstancesRemainIndependent(t *testing.T) {
	ctx := context.Background()
	rt, client, firstPath := testKubernetes(t)
	secondPath := filepath.Join(rt.config.DataDir, "users", "local", "workspaces", "example", "v2", "bundle.zip")
	if err := os.MkdirAll(filepath.Join(filepath.Dir(secondPath), "extracted", "bundle"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, "example-v1", firstPath); err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx, "example-v2", secondPath); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(ctx, "example-v1"); err != nil {
		t.Fatal(err)
	}
	second, err := client.AppsV1().Deployments("default").Get(ctx, rt.objectName("example-v2"), metav1.GetOptions{})
	if err != nil || second.Spec.Replicas == nil || *second.Spec.Replicas != 1 {
		t.Fatalf("second simulator affected by first stop: deployment=%v err=%v", second, err)
	}
	if err := rt.Clean(ctx, "example-v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CoreV1().Services("default").Get(ctx, rt.objectName("example-v2"), metav1.GetOptions{}); err != nil {
		t.Fatalf("second simulator service affected by first clean: %v", err)
	}
}

func TestKubernetesEndpointRejectsChangedService(t *testing.T) {
	ctx := context.Background()
	rt, client, bundlePath := testKubernetes(t)
	if err := rt.Start(ctx, "example-v1", bundlePath); err != nil {
		t.Fatal(err)
	}
	svc, err := client.CoreV1().Services("default").Get(ctx, rt.objectName("example-v1"), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	svc.Spec.Selector[instanceLabel] = "other"
	if _, err := client.CoreV1().Services("default").Update(ctx, svc, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := rt.Endpoint(ctx, "example-v1"); err == nil {
		t.Fatal("expected invalid service selector error")
	}
}

func TestKubernetesCodeServerRequiresOAuthIngress(t *testing.T) {
	rt, client, _ := testKubernetes(t)
	rt.config.EditorOAuthEnabled = false
	if _, err := rt.StartCodeServer(context.Background()); err == nil || !strings.Contains(err.Error(), "OAuth") {
		t.Fatalf("editor without OAuth must be rejected: %v", err)
	}
	if _, err := NewKubernetes(rt.client, nil, rt.config); err == nil || !strings.Contains(err.Error(), "OAuth") {
		t.Fatalf("editor configuration without OAuth must be rejected: %v", err)
	}
	rt.config.EditorOAuthEnabled = true
	rt.config.EditorBasePath = ""
	if _, err := rt.StartCodeServer(context.Background()); err == nil || !strings.Contains(err.Error(), "Ingress") {
		t.Fatalf("editor without Ingress must be rejected: %v", err)
	}
	if len(client.Actions()) != 0 {
		t.Fatalf("disabled editor must not create Kubernetes resources: %v", client.Actions())
	}
	config := rt.config
	config.EditorBasePath = "//example.com/"
	if _, err := NewKubernetes(rt.client, nil, config); err == nil {
		t.Fatal("expected invalid editor base path to be rejected")
	}
}

func TestKubernetesCodeServerDeploymentUsesOAuthInsteadOfPassword(t *testing.T) {
	rt, _, _ := testKubernetes(t)
	container := rt.codeServerDeployment().Spec.Template.Spec.Containers[0]
	if len(container.Args) < 2 || container.Args[0] != "--auth" || container.Args[1] != "none" {
		t.Fatalf("editor must use OAuth at the ingress instead of a password: %v", container.Args)
	}
	for _, env := range container.Env {
		if env.Name == "PASSWORD" || env.Name == "HASHED_PASSWORD" {
			t.Fatalf("editor must not require a password: %+v", env)
		}
	}
	if len(container.VolumeMounts) != 1 || container.VolumeMounts[0].MountPath != "/home/coder/project" ||
		container.VolumeMounts[0].SubPath != "code-server-project" {
		t.Fatalf("shared editor project mount changed: %+v", container.VolumeMounts)
	}
}

func TestKubernetesCodeServerCreatesPrivateServiceWithoutSecret(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root to set the editor volume ownership")
	}
	rt, client, _ := testKubernetes(t)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := rt.StartCodeServer(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected readiness timeout after creating resources, got %v", err)
	}
	service, err := client.CoreV1().Services("default").Get(context.Background(), rt.objectName(editorInstance), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if service.Spec.Type != corev1.ServiceTypeClusterIP {
		t.Fatalf("editor service must be ClusterIP: %s", service.Spec.Type)
	}
	deployment, err := client.AppsV1().Deployments("default").Get(context.Background(), rt.objectName(editorInstance), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	args := deployment.Spec.Template.Spec.Containers[0].Args
	if len(args) < 2 || args[0] != "--auth" || args[1] != "none" {
		t.Fatalf("unexpected editor authentication: %v", args)
	}
	for _, action := range client.Actions() {
		if action.GetResource().Resource == "secrets" {
			t.Fatalf("editor must not access a password Secret: %v", action)
		}
	}
}

func TestKubernetesStatusReportsAPIFailure(t *testing.T) {
	rt, client, _ := testKubernetes(t)
	client.PrependReactor("get", "deployments", func(ktesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("API unavailable")
	})
	if _, err := rt.Running(context.Background(), "example-v1"); err == nil {
		t.Fatal("expected API error")
	}
}

func TestKubernetesRejectsBundleOutsideWorkspace(t *testing.T) {
	rt, _, _ := testKubernetes(t)
	if err := rt.Start(context.Background(), "example-v1", filepath.Join(rt.config.DataDir, "other.zip")); err == nil {
		t.Fatal("expected invalid bundle path error")
	}
}

func TestKubernetesParsePodMetrics(t *testing.T) {
	rt, _, _ := testKubernetes(t)
	raw := []byte(`{"items":[
	  {"metadata":{"labels":{"sim-gui.io/instance":"` + rt.objectName("example-v1") + `"}},"containers":[{"name":"simulator","usage":{"cpu":"250m","memory":"512Mi"}}]},
	  {"metadata":{"labels":{"sim-gui.io/instance":"` + rt.objectName("other") + `"}},"containers":[{"name":"simulator","usage":{"cpu":"1","memory":"1Gi"}}]}]}`)
	usage, err := rt.parsePodMetrics(raw, []string{"example-v1", "missing"})
	if err != nil || len(usage) != 1 || usage["example-v1"].CPUMillicores != 250 || usage["example-v1"].MemoryBytes != 512<<20 {
		t.Fatalf("unexpected usage: %+v, %v", usage, err)
	}
	if _, err := rt.parsePodMetrics([]byte("not json"), nil); err == nil {
		t.Fatal("expected parse error")
	}
}
