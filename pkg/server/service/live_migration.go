package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	corev1 "k8s.io/api/core/v1"
)

type LiveMigrationCheckResult struct {
	PodName      string                    `json:"podName"`
	NodeSelector map[string]string         `json:"nodeSelector,omitempty"`
	NodeAffinity *corev1.NodeSelector      `json:"nodeAffinity,omitempty"`
	NodeResults  []NodeCompatibilityResult `json:"nodeResults"`
	// BlockingOnAllNodes lists constraints no node satisfies; empty when at least one node fits.
	BlockingOnAllNodes        []common.SchedulingMismatch `json:"blockingOnAllNodes,omitempty"`
	NodeToNodeCompatibilities []NodeToNodeCompatibility   `json:"nodeToNodeCompatibilities"`
	Error                     string                      `json:"error,omitempty"`
}

type NodeToNodeCompatibility struct {
	SourceNode    string         `json:"sourceNode"`
	TargetNode    string         `json:"targetNode"`
	MissingLabels []MissingLabel `json:"missingLabels"`
}

// NodeCompatibilityResult reports whether the pod's hard scheduling constraints
// (nodeSelector, required node affinity, taints, cordon) fit a node.
type NodeCompatibilityResult = common.NodeSchedulingResult

type MissingLabel struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func (s *Service) CheckLiveMigration(ctx context.Context, workspaceName, versionID, namespace, podName string) LiveMigrationCheckResult {
	if err := utils.ValidateK8sName("namespace", namespace); err != nil {
		return LiveMigrationCheckResult{Error: err.Error()}
	}
	if err := utils.ValidateK8sName("podName", podName); err != nil {
		return LiveMigrationCheckResult{Error: err.Error()}
	}

	exec, err := s.GetExecutorContext(ctx, workspaceName, versionID)
	if err != nil {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to get executor: %v", err),
		}
	}

	// Get pod spec
	podJSON, stderr, err := utils.ExecKubectl(exec, "get", "-n", namespace, "-o", "json", "--", "pod", podName)
	if err != nil {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to get pod: %v", err),
		}
	}

	if stderr != "" {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Pod not found: %s", stderr),
		}
	}

	var pod corev1.Pod
	if err := json.Unmarshal([]byte(podJSON), &pod); err != nil {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to parse pod spec: %v", err),
		}
	}

	// Get all nodes
	nodesJSON, stderr, err := utils.ExecKubectl(exec, "get", "nodes", "-o", "json")
	if err != nil {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to get nodes: %v", err),
		}
	}

	if stderr != "" {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to list nodes: %s", stderr),
		}
	}

	nodes, err := common.ParseSchedulingNodes(nodesJSON)
	if err != nil {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to parse nodes: %v", err),
		}
	}

	nodeResults := common.EvaluatePodScheduling(pod.Spec, nodes)

	// Check node-to-node compatibility for *.node.kubevirt.io/* labels
	var nodeToNodeResults []NodeToNodeCompatibility
	for _, sourceNode := range nodes {
		for _, targetNode := range nodes {
			if sourceNode.Name == targetNode.Name {
				continue
			}

			var missing []MissingLabel
			for k, v := range sourceNode.Labels {
				if strings.Contains(k, "node.kubevirt.io") {
					if targetVal, ok := targetNode.Labels[k]; !ok || targetVal != v {
						missing = append(missing, MissingLabel{Key: k, Value: v})
					}
				}
			}

			if len(missing) > 0 {
				sort.Slice(missing, func(i, j int) bool { return missing[i].Key < missing[j].Key })
				nodeToNodeResults = append(nodeToNodeResults, NodeToNodeCompatibility{
					SourceNode:    sourceNode.Name,
					TargetNode:    targetNode.Name,
					MissingLabels: missing,
				})
			}
		}
	}

	return LiveMigrationCheckResult{
		PodName:                   pod.Name,
		NodeSelector:              pod.Spec.NodeSelector,
		NodeAffinity:              requiredNodeAffinity(pod.Spec.Affinity),
		NodeResults:               nodeResults,
		BlockingOnAllNodes:        common.MismatchesOnAllNodes(nodeResults),
		NodeToNodeCompatibilities: nodeToNodeResults,
	}
}

// requiredNodeAffinity returns the pod's required node affinity terms, or nil when absent.
func requiredNodeAffinity(affinity *corev1.Affinity) *corev1.NodeSelector {
	if affinity == nil || affinity.NodeAffinity == nil {
		return nil
	}
	return affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution
}
