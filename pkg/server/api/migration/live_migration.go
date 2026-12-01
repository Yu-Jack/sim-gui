package migration

import (
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/core"
	"net/http"

	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	"gopkg.in/yaml.v3"
)

type Handler struct {
	*core.Deps
}

func NewHandler(deps *core.Deps) *Handler {
	return &Handler{Deps: deps}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/workspaces/{name}/vm-pods", h.handleGetVMPods)
	mux.HandleFunc("POST /api/workspaces/{name}/live-migration-check", h.handleCheckLiveMigration)
}

type LiveMigrationCheckResult struct {
	PodName                   string                    `json:"podName"`
	NodeSelector              map[string]string         `json:"nodeSelector,omitempty"`
	NodeResults               []NodeCompatibilityResult `json:"nodeResults"`
	NodeToNodeCompatibilities []NodeToNodeCompatibility `json:"nodeToNodeCompatibilities"`
	Error                     string                    `json:"error,omitempty"`
}

type NodeToNodeCompatibility struct {
	SourceNode    string         `json:"sourceNode"`
	TargetNode    string         `json:"targetNode"`
	MissingLabels []MissingLabel `json:"missingLabels"`
}

type NodeCompatibilityResult struct {
	NodeName      string         `json:"nodeName"`
	Matches       bool           `json:"matches"`
	MissingLabels []MissingLabel `json:"missingLabels"`
}

type MissingLabel struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type PodSpec struct {
	Spec struct {
		NodeSelector map[string]string `yaml:"nodeSelector"`
	} `yaml:"spec"`
	Metadata struct {
		Name      string `yaml:"name"`
		Namespace string `yaml:"namespace"`
	} `yaml:"metadata"`
}

type NodeList struct {
	Items []struct {
		Metadata struct {
			Name   string            `yaml:"name"`
			Labels map[string]string `yaml:"labels"`
		} `yaml:"metadata"`
	} `yaml:"items"`
}

func (h *Handler) handleCheckLiveMigration(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		VersionID string `json:"versionID"`
		Namespace string `json:"namespace"`
		PodName   string `json:"podName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.VersionID == "" || req.Namespace == "" || req.PodName == "" {
		http.Error(w, "versionID, namespace and podName are required", http.StatusBadRequest)
		return
	}

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Check if version exists
	if !core.HasVersionInWorkspace(ws, req.VersionID) {
		http.Error(w, "Version not found", http.StatusNotFound)
		return
	}

	result := h.CheckLiveMigration(name, req.VersionID, req.Namespace, req.PodName)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (h *Handler) CheckLiveMigration(workspaceName, versionID, namespace, podName string) LiveMigrationCheckResult {
	if err := utils.ValidateK8sName("namespace", namespace); err != nil {
		return LiveMigrationCheckResult{Error: err.Error()}
	}
	if err := utils.ValidateK8sName("podName", podName); err != nil {
		return LiveMigrationCheckResult{Error: err.Error()}
	}

	exec, err := h.GetExecutor(workspaceName, versionID)
	if err != nil {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to get executor: %v", err),
		}
	}

	// Get pod spec
	podYAML, stderr, err := utils.ExecKubectl(exec, "get", "-n", namespace, "-o", "yaml", "--", "pod", podName)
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

	var pod PodSpec
	if err := yaml.Unmarshal([]byte(podYAML), &pod); err != nil {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to parse pod spec: %v", err),
		}
	}

	// Get all nodes
	nodesYAML, stderr, err := utils.ExecKubectl(exec, "get", "nodes", "-o", "yaml")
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

	var nodeList NodeList
	if err := yaml.Unmarshal([]byte(nodesYAML), &nodeList); err != nil {
		return LiveMigrationCheckResult{
			Error: fmt.Sprintf("Failed to parse nodes: %v", err),
		}
	}

	// Check compatibility for each node
	var nodeResults []NodeCompatibilityResult
	for _, node := range nodeList.Items {
		compatibility := checkNodeCompatibility(pod.Spec.NodeSelector, node.Metadata.Labels)
		nodeResults = append(nodeResults, NodeCompatibilityResult{
			NodeName:      node.Metadata.Name,
			Matches:       compatibility.Matches,
			MissingLabels: compatibility.MissingLabels,
		})
	}

	// Check node-to-node compatibility for *.node.kubevirt.io/* labels
	var nodeToNodeResults []NodeToNodeCompatibility
	for _, sourceNode := range nodeList.Items {
		for _, targetNode := range nodeList.Items {
			if sourceNode.Metadata.Name == targetNode.Metadata.Name {
				continue
			}

			var missing []MissingLabel
			for k, v := range sourceNode.Metadata.Labels {
				if strings.Contains(k, "node.kubevirt.io") {
					if targetVal, ok := targetNode.Metadata.Labels[k]; !ok || targetVal != v {
						missing = append(missing, MissingLabel{Key: k, Value: v})
					}
				}
			}

			if len(missing) > 0 {
				nodeToNodeResults = append(nodeToNodeResults, NodeToNodeCompatibility{
					SourceNode:    sourceNode.Metadata.Name,
					TargetNode:    targetNode.Metadata.Name,
					MissingLabels: missing,
				})
			}
		}
	}

	return LiveMigrationCheckResult{
		PodName:                   pod.Metadata.Name,
		NodeSelector:              pod.Spec.NodeSelector,
		NodeResults:               nodeResults,
		NodeToNodeCompatibilities: nodeToNodeResults,
	}
}

type CompatibilityCheck struct {
	Matches       bool
	MissingLabels []MissingLabel
}

func checkNodeCompatibility(nodeSelector map[string]string, nodeLabels map[string]string) CompatibilityCheck {
	var missingLabels []MissingLabel

	for key, value := range nodeSelector {
		nodeValue, exists := nodeLabels[key]
		if !exists || nodeValue != value {
			missingLabels = append(missingLabels, MissingLabel{
				Key:   key,
				Value: value,
			})
		}
	}

	return CompatibilityCheck{
		Matches:       len(missingLabels) == 0,
		MissingLabels: missingLabels,
	}
}
