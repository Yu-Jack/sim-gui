package upgrade

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunUpgradeDiagnostics_InProgressAndFailedJob(t *testing.T) {
	tmpDir := t.TempDir()
	logDir := filepath.Join(tmpDir, "supportbundle_u", "logs", "harvester-system")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logDir, "hvst-upgrade-123-apply-manifests.log"), []byte("log"), 0o644); err != nil {
		t.Fatal(err)
	}

	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get upgrades.harvesterhci.io -A -o json": {
				Stdout: `{
					"items": [{
						"metadata": {
							"name": "hvst-upgrade-123",
							"namespace": "harvester-system",
							"creationTimestamp": "2026-09-24T11:00:00Z",
							"labels": {"harvesterhci.io/upgradeState": "UpgradingNodes"}
						},
						"spec": {"version": "v1.7.3"},
						"status": {
							"previousVersion": "v1.7.2",
							"conditions": [
								{"type": "NodesPrepared", "status": "True"},
								{"type": "NodesUpgraded", "status": "False", "message": "node-2 pre-draining blocked"}
							],
							"nodeStatuses": {
								"node-1": {"state": "Succeeded"},
								"node-2": {"state": "Pre-draining", "message": "waiting for VM evacuation"}
							}
						}
					}]
				}`,
			},
			"kubectl get plans.upgrade.cattle.io -n cattle-system -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "hvst-upgrade-123-upgrade"},
						"spec": {"version": "v1.7.3"},
						"status": {"latestHash": "abc123", "applying": ["node-2"]}
					}]
				}`,
			},
			"kubectl get jobs -n cattle-system -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "apply-hvst-upgrade-123-on-node-2"},
						"status": {"active": 0, "succeeded": 0, "failed": 2}
					}]
				}`,
			},
			"kubectl get jobs -n harvester-system -o json": {
				Stdout: `{"items": []}`,
			},
			"kubectl get managedcharts.management.cattle.io -n fleet-local -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "harvester"},
						"status": {
							"summary": {
								"ready": 0,
								"desiredReady": 1,
								"nonReadyResources": [{
									"nonReadyStatus": [{"kind": "Deployment", "namespace": "harvester-system", "name": "harvester", "summary": {"message": ["0/3 replicas ready"]}}]
								}]
							},
							"conditions": [{"type": "Ready", "status": "False", "message": "Not ready"}]
						}
					}]
				}`,
			},
		},
	}

	report, err := RunUpgradeDiagnostics(exec, model.Version{
		ID:   "v1",
		Type: model.VersionTypeSupportBundle,
		Path: tmpDir,
	}, "sample-ws")
	if err != nil {
		t.Fatalf("RunUpgradeDiagnostics failed: %v", err)
	}

	if report.Status != common.HealthStatusCritical {
		t.Errorf("expected critical status due to failed upgrade job, got %q", report.Status)
	}

	up, ok := report.Data.(*UpgradeDiagnosticsData)
	if !ok {
		t.Fatalf("expected *UpgradeDiagnosticsData, got %T", report.Data)
	}
	if up.Summary.UpgradesActive != 1 || up.Summary.JobsFailed != 1 || up.Summary.LogFilesFound != 1 || up.Summary.ManagedChartsNotReady != 1 {
		t.Errorf("unexpected upgrade summary: %+v", up.Summary)
	}

	md := common.FormatMarkdown(report)
	for _, needle := range []string{"# Harvester Diagnostics: upgrade", "hvst-upgrade-123", "Pre-draining", "apply-hvst-upgrade-123-on-node-2", "hvst-upgrade-123-apply-manifests.log"} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q", needle)
		}
	}
}

func TestRunUpgradeDiagnostics_JobQueryErrorMarksUnknown(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get upgrades.harvesterhci.io -A -o json":                     {Stdout: `{"items": []}`},
			"kubectl get upgradeplans.management.harvesterhci.io -A -o json":      {Stderr: "the server doesn't have a resource type", Err: fmt.Errorf("exit status 1")},
			"kubectl get managedcharts.management.cattle.io -n fleet-local -o json": {Stdout: `{"items": []}`},
			"kubectl get plans.upgrade.cattle.io -n cattle-system -o json":        {Stdout: `{"items": []}`},
			"kubectl get jobs -n cattle-system -o json": {
				Stderr: "apiserver timeout",
				Err:    fmt.Errorf("exit status 1"),
			},
			"kubectl get jobs -n harvester-system -o json": {Stdout: `{"items": []}`},
		},
	}

	report, err := RunUpgradeDiagnostics(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "ws")
	if err != nil {
		t.Fatalf("RunUpgradeDiagnostics failed: %v", err)
	}
	if report.Status != common.HealthStatusUnknown {
		t.Fatalf("expected status unknown on job query error, got %q", report.Status)
	}
	if len(report.Warnings) == 0 {
		t.Fatalf("expected warning recorded for cattle-system jobs query error")
	}
}

