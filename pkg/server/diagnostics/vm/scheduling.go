package vm

import (
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	corev1 "k8s.io/api/core/v1"
)

// analyzePendingPodScheduling evaluates each unscheduled Pending pod against all nodes and
// reports the hard constraints (nodeSelector, node affinity, taints, cordon) that block it.
func analyzePendingPodScheduling(exec executor.Executor, pendingSpecs map[string]corev1.PodSpec, data *VMInspectorData, report *common.DiagnosticReport) error {
	stdout, stderr, err := utils.ExecKubectl(exec, "get", "nodes", "-o", "json")
	if err != nil {
		return fmt.Errorf("get nodes: %s", common.FormatKubectlErr(err, stderr))
	}
	nodes, err := common.ParseSchedulingNodes(stdout)
	if err != nil {
		return fmt.Errorf("parse nodes: %w", err)
	}

	// data.Pods is already sorted newest first; keep that order.
	for _, p := range data.Pods {
		spec, ok := pendingSpecs[p.Name]
		if !ok {
			continue
		}
		results := common.EvaluatePodScheduling(spec, nodes)
		sched := VMPodScheduling{
			PodName:            p.Name,
			Nodes:              results,
			BlockingOnAllNodes: common.MismatchesOnAllNodes(results),
		}
		data.Scheduling = append(data.Scheduling, sched)
		report.Findings = append(report.Findings, schedulingFinding(data.VM.Namespace, sched))
	}
	return nil
}

func schedulingFinding(namespace string, sched VMPodScheduling) common.Finding {
	fits := 0
	for _, n := range sched.Nodes {
		if n.Fits {
			fits++
		}
	}
	resource := fmt.Sprintf("pod/%s/%s", namespace, sched.PodName)

	if fits > 0 {
		return common.Finding{
			Severity:   common.SeverityInfo,
			Category:   "scheduling",
			Resource:   resource,
			Title:      fmt.Sprintf("Pending virt-launcher pod satisfies node constraints on %d/%d nodes", fits, len(sched.Nodes)),
			Message:    "nodeSelector, required node affinity, taints, and cordon state allow at least one node, so the pod is likely blocked by resources, volumes, or a PVC that is not yet bound.",
			Suggestion: "Check FailedScheduling events, node allocatable CPU/memory, and the PVC/Longhorn volume state below.",
		}
	}

	msg := "Each node fails a different constraint; see the Scheduling table."
	if len(sched.BlockingOnAllNodes) > 0 {
		reasons := make([]string, 0, len(sched.BlockingOnAllNodes))
		for _, m := range sched.BlockingOnAllNodes {
			reasons = append(reasons, m.String())
		}
		msg = "Blocking on every node: " + strings.Join(reasons, "; ")
	}
	return common.Finding{
		Severity:   common.SeverityCritical,
		Category:   "scheduling",
		Resource:   resource,
		Title:      fmt.Sprintf("virt-launcher pod fits 0/%d nodes", len(sched.Nodes)),
		Message:    msg,
		Suggestion: "Compare the required labels with node labels; cpu-model.node.kubevirt.io/* labels come from the KubeVirt cpuModel and node CPU features.",
	}
}
