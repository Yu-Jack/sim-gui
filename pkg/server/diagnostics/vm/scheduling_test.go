package vm

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunVMInspector_ExplainsUnschedulablePendingPod(t *testing.T) {
	pod := `{"items": [{
		"metadata": {"name": "virt-launcher-vm1-abc", "creationTimestamp": "2026-09-24T12:26:04Z"},
		"spec": {
			"nodeSelector": {"cpu-model.node.kubevirt.io/Cascadelake-Server": "true"},
			"affinity": {"nodeAffinity": {"requiredDuringSchedulingIgnoredDuringExecution": {"nodeSelectorTerms": [
				{"matchExpressions": [{"key": "topology.kubernetes.io/zone", "operator": "In", "values": ["zone1"]}]}
			]}}}
		},
		"status": {"phase": "Pending"}
	}]}`
	nodes := `{"items": [
		{"metadata": {"name": "n1", "labels": {"topology.kubernetes.io/zone": "zone1", "cpu-model.node.kubevirt.io/Cascadelake-Server-noTSX": "true"}},
		 "spec": {"taints": [{"key": "node.kubernetes.io/not-ready", "effect": "NoSchedule"}]},
		 "status": {"conditions": [{"type": "Ready", "status": "True"}]}},
		{"metadata": {"name": "n2", "labels": {"topology.kubernetes.io/zone": "zone2"}},
		 "status": {"conditions": [{"type": "Ready", "status": "True"}]}}
	]}`
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachine.kubevirt.io vm1 -n default -o json": {
				Stdout: `{
					"metadata": {"name": "vm1", "namespace": "default"},
					"spec": {"runStrategy": "RerunOnFailure", "template": {"spec": {"volumes": [], "networks": []}}},
					"status": {"printableStatus": "ErrorUnschedulable", "ready": false}
				}`,
			},
			"kubectl get virtualmachineinstance.kubevirt.io vm1 -n default -o json": {
				Stdout: `{"metadata": {"name": "vm1"}, "status": {"phase": "Scheduling"}}`,
			},
			"kubectl get pods -n default -l harvesterhci.io/vmName=vm1 -o json":           {Stdout: pod},
			"kubectl get pods -n default -l vm.kubevirt.io/name=vm1 -o json":              {Stdout: pod},
			"kubectl get nodes -o json":                                                   {Stdout: nodes},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -n default -o json": {Stdout: `{"items": []}`},
			"kubectl get events -n default -o json":                                       {Stdout: `{"items": []}`},
			"kubectl get kubevirt.kubevirt.io kubevirt -n harvester-system -o json":       {Stderr: "NotFound", Err: fmt.Errorf("exit status 1")},
		},
	}

	report, err := RunVMInspector(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "ws", "default", "vm1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	vmData := report.Data.(*VMInspectorData)
	if len(vmData.Scheduling) != 1 {
		t.Fatalf("expected one scheduling analysis, got %+v", vmData.Scheduling)
	}
	sched := vmData.Scheduling[0]
	if len(sched.BlockingOnAllNodes) != 1 || sched.BlockingOnAllNodes[0].Key != "cpu-model.node.kubevirt.io/Cascadelake-Server" {
		t.Errorf("expected cpu-model label to block every node, got %+v", sched.BlockingOnAllNodes)
	}

	var found *common.Finding
	for i := range report.Findings {
		if report.Findings[i].Category == "scheduling" {
			found = &report.Findings[i]
		}
	}
	if found == nil || found.Severity != common.SeverityCritical || !strings.Contains(found.Message, "Cascadelake-Server") {
		t.Fatalf("expected critical scheduling finding naming the cpu-model label, got %+v", found)
	}

	md := common.FormatMarkdown(report)
	for _, needle := range []string{"Scheduling Analysis", "Blocking on every node", "node.kubernetes.io/not-ready:NoSchedule` (node Ready)"} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q", needle)
		}
	}
}
