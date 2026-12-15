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
		Status:        common.HealthStatusDegraded,
		Findings:      findings,
		BundleContext: &common.BundleContext{VersionType: "runtime"},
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
		"| **Node kernel** | 5.14.0 | - | 5.14.0 ×1, 6.4.0 ×1 |",
		"| **VMs stopped but should run** | 10 | - | 34 |",
		"| **Default CPU model support** | Example-CPU 2/2 nodes, 40 VMs | - | Example-CPU 0/2 nodes, 40 VMs |",
		"| **Harvester** | v1.0.0 | - | v1.0.0 |",
		"### `v1` → `v2`",
		"### `v2` → `v3`",
		"- **Cannot compare (1)**\n  - `v2`: simulator not running",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("expected markdown to contain %q, got:\n%s", want, md)
		}
	}
	if strings.Contains(md, "### `v1` → `v3`") || strings.Contains(md, "| `node-1` |") {
		t.Errorf("comparison must not skip the failed intermediate version:\n%s", md)
	}
}

func TestFormatComparisonMarkdownFindingLifecycle(t *testing.T) {
	stopped := func(count string) common.Finding {
		return common.Finding{
			Severity: common.SeverityWarning, Category: "vm",
			Resource: "virtualmachines (" + count + " should be running)",
			Title:    count + " VirtualMachines are Stopped although their runStrategy expects them to run",
			Message:  "Stopped VMs expected to run.",
		}
	}
	cordoned := common.Finding{
		Severity: common.SeverityWarning, Category: "node", Resource: "node/node-1",
		Title: "Node is unschedulable (cordoned)",
	}
	pod := common.Finding{Severity: common.SeverityWarning, Category: "pod", Resource: "pods (1 unhealthy)", Title: "1 unhealthy pods detected"}
	event := common.Finding{Severity: common.SeverityInfo, Category: "event", Resource: "events (1 warnings)", Title: "1 Warning events found in cluster"}
	upgrade := common.Finding{Severity: common.SeverityInfo, Category: "upgrade", Resource: "upgrade/system/upgrade-a", Title: "Harvester upgrade to v1.1.0 in progress (InProgress)"}
	cpu := common.Finding{Severity: common.SeverityCritical, Category: "cpu-model", Resource: "cpu-model/Example-CPU", Title: "Cluster default CPU model Example-CPU is supported by 0/1 nodes"}

	before := compareReport("5.14.0", 2, []string{"node-1"}, stopped("2"), cordoned, pod, event, upgrade)
	beforeData := overviewData(before)
	beforeData.CPUModels = []CPUModelCompatibility{{Model: "Example-CPU", SupportedNodes: []string{"node-1"}}}

	after := compareReport("6.4.0", 3, nil, stopped("3"), cordoned, cpu)
	afterData := overviewData(after)
	afterData.Summary.PodsUnhealthy = 0
	afterData.CPUModels = []CPUModelCompatibility{{Model: "Example-CPU", UnsupportedNodes: []string{"node-1"}}}
	afterData.Upgrades = []UpgradeOverview{{Namespace: "system", Name: "upgrade-a", Completed: true}}

	md := FormatComparisonMarkdown("ws", []VersionReport{
		{VersionID: "v1", Report: before},
		{VersionID: "v2", Report: after},
	})
	for _, want := range []string{
		"- **New (1)**\n  - [critical] Cluster default CPU model Example-CPU is supported by 0/1 nodes",
		"- **Changed (1)**\n  - [warning → warning] 2 VirtualMachines are Stopped although their runStrategy expects them to run → 3 VirtualMachines",
		"- **Ongoing (1)**\n  - [warning] Node is unschedulable (cordoned)",
		"- **Not observed in newer version (1)**\n  - [info] 1 Warning events found in cluster",
		"- **Confirmed resolved (2)**",
		"[warning] 1 unhealthy pods detected",
		"[info] Harvester upgrade to v1.1.0 in progress (InProgress)",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("expected markdown to contain %q, got:\n%s", want, md)
		}
	}
}

