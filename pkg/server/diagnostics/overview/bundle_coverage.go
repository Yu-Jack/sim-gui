package overview

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

const maxUncollectedPVCNames = 10

// analyzeUncollectedNamespaces reports namespaces missing from the support
// bundle. Namespaces that still hold data (PVCs referenced by cluster-scoped
// PVs or Longhorn volumes) or that the bundle issue description mentions are
// raised to warning, because the resources most relevant to the issue are
// likely missing. The rest stay a single info finding.
//
// Namespaces referenced only by PVs/volumes are included even when the
// Namespace object itself was not collected.
func analyzeUncollectedNamespaces(ctx *common.BundleContext, pvRaw, volumesRaw string, data *OverviewData, report *common.DiagnosticReport) error {
	if ctx == nil || ctx.VersionType == "runtime" || len(ctx.CollectedNamespaces) == 0 {
		return nil
	}
	collected := map[string]bool{}
	for _, ns := range ctx.CollectedNamespaces {
		collected[ns] = true
	}

	impacts := map[string]*UncollectedNamespaceImpact{}
	get := func(ns string) *UncollectedNamespaceImpact {
		if i, ok := impacts[ns]; ok {
			return i
		}
		i := &UncollectedNamespaceImpact{Namespace: ns, PVCs: []string{}}
		impacts[ns] = i
		return i
	}
	for _, ns := range ctx.UncollectedNamespaces {
		get(ns)
	}

	pvcs := map[string]map[string]bool{}
	addPVC := func(ns, name string) {
		if ns == "" || name == "" || collected[ns] {
			return
		}
		get(ns)
		if pvcs[ns] == nil {
			pvcs[ns] = map[string]bool{}
		}
		pvcs[ns][name] = true
	}

	var errs []string
	if strings.TrimSpace(pvRaw) != "" {
		var pvs common.KubeList[struct {
			Spec struct {
				ClaimRef *struct {
					Namespace string `json:"namespace"`
					Name      string `json:"name"`
				} `json:"claimRef"`
			} `json:"spec"`
		}]
		if err := json.Unmarshal([]byte(pvRaw), &pvs); err != nil {
			errs = append(errs, fmt.Sprintf("persistentvolumes: %v", err))
		}
		for _, pv := range pvs.Items {
			if pv.Spec.ClaimRef != nil {
				addPVC(pv.Spec.ClaimRef.Namespace, pv.Spec.ClaimRef.Name)
			}
		}
	}
	if strings.TrimSpace(volumesRaw) != "" {
		var vols common.KubeList[struct {
			Status struct {
				KubernetesStatus struct {
					Namespace string `json:"namespace"`
					PVCName   string `json:"pvcName"`
				} `json:"kubernetesStatus"`
			} `json:"status"`
		}]
		if err := json.Unmarshal([]byte(volumesRaw), &vols); err != nil {
			errs = append(errs, fmt.Sprintf("longhorn volumes: %v", err))
		}
		for _, v := range vols.Items {
			addPVC(v.Status.KubernetesStatus.Namespace, v.Status.KubernetesStatus.PVCName)
		}
	}

	issueText := ""
	if ctx.Metadata != nil {
		issueText = strings.ToLower(ctx.Metadata.IssueDescription)
	}

	list := make([]UncollectedNamespaceImpact, 0, len(impacts))
	for ns, i := range impacts {
		for name := range pvcs[ns] {
			i.PVCs = append(i.PVCs, name)
		}
		sort.Strings(i.PVCs)
		i.MentionedInIssue = mentionsNamespace(issueText, ns)
		list = append(list, *i)
	}
	sort.Slice(list, func(a, b int) bool {
		ia, ib := list[a].important(), list[b].important()
		if ia != ib {
			return ia
		}
		return list[a].Namespace < list[b].Namespace
	})
	data.UncollectedNamespaces = list

	var important, others []string
	for _, i := range list {
		if !i.important() {
			others = append(others, i.Namespace)
			continue
		}
		important = append(important, i.Namespace)
		report.Findings = append(report.Findings, uncollectedNamespaceFinding(i))
	}
	if len(others) > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityInfo,
			Category:   "bundle",
			Resource:   fmt.Sprintf("namespaces (%d not collected)", len(others)),
			Title:      fmt.Sprintf("%d cluster namespaces without PVCs were not collected in this support bundle", len(others)),
			Message:    "Uncollected: " + strings.Join(others, ", "),
			Suggestion: "Namespaced resources (Pods, VMs, PVCs, NADs, Events) in uncollected namespaces are not present in this bundle.",
		})
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func (i UncollectedNamespaceImpact) important() bool {
	return len(i.PVCs) > 0 || i.MentionedInIssue
}

func uncollectedNamespaceFinding(i UncollectedNamespaceImpact) common.Finding {
	var reasons []string
	if len(i.PVCs) > 0 {
		names := i.PVCs
		more := ""
		if len(names) > maxUncollectedPVCNames {
			more = fmt.Sprintf(" (+%d more)", len(names)-maxUncollectedPVCNames)
			names = names[:maxUncollectedPVCNames]
		}
		reasons = append(reasons, fmt.Sprintf("%d PVCs are bound to cluster PVs / Longhorn volumes: %s%s", len(i.PVCs), strings.Join(names, ", "), more))
	}
	if i.MentionedInIssue {
		reasons = append(reasons, "the bundle issue description mentions this namespace")
	}
	return common.Finding{
		Severity: common.SeverityWarning,
		Category: "bundle",
		Resource: "namespace/" + i.Namespace,
		Title:    fmt.Sprintf("Namespace %s holds workload data but was not collected in this support bundle", i.Namespace),
		Message:  strings.Join(reasons, "; ") + ". Its VMs, Pods, PVCs and Events are missing from the bundle.",
		Suggestion: "Ask for a new support bundle that includes namespace " + i.Namespace +
			" (Harvester support-bundle-namespaces setting or the namespace selection when generating the bundle). Until then, only cluster-scoped data (PVs, Longhorn volumes, nodes) is available for it.",
	}
}

// mentionsNamespace reports whether text contains ns as a whole token, so
// "team" does not match inside "team-a-2".
func mentionsNamespace(text, ns string) bool {
	if text == "" || ns == "" {
		return false
	}
	re := regexp.MustCompile(`(^|[^a-z0-9-])` + regexp.QuoteMeta(strings.ToLower(ns)) + `($|[^a-z0-9-])`)
	return re.MatchString(text)
}
