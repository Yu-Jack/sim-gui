package drain

import (
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunDrainDiagnostics_LastReplicaPDBAndStuckMigration(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes -o json": {
				Stdout: `{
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
				Stdout: `{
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
				Stdout: `{
					"items": [{
						"metadata": {"namespace": "default", "name": "db-1"},
						"spec": {"volumes": [{"name": "disk-0", "persistentVolumeClaim": {"claimName": "db-1-disk-0"}}]},
						"status": {"nodeName": "node-1"}
					}]
				}`,
			},
			"kubectl get pvc -A -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"namespace": "default", "name": "db-1-disk-0"},
						"spec": {"volumeName": "pvc-sole-replica"}
					}]
				}`,
			},
			"kubectl get pv -o json": {
				Stdout: `{"items":[{"metadata":{"name":"pvc-sole-replica"},"spec":{"csi":{"driver":"driver.longhorn.io","volumeHandle":"pvc-sole-replica"}}}]}`,
			},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json": {
				Stdout: `{
					"items": [{
						"spec": {"volumeName": "pvc-sole-replica", "nodeID": "node-1"},
						"status": {"currentState": "running"}
					}]
				}`,
			},
			"kubectl get pdb -A -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"namespace": "longhorn-system", "name": "instance-manager-pdb"},
						"status": {"currentHealthy": 1, "desiredHealthy": 1, "expectedPods": 1, "disruptionsAllowed": 0}
					}]
				}`,
			},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -A -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"namespace": "default", "name": "db-1-mig"},
						"spec": {"vmiName": "db-1"},
						"status": {"phase": "Scheduling", "migrationState": {"sourceNode": "node-1"}}
					}]
				}`,
			},
			"kubectl get kubevirt.kubevirt.io kubevirt -n harvester-system -o json": {
				Stdout: `{"spec": {"configuration": {}}}`,
			},
		},
	}

	report, err := RunDrainDiagnostics(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "sample-ws", "")
	if err != nil {
		t.Fatalf("RunDrainDiagnostics failed: %v", err)
	}
	if report.Status != common.HealthStatusDegraded {
		t.Errorf("expected warning for potential last-replica risk on draining node, got %q", report.Status)
	}
	d := report.Data.(*DrainDiagnosticsData)
	if d.Summary.NodesDrainingOrCordoned != 1 || d.Summary.LastReplicaBlockers != 1 || d.Summary.BlockingPDBs != 1 || d.Summary.StuckMigrations != 1 || d.Summary.UnevictedPods != 1 {
		t.Errorf("unexpected drain summary: %+v", d.Summary)
	}

	md := common.FormatMarkdown(report)
	for _, needle := range []string{"# Harvester Diagnostics: drain", "pvc-sole-replica", "instance-manager-pdb", "db-1-mig"} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q", needle)
		}
	}
}

func TestDrainPDBMatchesOnlyTargetNodePods(t *testing.T) {
	pdbs := `{"items":[
		{"metadata":{"name":"selected","namespace":"app"},"spec":{"selector":{"matchExpressions":[{"key":"app","operator":"In","values":["web"]}]}},"status":{"expectedPods":1,"currentHealthy":1,"desiredHealthy":1,"disruptionsAllowed":0}},
		{"metadata":{"name":"other","namespace":"app"},"spec":{"selector":{"matchLabels":{"app":"db"}}},"status":{"expectedPods":1,"currentHealthy":1,"desiredHealthy":1,"disruptionsAllowed":0}}
	]}`
	pods := `{"items":[
		{"metadata":{"namespace":"app","name":"web","labels":{"app":"web"}},"spec":{"nodeName":"node-1"}},
		{"metadata":{"namespace":"app","name":"web-ds","labels":{"app":"web"},"ownerReferences":[{"kind":"DaemonSet","name":"ds"}]},"spec":{"nodeName":"node-3"}},
		{"metadata":{"namespace":"app","name":"db","labels":{"app":"db"}},"spec":{"nodeName":"node-2"}},
		{"metadata":{"namespace":"different","name":"web","labels":{"app":"web"}},"spec":{"nodeName":"node-2"}}
	]}`
	for _, tc := range []struct {
		name        string
		draining    map[string]bool
		severity    common.Severity
		wantTargets int
	}{
		{"no drain", map[string]bool{}, common.SeverityInfo, 0},
		{"draining node", map[string]bool{"node-1": true}, common.SeverityWarning, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := &DrainDiagnosticsData{PDBCheck: DrainCheckStatus{Complete: true}}
			report := &common.DiagnosticReport{}
			if err := analyzeBlockingPDBs(pdbs, pods, "", tc.draining, data, report); err != nil {
				t.Fatal(err)
			}
			if len(report.Findings) != 1 || report.Findings[0].Severity != tc.severity {
				t.Fatalf("unexpected findings: %+v", report.Findings)
			}
			for _, pdb := range data.BlockingPDBs {
				if pdb.Name == "selected" && (len(pdb.MatchingNodes) != 1 || pdb.MatchingNodes[0] != "node-1" || len(pdb.TargetNodes) != tc.wantTargets) {
					t.Errorf("incorrect node matching: %+v", pdb)
				}
				if pdb.Name == "other" && len(pdb.TargetNodes) != 0 {
					t.Errorf("unrelated pod matched: %+v", pdb)
				}
			}
		})
	}
	data := &DrainDiagnosticsData{PDBCheck: DrainCheckStatus{Complete: true}}
	if err := analyzeBlockingPDBs(pdbs, "", "node-1", nil, data, &common.DiagnosticReport{}); err != nil {
		t.Fatal(err)
	}
	if data.PDBCheck.Complete {
		t.Error("missing pods must make PDB correlation incomplete")
	}
}

func TestDrainLastReplicaResolvesCSIVolumeAndMissingData(t *testing.T) {
	vmis := `{"items":[{"metadata":{"namespace":"app","name":"vm"},"spec":{"volumes":[{"persistentVolumeClaim":{"claimName":"disk"}}]},"status":{"nodeName":"node-1"}}]}`
	pvcs := `{"items":[{"metadata":{"namespace":"app","name":"disk"},"spec":{"volumeName":"pv-name"}}]}`
	pvs := `{"items":[{"metadata":{"name":"pv-name"},"spec":{"csi":{"driver":"driver.longhorn.io","volumeHandle":"volume-handle"}}}]}`
	replicas := `{"items":[{"spec":{"volumeName":"volume-handle","nodeID":"node-1"},"status":{"currentState":"running"}}]}`
	data := &DrainDiagnosticsData{LastReplicaCheck: DrainCheckStatus{Complete: true}}
	report := &common.DiagnosticReport{}
	if err := analyzeLastHealthyReplicas(vmis, pvcs, pvs, replicas, "", nil, data, report); err != nil {
		t.Fatal(err)
	}
	if len(data.LastReplicaBlockers) != 1 || data.LastReplicaBlockers[0].LonghornVolume != "volume-handle" || report.Findings[0].Severity != common.SeverityWarning {
		t.Fatalf("expected potential risk using CSI volume handle: %+v, %+v", data, report.Findings)
	}
	data = &DrainDiagnosticsData{LastReplicaCheck: DrainCheckStatus{Complete: true}}
	if err := analyzeLastHealthyReplicas(vmis, `{"items":[]}`, pvs, replicas, "", nil, data, &common.DiagnosticReport{}); err != nil {
		t.Fatal(err)
	}
	if data.LastReplicaCheck.Complete || len(data.LastReplicaCheck.Reasons) == 0 || len(data.LastReplicaBlockers) != 0 {
		t.Fatalf("missing PVC must be incomplete: %+v", data)
	}
	data = &DrainDiagnosticsData{LastReplicaCheck: DrainCheckStatus{Complete: true}}
	if err := analyzeLastHealthyReplicas(vmis, pvcs, pvs, `{"items":[]}`, "", nil, data, &common.DiagnosticReport{}); err != nil {
		t.Fatal(err)
	}
	if data.LastReplicaCheck.Complete {
		t.Error("no running replica must not be reported as a complete check")
	}
}

func TestDrainPendingEvacuationMatchesAnnotation(t *testing.T) {
	raw := `{"items":[{"metadata":{"namespace":"app","name":"migration","annotations":{"kubevirt.io/evacuationMigration":"node-1"}},"spec":{"vmiName":"vm"},"status":{"phase":"Pending"}}]}`
	for _, node := range []string{"node-1", "node-2"} {
		t.Run(node, func(t *testing.T) {
			data := &DrainDiagnosticsData{}
			analyzeStuckMigrations(raw, node, data, &common.DiagnosticReport{})
			if node == "node-1" && (len(data.StuckMigrations) != 1 || data.StuckMigrations[0].SourceNode != node) {
				t.Fatalf("missing evacuation migration: %+v", data.StuckMigrations)
			}
			if node == "node-2" && len(data.StuckMigrations) != 0 {
				t.Fatalf("unrelated migration matched: %+v", data.StuckMigrations)
			}
		})
	}
}

func TestDrainMissingPVCQueryIsIncomplete(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes -o json":                                           {Stdout: `{"items":[]}`},
			"kubectl get pods -A -o json":                                         {Stdout: `{"items":[]}`},
			"kubectl get pdb -A -o json":                                          {Stdout: `{"items":[]}`},
			"kubectl get virtualmachineinstances.kubevirt.io -A -o json":          {Stdout: `{"items":[]}`},
			"kubectl get pvc -A -o json":                                          {Stderr: "permission denied", Err: fmt.Errorf("denied")},
			"kubectl get pv -o json":                                              {Stdout: `{"items":[]}`},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json":         {Stdout: `{"items":[]}`},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -A -o json": {Stdout: `{"items":[]}`},
		}}
	report, err := RunDrainDiagnostics(exec, model.Version{Type: model.VersionTypeRuntime}, "ws", "")
	if err != nil {
		t.Fatal(err)
	}
	data := report.Data.(*DrainDiagnosticsData)
	if report.Status != common.HealthStatusUnknown || data.LastReplicaCheck.Complete || !strings.Contains(strings.Join(data.LastReplicaCheck.Reasons, " "), "permission denied") {
		t.Fatalf("missing PVC error must be visible: status=%s check=%+v", report.Status, data.LastReplicaCheck)
	}
	md := common.FormatMarkdown(report)
	if strings.Contains(md, "No issues detected.") {
		t.Errorf("incomplete report markdown must not claim no issues detected:\n%s", md)
	}
}

func TestDrainCompletedMaintenanceNodeIsNotDraining(t *testing.T) {
	raw := `{"items":[{"metadata":{"name":"node-1","annotations":{"harvesterhci.io/maintain-status":"completed"}},"spec":{"unschedulable":false},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}`
	data := &DrainDiagnosticsData{}
	report := &common.DiagnosticReport{}
	draining := map[string]bool{}
	if err := analyzeDrainNodes(raw, "", data, report, draining); err != nil {
		t.Fatal(err)
	}
	if draining["node-1"] || data.Summary.NodesDrainingOrCordoned != 0 {
		t.Fatalf("completed maintenance node should not be marked draining: draining=%v summary=%+v", draining, data.Summary)
	}
}
