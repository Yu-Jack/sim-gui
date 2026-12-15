package overview

import (
	"archive/zip"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunOverview_CriticalClusterAndMarkdown(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "node-1", "labels": {"node-role.kubernetes.io/control-plane": "true"}},
							"spec": {"unschedulable": false},
							"status": {
								"nodeInfo": {"kubeletVersion": "v1.33.5+rke2r1", "osImage": "SLE Micro", "kernelVersion": "6.4.0-150600.23.25-default"},
								"conditions": [{"type": "Ready", "status": "True"}]
							}
						},
						{
							"metadata": {"name": "node-2", "labels": {"node-role.kubernetes.io/worker": "true"}},
							"spec": {"unschedulable": true, "taints": [{"key": "node.kubernetes.io/unschedulable", "effect": "NoSchedule"}]},
							"status": {
								"nodeInfo": {"kubeletVersion": "v1.33.5+rke2r1", "osImage": "SLE Micro"},
								"conditions": [
									{"type": "Ready", "status": "False", "reason": "KubeletNotReady", "message": "PLEG is not healthy"},
									{"type": "DiskPressure", "status": "True"}
								]
							}
						}
					]
				}`,
			},
			"kubectl get pods -A -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "healthy-pod", "namespace": "default"},
							"spec": {"nodeName": "node-1"},
							"status": {"phase": "Running", "containerStatuses": [{"name": "app", "ready": true, "restartCount": 0}]}
						},
						{
							"metadata": {"name": "broken-pod", "namespace": "harvester-system"},
							"spec": {"nodeName": "node-2"},
							"status": {
								"phase": "Running",
								"containerStatuses": [{
									"name": "harvester",
									"ready": false,
									"restartCount": 8,
									"state": {"waiting": {"reason": "CrashLoopBackOff"}}
								}]
							}
						}
					]
				}`,
			},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "pvc-healthy"},
							"spec": {"size": "10737418240"},
							"status": {"state": "attached", "robustness": "healthy", "currentNodeID": "node-1"}
						},
						{
							"metadata": {"name": "pvc-degraded"},
							"spec": {"size": "10737418240"},
							"status": {
								"state": "attached",
								"robustness": "degraded",
								"currentNodeID": "node-1",
								"kubernetesStatus": {"namespace": "default", "pvcName": "vm-disk-0"}
							}
						},
						{
							"metadata": {"name": "pvc-faulted"},
							"spec": {"size": "10737418240"},
							"status": {"state": "detached", "robustness": "faulted", "currentNodeID": "node-2"}
						}
					]
				}`,
			},
			"kubectl get virtualmachines.kubevirt.io -A -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "vm-ok", "namespace": "default"},
							"status": {"printableStatus": "Running", "ready": true}
						},
						{
							"metadata": {"name": "vm-stuck", "namespace": "default"},
							"status": {
								"printableStatus": "Starting",
								"ready": false,
								"conditions": [{"type": "Ready", "status": "False", "reason": "PodNotExists", "message": "VMI does not exist"}]
							}
						}
					]
				}`,
			},
			"kubectl get upgrades.harvesterhci.io -A -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "hvst-upgrade-abc", "namespace": "harvester-system", "labels": {"harvesterhci.io/upgradeState": "Failed"}},
							"spec": {"version": "v1.7.3"},
							"status": {"conditions": [{"type": "Completed", "status": "False", "message": "Pre-draining node-2 timed out"}]}
						}
					]
				}`,
			},
			"kubectl get persistentvolumes -o json": {Stdout: `{"items": []}`},
			"kubectl get events -A --field-selector type=Warning -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"namespace": "harvester-system"},
							"reason": "BackOff",
							"message": "Back-off restarting failed container",
							"count": 12,
							"lastTimestamp": "2026-09-24T11:39:00Z",
							"involvedObject": {"kind": "Pod", "name": "broken-pod"}
						}
					]
				}`,
			},
			"kubectl get settings.harvesterhci.io server-version -o json": {
				Stdout: `{"value": "v1.7.2"}`,
			},
		},
	}

	version := model.Version{
		ID:   "v1",
		Type: model.VersionTypeRuntime,
	}

	report, err := RunOverview(exec, version, "sample-ws")
	if err != nil {
		t.Fatalf("RunOverview returned unexpected error: %v", err)
	}

	if report.Status != common.HealthStatusCritical {
		t.Errorf("expected status %q, got %q", common.HealthStatusCritical, report.Status)
	}
	if report.Counts.Critical != 4 {
		// NotReady node + critical unhealthy pod + faulted volume + failed upgrade
		t.Errorf("expected 4 critical findings, got %d (%+v)", report.Counts.Critical, report.Findings)
	}

	ov, ok := report.Data.(*OverviewData)
	if !ok {
		t.Fatalf("expected *OverviewData, got %T", report.Data)
	}
	if ov.HarvesterVersion != "v1.7.2" {
		t.Errorf("expected harvester version v1.7.2, got %q", ov.HarvesterVersion)
	}
	if ov.Summary.NodesNotReady != 1 || ov.Summary.NodesUnschedulable != 1 {
		t.Errorf("unexpected node summary: %+v", ov.Summary)
	}
	if ov.Summary.PodsUnhealthy != 1 {
		t.Errorf("expected 1 unhealthy pod, got %d", ov.Summary.PodsUnhealthy)
	}
	if ov.Summary.VolumesDegraded != 1 || ov.Summary.VolumesFaulted != 1 {
		t.Errorf("unexpected volume summary: %+v", ov.Summary)
	}
	if ov.Summary.VMsAbnormal != 1 {
		t.Errorf("expected 1 abnormal VM, got %d", ov.Summary.VMsAbnormal)
	}

	md := common.FormatMarkdown(report)
	for _, needle := range []string{"# Harvester Diagnostics: overview", "v1.7.2", "node-2", "broken-pod", "pvc-faulted", "vm-stuck", "hvst-upgrade-abc", "| OS Image | Kernel |", "SLE Micro", "`6.4.0-150600.23.25-default`"} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown output to contain %q", needle)
		}
	}
}