func TestFormatComparisonMarkdownUsesBundleCoverage(t *testing.T) {
	old := compareReport("5.14.0", 0, nil,
		common.Finding{Severity: common.SeverityWarning, Category: "pod", Resource: "pods (1 unhealthy)", Title: "1 unhealthy pods detected"})
	newer := &common.DiagnosticReport{
		BundleContext: &common.BundleContext{
			VersionType:           "support-bundle",
			CollectedNamespaces:   []string{"default"},
			UncollectedNamespaces: []string{"workloads"},
		},
		Data: &OverviewData{},
	}
	md := FormatComparisonMarkdown("ws", []VersionReport{
		{VersionID: "v1", Report: old},
		{VersionID: "v2", Report: newer},
	})
	if !strings.Contains(md, "- **Not observed in newer version (1)**") ||
		!strings.Contains(md, "one or more namespaces are not collected") {
		t.Errorf("expected incomplete bundle coverage to prevent resolution, got:\n%s", md)
	}
}

func TestFormatComparisonMarkdownChecksStorageNamespaceCoverage(t *testing.T) {
	old := compareReport("5.14.0", 0, nil,
		common.Finding{Severity: common.SeverityCritical, Category: "storage", Resource: "longhorn-volumes (1 faulted)", Title: "1 Longhorn volumes are faulted"})
	newer := &common.DiagnosticReport{
		BundleContext: &common.BundleContext{
			VersionType:         "support-bundle",
			CollectedNamespaces: []string{"default"},
			UncollectedNamespaces: []string{
				"longhorn-system",
			},
		},
		Data: &OverviewData{},
	}
	md := FormatComparisonMarkdown("ws", []VersionReport{
		{VersionID: "v1", Report: old},
		{VersionID: "v2", Report: newer},
	})
	if !strings.Contains(md, "- **Not observed in newer version (1)**") ||
		!strings.Contains(md, `namespace "longhorn-system" is not collected`) {
		t.Errorf("expected Longhorn namespace coverage to prevent resolution, got:\n%s", md)
	}
}

func TestFormatComparisonMarkdownUnknownCoverageCannotCompare(t *testing.T) {
	old := compareReport("5.14.0", 0, nil,
		common.Finding{Severity: common.SeverityWarning, Category: "pod", Resource: "pods (1 unhealthy)", Title: "1 unhealthy pods detected"})
	newer := &common.DiagnosticReport{
		BundleContext: &common.BundleContext{VersionType: "support-bundle"},
		Data:          &OverviewData{},
	}
	md := FormatComparisonMarkdown("ws", []VersionReport{
		{VersionID: "v1", Report: old},
		{VersionID: "v2", Report: newer},
	})
	if !strings.Contains(md, "- **Cannot compare (1)**") ||
		!strings.Contains(md, "support-bundle namespace coverage is not proven complete") {
		t.Errorf("expected unknown bundle coverage to be incomparable, got:\n%s", md)
	}
}

func TestFindingKeyKeepsPerResourceNames(t *testing.T) {
	node1 := common.Finding{Category: "node", Resource: "node/node-1", Title: "Node is NotReady"}
	node2 := common.Finding{Category: "node", Resource: "node/node-2", Title: "Node is NotReady"}
	vm1 := common.Finding{Category: "vm", Resource: "virtualmachine/team-a/vm-1", Title: "VM is abnormal"}
	vm2 := common.Finding{Category: "vm", Resource: "virtualmachine/team-a/vm-2", Title: "VM is abnormal"}
	for _, pair := range [][2]common.Finding{{node1, node2}, {vm1, vm2}} {
		if findingKey(pair[0]) == findingKey(pair[1]) {
			t.Fatalf("different per-resource findings must not collide: %#v", pair)
		}
	}

	podCount1 := common.Finding{Category: "pod", Resource: "pods (1 unhealthy)", Title: "1 unhealthy pods detected"}
	podCount2 := common.Finding{Category: "pod", Resource: "pods (2 unhealthy)", Title: "2 unhealthy pods detected"}
	if findingKey(podCount1) != findingKey(podCount2) {
		t.Fatal("aggregate finding counts must not change the finding identity")
	}
}
