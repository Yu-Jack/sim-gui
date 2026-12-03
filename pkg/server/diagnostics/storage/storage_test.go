package storage

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunStorageDiagnostics_DiskFullFaultedVolumeAndUnboundPVC(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes.longhorn.io -n longhorn-system -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "node-1"},
						"spec": {
							"allowScheduling": true,
							"disks": {"default-disk": {"path": "/var/lib/harvester/defaultdisk", "allowScheduling": true}}
						},
						"status": {
							"conditions": {
								"Ready": {"status": "True"},
								"Schedulable": {"status": "True"}
							},
							"diskStatus": {
								"default-disk": {
									"storageMaximum": 1000,
									"storageAvailable": 40,
									"storageScheduled": 900,
									"conditions": {
										"Ready": {"status": "True"},
										"Schedulable": {"status": "False", "message": "disk space below minimal available"}
									}
								}
							}
						}
					}]
				}`,
			},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "pvc-ok"},
							"spec": {"size": "10737418240", "numberOfReplicas": 3},
							"status": {"state": "attached", "robustness": "healthy", "currentNodeID": "node-1"}
						},
						{
							"metadata": {"name": "pvc-bad"},
							"spec": {"size": "10737418240", "numberOfReplicas": 3},
							"status": {
								"state": "attached",
								"robustness": "faulted",
								"currentNodeID": "node-1",
								"kubernetesStatus": {"namespace": "default", "pvcName": "db-data"}
							}
						}
					]
				}`,
			},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "pvc-ok-r-1"},
							"spec": {"volumeName": "pvc-ok", "nodeID": "node-1"},
							"status": {"currentState": "running"}
						},
						{
							"metadata": {"name": "pvc-bad-r-1"},
							"spec": {"volumeName": "pvc-bad", "nodeID": "node-1", "desireState": "running", "failedAt": "2026-09-24T11:30:00Z"},
							"status": {"currentState": "stopped", "instanceManagerName": "instance-manager-abc123"}
						}
					]
				}`,
			},
			"kubectl get storageclass -o json": {
				Stdout: `{"items": [{"metadata": {"name": "harvester-longhorn"}, "parameters": {"numberOfReplicas": "3"}}]}`,
			},
			"kubectl get pvc -A -o json": {
				Stdout: `{
					"items": [
						{"metadata": {"name": "db-data", "namespace": "default"}, "spec": {"storageClassName": "harvester-longhorn"}, "status": {"phase": "Bound"}},
						{"metadata": {"name": "new-disk", "namespace": "default"}, "spec": {"storageClassName": "harvester-longhorn"}, "status": {"phase": "Pending"}}
					]
				}`,
			},
			"kubectl get pv -o json": {
				Stdout: `{"items": []}`,
			},
			"kubectl get virtualmachines.kubevirt.io -A -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"namespace": "default", "name": "db-vm"},
						"spec": {"template": {"spec": {"volumes": [{"name": "disk-0", "persistentVolumeClaim": {"claimName": "db-data"}}]}}}
					}]
				}`,
			},
		},
	}

	report, err := RunStorageDiagnostics(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "sample-ws")
	if err != nil {
		t.Fatalf("RunStorageDiagnostics failed: %v", err)
	}

	if report.Status != common.HealthStatusCritical {
		t.Errorf("expected critical status, got %q", report.Status)
	}

	st, ok := report.Data.(*StorageDiagnosticsData)
	if !ok {
		t.Fatalf("expected *StorageDiagnosticsData, got %T", report.Data)
	}
	if st.Summary.DisksUnhealthy != 1 || st.Summary.VolumesFaulted != 1 || st.Summary.ReplicasFailed != 1 || st.Summary.PVCsUnbound != 1 {
		t.Errorf("unexpected storage summary: %+v", st.Summary)
	}
	// Faulted volume should be sorted first and linked to its owning VM
	if len(st.Volumes) != 2 || st.Volumes[0].Name != "pvc-bad" {
		t.Errorf("expected faulted volume first, got %+v", st.Volumes)
	}
	if st.Volumes[0].VMNamespace != "default" || st.Volumes[0].VMName != "db-vm" {
		t.Errorf("expected faulted volume linked to default/db-vm, got %s/%s", st.Volumes[0].VMNamespace, st.Volumes[0].VMName)
	}

	md := common.FormatMarkdown(report)
	for _, needle := range []string{"# Harvester Diagnostics: storage", "pvc-bad", "pvc-bad-r-1", "instance-manager-abc123", "new-disk", "96.0%"} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q", needle)
		}
	}
}

func TestRunStorageDiagnostics_PVCQueryErrorMarksUnknown(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes.longhorn.io -n longhorn-system -o json":    {Stdout: `{"items": []}`},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json":  {Stdout: `{"items": []}`},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json": {Stdout: `{"items": []}`},
			"kubectl get pvc -A -o json": {
				Stderr: "forbidden",
				Err:    fmt.Errorf("exit status 1"),
			},
			"kubectl get pv -o json":                             {Stdout: `{"items": []}`},
			"kubectl get storageclass -o json":                   {Stdout: `{"items": []}`},
			"kubectl get virtualmachines.kubevirt.io -A -o json": {Stdout: `{"items": []}`},
		},
	}

	report, err := RunStorageDiagnostics(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "ws")
	if err != nil {
		t.Fatalf("RunStorageDiagnostics failed: %v", err)
	}
	if report.Status != common.HealthStatusUnknown {
		t.Fatalf("expected status unknown on PVC query error, got %q", report.Status)
	}
	if len(report.Warnings) == 0 {
		t.Fatalf("expected warning recorded for PVC query error")
	}
}

func TestAnalyzeLonghornNodes_ArrayConditions(t *testing.T) {
	raw := `{"items": [{
		"metadata": {"name": "node-1"},
		"spec": {"allowScheduling": true, "disks": {"d": {"path": "/data", "allowScheduling": true}}},
		"status": {
			"conditions": [{"type": "Ready", "status": "True"}, {"type": "Schedulable", "status": "True"}],
			"diskStatus": {"d": {"storageMaximum": 1000, "storageAvailable": 900,
				"conditions": [{"type": "Ready", "status": "True"}, {"type": "Schedulable", "status": "True"}]}}
		}
	}]}`
	data := &StorageDiagnosticsData{}
	report := &common.DiagnosticReport{}
	if err := analyzeLonghornNodes(raw, data, report); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data.Summary.LonghornNodesReady != 1 || data.Summary.DisksTotal != 1 || data.Summary.DisksUnhealthy != 0 {
		t.Fatalf("unexpected summary: %+v", data.Summary)
	}
	if len(report.Findings) != 0 {
		t.Fatalf("unexpected findings: %+v", report.Findings)
	}
}