func TestRunOverview_GracefulMissingCRDs(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes -o json": {
				Stdout: `{"items": [{"metadata": {"name": "node-1"}, "status": {"conditions": [{"type": "Ready", "status": "True"}]}}]}`,
			},
			"kubectl get namespaces -o json": {
				Stdout: `{"items": [{"metadata": {"name": "default"}}]}`,
			},
			"kubectl get pods -A -o json": {
				Stdout: `{"items": []}`,
			},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json": {
				Stderr: `error: the server doesn't have a resource type "volumes"`,
				Err:    fmt.Errorf("exit status 1"),
			},
			"kubectl get virtualmachines.kubevirt.io -A -o json": {
				Stderr: `error: the server doesn't have a resource type "virtualmachines"`,
				Err:    fmt.Errorf("exit status 1"),
			},
			"kubectl get upgrades.harvesterhci.io -A -o json": {
				Stderr: `error: the server doesn't have a resource type "upgrades"`,
				Err:    fmt.Errorf("exit status 1"),
			},
			"kubectl get persistentvolumes -o json": {Stdout: `{"items": []}`},
			"kubectl get events -A --field-selector type=Warning -o json": {
				Stdout: `{"items": []}`,
			},
			"kubectl get settings.harvesterhci.io server-version -o json": {
				Stderr: `error: the server doesn't have a resource type "settings"`,
				Err:    fmt.Errorf("exit status 1"),
			},
		},
	}

	report, err := RunOverview(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "plain-k8s")
	if err != nil {
		t.Fatalf("expected graceful handling of missing CRDs, got error: %v", err)
	}
	if report.Status != common.HealthStatusHealthy {
		t.Errorf("expected healthy status, got %q", report.Status)
	}
	if len(report.Warnings) != 0 {
		t.Errorf("expected no warnings for missing optional CRDs, got %v", report.Warnings)
	}
}

