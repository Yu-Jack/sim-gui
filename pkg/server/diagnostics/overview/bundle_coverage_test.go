package overview

import (
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func TestAnalyzeUncollectedNamespaces_RaisesNamespacesWithData(t *testing.T) {
	ctx := &common.BundleContext{
		VersionType:           "support-bundle",
		CollectedNamespaces:   []string{"default", "harvester-system", "longhorn-system"},
		UncollectedNamespaces: []string{"empty-ns", "team-a", "mentioned"},
		Metadata:              &common.BundleMetadata{IssueDescription: "VMs in namespace Mentioned lost disks; see team-a-2"},
	}
	pvs := `{"items": [
		{"spec": {"claimRef": {"namespace": "team-a", "name": "disk-a"}}},
		{"spec": {"claimRef": {"namespace": "default", "name": "collected-disk"}}},
		{"spec": {"claimRef": {"namespace": "orphan-ns", "name": "disk-x"}}},
		{"spec": {}}
	]}`
	vols := `{"items": [
		{"status": {"kubernetesStatus": {"namespace": "team-a", "pvcName": "disk-a"}}},
		{"status": {"kubernetesStatus": {"namespace": "team-a", "pvcName": "disk-b"}}}
	]}`

	data := &OverviewData{}
	report := &common.DiagnosticReport{}
	if err := analyzeUncollectedNamespaces(ctx, pvs, vols, data, report); err != nil {
		t.Fatalf("analyzeUncollectedNamespaces failed: %v", err)
	}

	got := map[string]UncollectedNamespaceImpact{}
	for _, i := range data.UncollectedNamespaces {
		got[i.Namespace] = i
	}
	if len(got["team-a"].PVCs) != 2 {
		t.Fatalf("team-a should have 2 unique PVCs: %+v", got["team-a"])
	}
	if _, ok := got["orphan-ns"]; !ok {
		t.Fatalf("namespace referenced only by a PV should be reported: %+v", data.UncollectedNamespaces)
	}
	if !got["mentioned"].MentionedInIssue || got["team-a"].MentionedInIssue {
		t.Fatalf("issue mention must match whole namespace tokens only: %+v", data.UncollectedNamespaces)
	}
	if _, ok := got["default"]; ok {
		t.Fatalf("collected namespaces must not be reported")
	}

	var warnings []string
	var info *common.Finding
	for i, f := range report.Findings {
		switch f.Severity {
		case common.SeverityWarning:
			warnings = append(warnings, f.Resource)
		case common.SeverityInfo:
			info = &report.Findings[i]
		}
	}
	if strings.Join(warnings, ",") != "namespace/mentioned,namespace/orphan-ns,namespace/team-a" {
		t.Fatalf("unexpected warning findings: %v", warnings)
	}
	if info == nil || info.Message != "Uncollected: empty-ns" {
		t.Fatalf("namespaces without data should stay in one info finding: %+v", info)
	}
}

func TestAnalyzeUncollectedNamespaces_SkipsRuntime(t *testing.T) {
	data := &OverviewData{}
	report := &common.DiagnosticReport{}
	ctx := &common.BundleContext{VersionType: "runtime", CollectedNamespaces: []string{"default"}}
	if err := analyzeUncollectedNamespaces(ctx, `{"items": [{"spec": {"claimRef": {"namespace": "x", "name": "y"}}}]}`, "", data, report); err != nil {
		t.Fatal(err)
	}
	if len(data.UncollectedNamespaces) != 0 || len(report.Findings) != 0 {
		t.Fatalf("runtime versions have no bundle coverage: %+v", report.Findings)
	}
}
