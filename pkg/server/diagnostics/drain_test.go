package diagnostics

import (
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunDrainDiagnostics_LastReplicaPDBAndStuckMigration(t *testing.T) {
	exec := &mockExecutor{
		responses: map[string]struct {
			stdout string
			stderr string
			err    error
		}{
			"kubectl get nodes -o json": {
				stdout: `{
					"items": [{
						"metadata": {
							"name": "node-1",
							"annotations": {
								"harvesterhci.io/drain-requested": "true",
								"harvesterhci.io/maintain-status": "running"
							}
						},
						"spec": {"unschedulable": true},
						"status": {"conditions": [{"type": "Ready", "status": "True"}]}
					}]
				}`,
			},
			"kubectl get pods -A -o json": {
				stdout: `{
					"items": [
						{
							"metadata": {"name": "virt-launcher-db-1", "namespace": "default", "ownerReferences": [{"kind": "VirtualMachineInstance"}]},
							"spec": {"nodeName": "node-1"},
							"status": {"phase": "Running"}
						},
						{
							"metadata": {"name": "kube-proxy-xyz", "namespace": "kube-system", "ownerReferences": [{"kind": "DaemonSet"}]},
							"spec": {"nodeName": "node-1"},
							"status": {"phase": "Running"}
						}
					]
				}`,
			},
			"kubectl get virtualmachineinstances.kubevirt.io -A -o json": {
				stdout: `{
					"items": [{
						"metadata": {"namespace": "default", "name": "db-1"},
						"spec": {"volumes": [{"name": "disk-0", "persistentVolumeClaim": {"claimName": "db-1-disk-0"}}]},
						"status": {"nodeName": "node-1"}
					}]
				}`,
			},
			"kubectl get pvc -A -o json": {
				stdout: `{
					"items": [{
						"metadata": {"namespace": "default", "name": "db-1-disk-0"},
						"spec": {"volumeName": "pvc-sole-replica"}
					}]
				}`,
			},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json": {
				stdout: `{
					"items": [{
						"spec": {"volumeName": "pvc-sole-replica", "nodeID": "node-1"},
						"status": {"currentState": "running"}
					}]
				}`,
			},
			"kubectl get pdb -A -o json": {
				stdout: `{
					"items": [{
						"metadata": {"namespace": "longhorn-system", "name": "instance-manager-pdb"},
						"status": {"currentHealthy": 1, "desiredHealthy": 1, "expectedPods": 1, "disruptionsAllowed": 0}
					}]
				}`,
			},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -A -o json": {
				stdout: `{
					"items": [{
						"metadata": {"namespace": "default", "name": "db-1-mig"},
						"spec": {"vmiName": "db-1"},
						"status": {"phase": "Scheduling", "migrationState": {"sourceNode": "node-1"}}
					}]
				}`,
			},
			"kubectl get kubevirt.kubevirt.io kubevirt -n harvester-system -o json": {
				stdout: `{"spec": {"configuration": {}}}`,
			},
		},
	}

	report, err := RunDrainDiagnostics(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "sample-ws", "")
	if err != nil {
		t.Fatalf("RunDrainDiagnostics failed: %v", err)
	}
	if report.Status != HealthStatusCritical {
		t.Errorf("expected critical status due to last-healthy-replica on draining node, got %q", report.Status)
	}
	d := report.Data.(*DrainDiagnosticsData)
	if d.Summary.NodesDrainingOrCordoned != 1 || d.Summary.LastReplicaBlockers != 1 || d.Summary.BlockingPDBs != 1 || d.Summary.StuckMigrations != 1 || d.Summary.UnevictedPods != 1 {
		t.Errorf("unexpected drain summary: %+v", d.Summary)
	}

	md := FormatMarkdown(report)
	for _, needle := range []string{"# Harvester Diagnostics: drain", "pvc-sole-replica", "instance-manager-pdb", "db-1-mig"} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q", needle)
		}
	}
}