func TestRunOverview_NamespaceQueryFailureWarns(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes -o json": {
				Stdout: `{"items": [{"metadata": {"name": "node-1"}, "status": {"conditions": [{"type": "Ready", "status": "True"}]}}]}`,
			},
			"kubectl get namespaces -o json": {
				Stderr: "connection timed out",
				Err:    fmt.Errorf("exit status 1"),
			},
		},
	}

	report, err := RunOverview(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "example")
	if err != nil {
		t.Fatalf("expected partial overview despite namespace query failure, got error: %v", err)
	}
	found := false
	for _, warning := range report.Warnings {
		found = found || strings.HasPrefix(warning, "namespaces:")
	}
	if !found {
		t.Fatalf("expected namespace query warning, got %v", report.Warnings)
	}
}

func TestRunOverview_InvalidNamespaceInventoryWarns(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes -o json": {
				Stdout: `{"items": [{"metadata": {"name": "node-1"}, "status": {"conditions": [{"type": "Ready", "status": "True"}]}}]}`,
			},
			"kubectl get namespaces -o json": {Stdout: "not json"},
		},
	}

	report, err := RunOverview(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "example")
	if err != nil {
		t.Fatalf("expected partial overview despite invalid namespace inventory, got error: %v", err)
	}
	for _, warning := range report.Warnings {
		if strings.Contains(warning, "incomplete namespace inventory") {
			return
		}
	}
	t.Fatalf("expected incomplete namespace inventory warning, got %v", report.Warnings)
}

func TestAnalyzeUpgrades_SortedByTargetVersionDesc(t *testing.T) {
	raw := `{"items": [
		{"metadata": {"namespace": "harvester-system", "name": "hvst-upgrade-1"}, "spec": {"version": "v1.6.1"}, "status": {"conditions": [{"type": "Completed", "status": "True"}]}},
		{"metadata": {"namespace": "harvester-system", "name": "hvst-upgrade-2"}, "spec": {"version": "v1.10.0"}, "status": {"conditions": [{"type": "Completed", "status": "True"}]}},
		{"metadata": {"namespace": "harvester-system", "name": "hvst-upgrade-3"}, "spec": {"version": "v1.7.3-rc1"}, "status": {"conditions": [{"type": "Completed", "status": "True"}]}},
		{"metadata": {"namespace": "harvester-system", "name": "hvst-upgrade-4"}, "spec": {"version": "v1.7.3"}, "status": {"conditions": [{"type": "Completed", "status": "True"}]}}
	]}`
	data := &OverviewData{}
	report := &common.DiagnosticReport{}
	if err := analyzeUpgrades(raw, data, report); err != nil {
		t.Fatalf("analyzeUpgrades failed: %v", err)
	}
	got := make([]string, len(data.Upgrades))
	for i, u := range data.Upgrades {
		got[i] = u.Version
	}
	want := []string{"v1.10.0", "v1.7.3", "v1.7.3-rc1", "v1.6.1"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected upgrade order: got=%v want=%v", got, want)
		}
	}
}

