package drain

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

func analyzeBlockingPDBs(raw, podsRaw, targetNode string, drainingNodes map[string]bool, data *DrainDiagnosticsData, report *common.DiagnosticReport) error {
	var list policyv1.PodDisruptionBudgetList
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return fmt.Errorf("cannot parse PDB data: %w", err)
	}
	if list.Items == nil {
		return fmt.Errorf("PDB data is not a valid list")
	}

	var pods corev1.PodList
	podsAvailable := json.Unmarshal([]byte(podsRaw), &pods) == nil && pods.Items != nil
	if !podsAvailable {
		incompleteDrainCheck(&data.PDBCheck, "Pod data could not be parsed for PDB matching.")
	}
	relatedCount := 0
	for _, item := range list.Items {
		if item.Status.ObservedGeneration < item.Generation {
			incompleteDrainCheck(&data.PDBCheck, fmt.Sprintf("PDB %s/%s status is not current.", item.Namespace, item.Name))
		}
		if item.Status.DisruptionsAllowed == 0 {
			entry := BlockingPDB{
				Namespace: item.Namespace, Name: item.Name,
				CurrentHealthy: int(item.Status.CurrentHealthy), DesiredHealthy: int(item.Status.DesiredHealthy),
				ExpectedPods: int(item.Status.ExpectedPods), DisruptionsAllowed: int(item.Status.DisruptionsAllowed),
				MatchingNodes: []string{}, TargetNodes: []string{},
			}
			selector, err := metav1.LabelSelectorAsSelector(item.Spec.Selector)
			if err != nil {
				incompleteDrainCheck(&data.PDBCheck, fmt.Sprintf("Invalid selector for PDB %s/%s: %v", item.Namespace, item.Name, err))
			} else if podsAvailable {
				nodes, targets := map[string]bool{}, map[string]bool{}
				for _, pod := range pods.Items {
					if pod.Namespace != item.Namespace || pod.Spec.NodeName == "" || pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed || isDaemonSetPod(pod.OwnerReferences) || !selector.Matches(labels.Set(pod.Labels)) {
						continue
					}
					nodes[pod.Spec.NodeName] = true
					if (targetNode != "" && pod.Spec.NodeName == targetNode) || (targetNode == "" && drainingNodes[pod.Spec.NodeName]) {
						targets[pod.Spec.NodeName] = true
					}
				}
				for node := range nodes {
					entry.MatchingNodes = append(entry.MatchingNodes, node)
				}
				for node := range targets {
					entry.TargetNodes = append(entry.TargetNodes, node)
				}
				sort.Strings(entry.MatchingNodes)
				sort.Strings(entry.TargetNodes)
				if len(entry.TargetNodes) > 0 {
					relatedCount++
				}
			}
			data.BlockingPDBs = append(data.BlockingPDBs, entry)
		}
	}

	sort.Slice(data.BlockingPDBs, func(i, j int) bool {
		if data.BlockingPDBs[i].Namespace != data.BlockingPDBs[j].Namespace {
			return data.BlockingPDBs[i].Namespace < data.BlockingPDBs[j].Namespace
		}
		return data.BlockingPDBs[i].Name < data.BlockingPDBs[j].Name
	})

	data.Summary.BlockingPDBs = len(data.BlockingPDBs)
	if len(data.BlockingPDBs) > 0 {
		severity := common.SeverityInfo
		if relatedCount > 0 {
			severity = common.SeverityWarning
		}
		report.Findings = append(report.Findings, common.Finding{
			Severity:   severity,
			Category:   "drain",
			Resource:   fmt.Sprintf("pdb (%d with 0 disruptions allowed)", len(data.BlockingPDBs)),
			Title:      fmt.Sprintf("%d PodDisruptionBudgets allow 0 disruptions", len(data.BlockingPDBs)),
			Message:    fmt.Sprintf("%d have matching pods on selected or cordoned/draining nodes. A matching PDB indicates potential eviction impact, not a confirmed blocker.", relatedCount),
			Suggestion: "Inspect matching pods and eviction events; verify workload availability before changing a PDB.",
		})
	}
	return nil
}

func analyzeStuckMigrations(raw, targetNode string, data *DrainDiagnosticsData, report *common.DiagnosticReport) {
	var list struct {
		Items []struct {
			Metadata struct {
				Namespace   string            `json:"namespace"`
				Name        string            `json:"name"`
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
			Spec struct {
				VMIName string `json:"vmiName"`
			} `json:"spec"`
			Status struct {
				Phase          string `json:"phase"`
				MigrationState struct {
					SourceNode string `json:"sourceNode"`
					TargetNode string `json:"targetNode"`
				} `json:"migrationState"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return
	}

	for _, item := range list.Items {
		phase := item.Status.Phase
		if phase == "Succeeded" || phase == "Failed" || phase == "" {
			continue
		}
		sourceNode := item.Status.MigrationState.SourceNode
		evacuationNode := item.Metadata.Annotations["kubevirt.io/evacuationMigration"]
		if targetNode != "" && sourceNode != targetNode && item.Status.MigrationState.TargetNode != targetNode && evacuationNode != targetNode {
			continue
		}
		if sourceNode == "" {
			sourceNode = evacuationNode
		}
		data.StuckMigrations = append(data.StuckMigrations, StuckMigrationInfo{
			Namespace:  item.Metadata.Namespace,
			Name:       item.Metadata.Name,
			VMIName:    item.Spec.VMIName,
			Phase:      phase,
			SourceNode: sourceNode,
			TargetNode: item.Status.MigrationState.TargetNode,
		})
	}

	data.Summary.StuckMigrations = len(data.StuckMigrations)
	if len(data.StuckMigrations) > 0 {
		ex := data.StuckMigrations[0]
		hint := "Use the Live Migration tab to check target pod nodeSelector / CPU feature compatibility."
		if data.KubeVirtCPUModel == "" {
			hint += " Note: KubeVirt spec.configuration.cpuModel is not set (heterogeneous CPU clusters should set a common cpuModel)."
		}
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "drain",
			Resource:   fmt.Sprintf("vmim/%s/%s", ex.Namespace, ex.Name),
			Title:      fmt.Sprintf("%d active/in-progress VM migrations detected", len(data.StuckMigrations)),
			Message:    fmt.Sprintf("Example: %s/%s for VM %s is in phase %s.", ex.Namespace, ex.Name, ex.VMIName, ex.Phase),
			Suggestion: hint,
		})
	}
}
