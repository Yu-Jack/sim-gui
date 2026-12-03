package overview

import (
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func compareReport(kernel string, shouldRun int, cpuSupported []string, findings ...common.Finding) *common.DiagnosticReport {
	nodes := []NodeOverview{
		{Name: "node-1", Ready: true, KubeletVersion: "v1.33.5", OSImage: "Example OS", KernelVersion: kernel},
		{Name: "node-2", Ready: true, KubeletVersion: "v1.33.5", OSImage: "Example OS", KernelVersion: "5.14.0"},
	}
	unsupported := []string{}
	for _, n := range []string{"node-1", "node-2"} {
		found := false
		for _, s := range cpuSupported {
			found = found || s == n
		}
		if !found {
			unsupported = append(unsupported, n)
		}
	}
	return &common.DiagnosticReport{
		Status:   common.HealthStatusDegraded,
		Findings: findings,
		Data: &OverviewData{
			HarvesterVersion: "v1.0.0",
			Nodes:            nodes,
			Summary:          OverviewSummary{NodesTotal: 2, NodesReady: 2, VMsTotal: 40, VMsShouldBeRunning: shouldRun},
			CPUModels: []CPUModelCompatibility{{
				Model: "Example-CPU", IsDefault: true, SupportedNodes: cpuSupported, UnsupportedNodes: unsupported, VMs: 40,
			}},
		},
	}
}

func TestFormatComparisonMarkdown(t *testing.T) {
	stopped := func(n string) common.Finding {
		return common.Finding{Severity: common.SeverityWarning, Category: "vm", Resource: "virtualmachines (" + n + " should be running)", Title: n + " VirtualMachines are Stopped although their runStrategy expects them to run"}
	}
	cpu := common.Finding{Severity: common.SeverityCritical, Category: "cpu-model", Resource: "cpu-model/Example-CPU", Title: "Cluster default CPU model Example-CPU is supported by 0/2 nodes (40 VMs affected)"}
	oldOnly := common.Finding{Severity: common.SeverityInfo, Category: "upgrade", Resource: "upgrade/x", Title: "Harvester upgrade to v1.1.0 in progress"}

	md := FormatComparisonMarkdown("ws", []VersionReport{
		{VersionID: "v1", Report: compareReport("5.14.0", 10, []string{"node-1", "node-2"}, stopped("10"), oldOnly)},
		{VersionID: "v2", Err: "simulator not running"},
		{VersionID: "v3", Report: compareReport("6.4.0", 34, nil, stopped("34"), cpu)},
	})

	for _, want := range []string{
		"# Overview Comparison: `ws` (v1 → v2 → v3)",
		"- **`v2`**: overview failed: simulator not running",
		"| **Node kernel** | 5.14.0 | 5.14.0 ×1, 6.4.0 ×1 |",
		"| **VMs stopped but should run** | 10 | 34 |",
		"| **Default CPU model support** | Example-CPU 2/2 nodes, 40 VMs | Example-CPU 0/2 nodes, 40 VMs |",
		"| Harvester | v1.0.0 | v1.0.0 |",
		"### `v1` → `v3`",
		"- **New (1)**\n  - [critical] Cluster default CPU model Example-CPU is supported by 0/2 nodes",
		"- **Changed (1)**\n  - [warning → warning] 10 VirtualMachines are Stopped although their runStrategy expects them to run → 34 VirtualMachines",
		"- **Resolved (1)**\n  - [info] Harvester upgrade to v1.1.0 in progress",
		"| `node-1` | Ready / v1.33.5 / Example OS / 5.14.0 | Ready / v1.33.5 / Example OS / 6.4.0 |",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("expected markdown to contain %q, got:\n%s", want, md)
		}
	}
	if strings.Contains(md, "| `node-2` |") {
		t.Errorf("unchanged nodes must be omitted:\n%s", md)
	}
}