func TestInspectBundleContext_ExtractedAndZipFallback(t *testing.T) {
	tmpDir := t.TempDir()
	bundleDir := filepath.Join(tmpDir, "supportbundle_test")
	if err := os.MkdirAll(filepath.Join(bundleDir, "nodes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(bundleDir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}

	metaYAML := "bundlename: bundle-1\nkubernetesversion: v1.33.5+rke2r1\nissuedescription: test issue\n"
	if err := os.WriteFile(filepath.Join(bundleDir, "metadata.yaml"), []byte(metaYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	errLog := strings.Join([]string{
		"Failed to get /api/v1/namespaces/default/bindings: the server does not allow this method on the requested resource",
		"Failed to collect node logs from node-2: connection timeout",
	}, "\n")
	if err := os.WriteFile(filepath.Join(bundleDir, "bundleGenerationError.log"), []byte(errLog), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx := common.InspectBundleContext(model.Version{
		ID:   "v1",
		Type: model.VersionTypeSupportBundle,
		Path: tmpDir,
	})
	if !ctx.HasExtractedFiles || !ctx.HasNodeLogs || !ctx.HasPodLogs {
		t.Fatalf("expected extracted dir with nodes and logs, got %+v", ctx)
	}
	if ctx.Metadata == nil || ctx.Metadata.KubernetesVersion != "v1.33.5+rke2r1" {
		t.Fatalf("unexpected metadata: %+v", ctx.Metadata)
	}
	if ctx.BundleErrorCount != 2 || len(ctx.ActionableErrorLogs) != 1 {
		t.Fatalf("expected 2 total errors and 1 actionable error, got total=%d actionable=%v", ctx.BundleErrorCount, ctx.ActionableErrorLogs)
	}

	// Test zip fallback when not extracted
	zipPath := filepath.Join(tmpDir, "bundle.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, err := zw.Create("supportbundle_zip/metadata.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("bundlename: zip-bundle\nkubernetesversion: v1.32.1+rke2r1\n"))
	w2, err := zw.Create("supportbundle_zip/yamls/namespaced/default/pods.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w2.Write([]byte("items: []\n"))
	w3, err := zw.Create("supportbundle_zip/yamls/namespaced/harvester-system/pods.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w3.Write([]byte("items: []\n"))
	zw.Close()
	zf.Close()

	zipCtx := common.InspectBundleContext(model.Version{
		ID:         "v2",
		Type:       model.VersionTypeSupportBundle,
		Path:       filepath.Join(tmpDir, "not-extracted"),
		BundlePath: zipPath,
	})
	if zipCtx.HasExtractedFiles {
		t.Errorf("expected HasExtractedFiles=false")
	}
	if zipCtx.Metadata == nil || zipCtx.Metadata.BundleName != "zip-bundle" {
		t.Fatalf("expected metadata from zip fallback, got %+v", zipCtx.Metadata)
	}
	if len(zipCtx.CollectedNamespaces) != 2 || !zipCtx.IsNamespaceCollected("default") || zipCtx.IsNamespaceCollected("infrastructure") {
		t.Fatalf("unexpected collected namespaces from zip: %v", zipCtx.CollectedNamespaces)
	}
	zipCtx.PopulateUncollectedNamespaces([]string{"default", "harvester-system", "infrastructure", "kube-public"})
	if len(zipCtx.UncollectedNamespaces) != 2 || zipCtx.UncollectedNamespaces[0] != "infrastructure" || zipCtx.UncollectedNamespaces[1] != "kube-public" {
		t.Fatalf("unexpected uncollected namespaces: %v", zipCtx.UncollectedNamespaces)
	}
}

func TestAnalyzeWarningEvents_ExcludesSimulatorArtifacts(t *testing.T) {
	raw := `{"items": [
		{"metadata": {"namespace": "default"}, "reason": "ClusterIPNotAllocated", "message": "sim startup", "lastTimestamp": "2026-10-05T09:00:00Z", "involvedObject": {"kind": "Service", "name": "kubernetes"}},
		{"metadata": {"namespace": "default"}, "reason": "DuringCollection", "message": "within grace", "lastTimestamp": "2026-10-01T10:10:00Z", "involvedObject": {"kind": "Pod", "name": "b"}},
		{"metadata": {"namespace": "default"}, "reason": "FailedScheduling", "message": "real", "lastTimestamp": "2026-10-01T09:00:00Z", "involvedObject": {"kind": "Pod", "name": "a"}}
	]}`
	created := (&common.BundleMetadata{BundleCreatedAt: "2026-10-01T10:00:00Z"}).CreatedAt()

	data := &OverviewData{}
	report := &common.DiagnosticReport{}
	if err := analyzeWarningEvents(raw, created, data, report); err != nil {
		t.Fatalf("analyzeWarningEvents failed: %v", err)
	}
	if data.Summary.WarningEventsTotal != 2 || data.Summary.SimArtifactEvents != 1 {
		t.Fatalf("unexpected counts: total=%d sim=%d", data.Summary.WarningEventsTotal, data.Summary.SimArtifactEvents)
	}
	for _, e := range data.RecentWarningEvents {
		if e.Reason == "ClusterIPNotAllocated" {
			t.Fatalf("simulator event should be excluded: %+v", e)
		}
	}
	if len(report.Findings) != 1 || !strings.Contains(report.Findings[0].Message, "DuringCollection") {
		t.Fatalf("finding should reference the newest real event: %+v", report.Findings)
	}

	// Zero bundle time (runtime clusters) keeps every event.
	data = &OverviewData{}
	if err := analyzeWarningEvents(raw, time.Time{}, data, &common.DiagnosticReport{}); err != nil {
		t.Fatalf("analyzeWarningEvents failed: %v", err)
	}
	if data.Summary.WarningEventsTotal != 3 || data.Summary.SimArtifactEvents != 0 {
		t.Fatalf("runtime should not filter: total=%d sim=%d", data.Summary.WarningEventsTotal, data.Summary.SimArtifactEvents)
	}
}

func TestAnalyzeVMs_StoppedButShouldBeRunning(t *testing.T) {
	raw := `{"items": [
		{"metadata": {"namespace": "default", "name": "rerun"}, "spec": {"runStrategy": "RerunOnFailure"}, "status": {"printableStatus": "Stopped", "conditions": [{"type": "Ready", "status": "False", "reason": "VMINotExists", "lastTransitionTime": "2026-09-15T14:37:22Z"}]}},
		{"metadata": {"namespace": "default", "name": "legacy-running"}, "spec": {"running": true}, "status": {"printableStatus": "Stopped"}},
		{"metadata": {"namespace": "default", "name": "halted"}, "spec": {"runStrategy": "Halted"}, "status": {"printableStatus": "Stopped"}},
		{"metadata": {"namespace": "default", "name": "manual"}, "spec": {"runStrategy": "Manual"}, "status": {"printableStatus": "Stopped"}},
		{"metadata": {"namespace": "default", "name": "pending"}, "spec": {"runStrategy": "RerunOnFailure"}, "status": {"printableStatus": "ErrorUnschedulable"}}
	]}`
	data := &OverviewData{}
	report := &common.DiagnosticReport{}
	if err := analyzeVMs(raw, data, report); err != nil {
		t.Fatalf("analyzeVMs failed: %v", err)
	}
	s := data.Summary
	if s.VMsStopped != 2 || s.VMsShouldBeRunning != 2 || s.VMsAbnormal != 3 {
		t.Fatalf("unexpected summary: %+v", s)
	}
	strategies := map[string]string{}
	for _, vm := range data.AbnormalVMs {
		strategies[vm.Name] = vm.RunStrategy
		if (vm.Name == "rerun" || vm.Name == "legacy-running") != vm.ShouldBeRunning {
			t.Fatalf("unexpected shouldBeRunning for %s: %+v", vm.Name, vm)
		}
	}
	if !strings.Contains(report.Findings[0].Message, "rerun (not ready since 2026-09-15T14:37:22Z)") {
		t.Fatalf("finding should include the not-ready-since time: %s", report.Findings[0].Message)
	}
	if strategies["legacy-running"] != "Always" || strategies["pending"] != "RerunOnFailure" {
		t.Fatalf("unexpected run strategies: %v", strategies)
	}
	if len(report.Findings) != 2 {
		t.Fatalf("expected should-be-running and abnormal findings, got %+v", report.Findings)
	}
	if !strings.Contains(report.Findings[0].Title, "2 VirtualMachines are Stopped although") ||
		!strings.Contains(report.Findings[1].Title, "1 VirtualMachines are not in Running/Stopped") {
		t.Fatalf("unexpected findings: %+v", report.Findings)
	}
}

func TestOverviewMarkdown_TrimsRoutineNoise(t *testing.T) {
	report := &common.DiagnosticReport{
		Module: "overview",
		BundleContext: &common.BundleContext{
			VersionType:           "support-bundle",
			CollectedNamespaces:   []string{"default", "harvester-system", "longhorn-system"},
			UncollectedNamespaces: []string{"team-a"},
		},
		Data: &OverviewData{Upgrades: []UpgradeOverview{
			{Name: "hvst-upgrade-4", Version: "v1.8.0", State: "Succeeded", Completed: true},
			{Name: "hvst-upgrade-3", Version: "v1.7.1", State: "Succeeded", Completed: true},
			{Name: "hvst-upgrade-2", Version: "v1.7.0", State: "Failed", Failed: true, Message: "node drain timed out"},
			{Name: "hvst-upgrade-1", Version: "v1.6.0", State: "Succeeded", Completed: true},
		}},
	}
	md := common.FormatMarkdown(report)

	for _, want := range []string{"hvst-upgrade-4", "hvst-upgrade-2", "2 older succeeded upgrades hidden", "**Collected Namespaces**: 3", "`team-a`"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown should contain %q:\n%s", want, md)
		}
	}
	for _, unwanted := range []string{"hvst-upgrade-3", "hvst-upgrade-1", "`harvester-system`"} {
		if strings.Contains(md, unwanted) {
			t.Errorf("markdown should not contain %q:\n%s", unwanted, md)
		}
	}
}

func TestAnalyzePods_HighRestartsIncludeLastRestartTime(t *testing.T) {
	raw := `{"items": [
		{"metadata": {"namespace": "kube-system", "name": "app-a"}, "spec": {"nodeName": "node-1"},
		 "status": {"phase": "Running", "containerStatuses": [
			{"name": "main", "ready": true, "restartCount": 10,
			 "state": {"running": {"startedAt": "2026-01-05T08:00:30Z"}},
			 "lastState": {"terminated": {"reason": "Error", "exitCode": 1, "finishedAt": "2026-01-05T08:00:00Z"}}},
			{"name": "sidecar", "ready": true, "restartCount": 2,
			 "state": {"running": {"startedAt": "2026-01-07T10:00:00Z"}}}
		 ]}},
		{"metadata": {"namespace": "kube-system", "name": "app-b"}, "spec": {"nodeName": "node-1"},
		 "status": {"phase": "Running", "containerStatuses": [
			{"name": "main", "ready": true, "restartCount": 6,
			 "state": {"running": {"startedAt": "2026-01-01T00:00:00Z"}},
			 "lastState": {"terminated": {"reason": "OOMKilled", "exitCode": 137, "finishedAt": "2026-01-01T00:00:00Z"}}}
		 ]}}
	]}`
	bundle, _ := time.Parse(time.RFC3339, "2026-01-10T12:00:00Z")

	data := &OverviewData{}
	report := &common.DiagnosticReport{}
	if err := analyzePods(raw, bundle, data, report); err != nil {
		t.Fatalf("analyzePods failed: %v", err)
	}
	pods := map[string]UnhealthyPod{}
	for _, p := range data.UnhealthyPods {
		pods[p.Name] = p
	}

	// The sidecar restarted later (startedAt fallback) than main's lastState.
	a := pods["app-a"]
	if a.Reason != "HighRestarts" || a.LastRestartAt != "2026-01-07T10:00:00Z" || a.LastRestartAge != "3d2h before bundle" || a.LastRestartReason != "" {
		t.Fatalf("unexpected app-a restart info: %+v", a)
	}
	b := pods["app-b"]
	if b.LastRestartAt != "2026-01-01T00:00:00Z" || b.LastRestartReason != "main: OOMKilled" || b.LastRestartAge != "9d12h before bundle" {
		t.Fatalf("unexpected app-b restart info: %+v", b)
	}
	if len(report.Findings) != 1 || !strings.Contains(report.Findings[0].Message, "last restart 2026-01-07T10:00:00Z / 3d2h before bundle") {
		t.Fatalf("finding should date the restarts: %+v", report.Findings)
	}

	// Runtime clusters have no bundle time: keep the timestamp, skip the age.
	data = &OverviewData{}
	if err := analyzePods(raw, time.Time{}, data, &common.DiagnosticReport{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range data.UnhealthyPods {
		if p.LastRestartAt == "" || p.LastRestartAge != "" {
			t.Fatalf("unexpected runtime restart info: %+v", p)
		}
	}
}
