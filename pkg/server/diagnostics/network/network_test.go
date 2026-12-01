package network

import (
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunNetworkDiagnostics_PartialCoverageAndNotReadyVlanStatus(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get nodes -o json": {
				Stdout: `{"items": [{"metadata": {"name": "node-1"}}, {"metadata": {"name": "node-2"}}]}`,
			},
			"kubectl get clusternetworks.network.harvesterhci.io -o json": {
				Stdout: `{
					"items": [
						{"metadata": {"name": "mgmt"}, "status": {"conditions": [{"type": "Ready", "status": "True"}]}},
						{"metadata": {"name": "vlan-net"}, "status": {"conditions": [{"type": "Ready", "status": "True"}]}}
					]
				}`,
			},
			"kubectl get vlanconfigs.network.harvesterhci.io -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "vc-vlan-net"},
						"spec": {
							"clusterNetwork": "vlan-net",
							"uplink": {"nics": ["ens3"], "bondOptions": {"mode": "active-backup"}, "linkAttributes": {"mtu": 1500}}
						},
						"status": {"conditions": [{"type": "Applied", "status": "True"}]}
					}]
				}`,
			},
			"kubectl get vlanstatuses.network.harvesterhci.io -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "node-1-vlan-net"},
						"status": {
							"node": "node-1",
							"clusterNetwork": "vlan-net",
							"vlanConfig": "vc-vlan-net",
							"conditions": [{"type": "Ready", "status": "False", "message": "link down on ens3"}]
						}
					}]
				}`,
			},
			"kubectl get network-attachment-definitions.k8s.cni.cncf.io -A -o json": {
				Stdout: `{
					"items": [{
						"metadata": {
							"name": "vlan100",
							"namespace": "default",
							"labels": {"network.harvesterhci.io/clusternetwork": "vlan-net"}
						},
						"spec": {"config": "{\"type\":\"bridge\",\"bridge\":\"vlan-net-br\",\"vlan\":100}"}
					}]
				}`,
			},
		},
	}

	report, err := RunNetworkDiagnostics(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "sample-ws")
	if err != nil {
		t.Fatalf("RunNetworkDiagnostics failed: %v", err)
	}

	if report.Status != common.HealthStatusCritical {
		t.Errorf("expected critical status due to NotReady VlanStatus, got %q", report.Status)
	}

	netData, ok := report.Data.(*NetworkDiagnosticsData)
	if !ok {
		t.Fatalf("expected *NetworkDiagnosticsData, got %T", report.Data)
	}
	if netData.Summary.VlanStatusesNotReady != 1 || netData.Summary.NADsTotal != 1 {
		t.Errorf("unexpected network summary: %+v", netData.Summary)
	}
	if len(netData.NADs) != 1 || !strings.Contains(netData.NADs[0].Config, `"vlan":100`) {
		t.Errorf("expected NAD spec.config to be preserved, got %+v", netData.NADs)
	}
	// Should detect missing node-2 coverage on vlan-net
	foundPartial := false
	for _, f := range report.Findings {
		if strings.Contains(f.Message, "node-2") {
			foundPartial = true
		}
	}
	if !foundPartial {
		t.Errorf("expected finding about missing VlanStatus coverage on node-2, got %+v", report.Findings)
	}

	md := common.FormatMarkdown(report)
	for _, needle := range []string{"# Harvester Diagnostics: network", "vlan-net", "vlan100", "link down on ens3", `"bridge":"vlan-net-br"`} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q", needle)
		}
	}
}
