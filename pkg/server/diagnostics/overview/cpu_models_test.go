package overview

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func TestAnalyzeCPUModels_DefaultModelUnsupported(t *testing.T) {
	nodes := `{"items": [
		{"metadata": {"name": "n1", "labels": {"cpu-model.node.kubevirt.io/Skylake-Server": "true", "cpu-model.node.kubevirt.io/Cascadelake-Server": "false"}}},
		{"metadata": {"name": "n2", "labels": {"cpu-model.node.kubevirt.io/Skylake-Server": "true"}}},
		{"metadata": {"name": "n3", "labels": {"cpu-model.node.kubevirt.io/Skylake-Server": "true"}}}
	]}`
	vms := `{"items": [
		{"metadata": {"namespace": "default", "name": "uses-default"}, "spec": {"template": {"spec": {"domain": {}}}}},
		{"metadata": {"namespace": "default", "name": "uses-default-2"}, "spec": {"template": {"spec": {"domain": {"cpu": {"cores": 2}}}}}},
		{"metadata": {"namespace": "default", "name": "explicit-ok"}, "spec": {"template": {"spec": {"domain": {"cpu": {"model": "Skylake-Server"}}}}}},
		{"metadata": {"namespace": "default", "name": "passthrough"}, "spec": {"template": {"spec": {"domain": {"cpu": {"model": "host-passthrough"}}}}}}
	]}`

	data := &OverviewData{}
	report := &common.DiagnosticReport{}
	if err := analyzeCPUModels(nodes, vms, "Cascadelake-Server", data, report); err != nil {
		t.Fatalf("analyzeCPUModels failed: %v", err)
	}

	if len(data.CPUModels) != 2 || data.CPUModels[0].Model != "Cascadelake-Server" || !data.CPUModels[0].IsDefault {
		t.Fatalf("default model should be listed first: %+v", data.CPUModels)
	}
	def := data.CPUModels[0]
	if def.VMs != 2 || len(def.SupportedNodes) != 0 || len(def.UnsupportedNodes) != 3 {
		t.Fatalf("unexpected default model compatibility: %+v", def)
	}
	raw, err := json.Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "null") {
		t.Fatalf("empty node lists must serialize as [] not null: %s", raw)
	}
	if data.CPUModels[1].VMs != 1 || len(data.CPUModels[1].UnsupportedNodes) != 0 {
		t.Fatalf("explicit Skylake-Server should be fully supported: %+v", data.CPUModels[1])
	}

	if len(report.Findings) != 1 {
		t.Fatalf("expected exactly one finding, got %+v", report.Findings)
	}
	f := report.Findings[0]
	if f.Severity != common.SeverityCritical || !strings.Contains(f.Title, "0/3 nodes") || !strings.Contains(f.Title, "2 VMs") {
		t.Fatalf("unexpected finding: %+v", f)
	}
}

func TestAnalyzeCPUModels_SkipsHostModelAndUnlabelledNodes(t *testing.T) {
	nodes := `{"items": [{"metadata": {"name": "n1"}}]}`
	vms := `{"items": [{"metadata": {"namespace": "default", "name": "vm"}, "spec": {"template": {"spec": {"domain": {}}}}}]}`

	// No default model → host-model, nothing to evaluate.
	data := &OverviewData{}
	report := &common.DiagnosticReport{}
	if err := analyzeCPUModels(nodes, vms, "", data, report); err != nil {
		t.Fatal(err)
	}
	if len(data.CPUModels) != 0 || len(report.Findings) != 0 || len(report.Warnings) != 0 {
		t.Fatalf("host-model should not be evaluated: %+v %+v", data.CPUModels, report)
	}

	// Named model but no node has cpu-model labels → warning, not a false critical.
	data = &OverviewData{}
	report = &common.DiagnosticReport{}
	if err := analyzeCPUModels(nodes, vms, "Cascadelake-Server", data, report); err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 0 || len(report.Warnings) != 1 {
		t.Fatalf("expected a warning without findings: %+v", report)
	}
}
