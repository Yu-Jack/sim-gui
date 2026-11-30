package diagnostics

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type DrainNodeStatus struct {
	Name           string `json:"name"`
	Ready          bool   `json:"ready"`
	Unschedulable  bool   `json:"unschedulable"`
	DrainRequested bool   `json:"drainRequested"`
	DrainForced    bool   `json:"drainForced"`
	MaintainStatus string `json:"maintainStatus,omitempty"`
	ActivePods     int    `json:"activePods"`
}

type DrainBlockingPod struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	NodeName  string `json:"nodeName"`
	OwnerKind string `json:"ownerKind,omitempty"`
	Phase     string `json:"phase"`
}

type LastReplicaBlocker struct {
	NodeName       string `json:"nodeName"`
	VMNamespace    string `json:"vmNamespace"`
	VMName         string `json:"vmName"`
	PVCName        string `json:"pvcName"`
	LonghornVolume string `json:"longhornVolume"`
	HealthyCount   int    `json:"healthyCount"`
}

type BlockingPDB struct {
	Namespace          string `json:"namespace"`
	Name               string `json:"name"`
	CurrentHealthy     int    `json:"currentHealthy"`
	DesiredHealthy     int    `json:"desiredHealthy"`
	ExpectedPods       int    `json:"expectedPods"`
	DisruptionsAllowed int    `json:"disruptionsAllowed"`
}

type StuckMigrationInfo struct {
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	VMIName    string `json:"vmiName"`
	Phase      string `json:"phase"`
	SourceNode string `json:"sourceNode,omitempty"`
	TargetNode string `json:"targetNode,omitempty"`
}

type DrainSummary struct {
	NodesDrainingOrCordoned int `json:"nodesDrainingOrCordoned"`
	LastReplicaBlockers     int `json:"lastReplicaBlockers"`
	BlockingPDBs            int `json:"blockingPDBs"`
	StuckMigrations         int `json:"stuckMigrations"`
	UnevictedPods           int `json:"unevictedPods"`
}

type DrainDiagnosticsData struct {
	TargetNode          string               `json:"targetNode,omitempty"`
	KubeVirtCPUModel    string               `json:"kubeVirtCPUModel,omitempty"`
	Summary             DrainSummary         `json:"summary"`
	Nodes               []DrainNodeStatus    `json:"nodes"`
	LastReplicaBlockers []LastReplicaBlocker `json:"lastReplicaBlockers"`
	BlockingPDBs        []BlockingPDB        `json:"blockingPDBs"`
	StuckMigrations     []StuckMigrationInfo `json:"stuckMigrations"`
	UnevictedPods       []DrainBlockingPod   `json:"unevictedPods"`
}

// RunDrainDiagnostics identifies Maintenance Mode and Node Drain blockers:
// cordoned/draining nodes, Last Healthy Replica VM blockers, zero-disruption PDBs,
// stuck VMIMs, and un-evicted non-DaemonSet pods.
func RunDrainDiagnostics(exec executor.Executor, version model.Version, workspaceName, targetNode string) (*DiagnosticReport, error) {
	report := newReport("drain", workspaceName, version)

	data := &DrainDiagnosticsData{
		TargetNode:          targetNode,
		Nodes:               []DrainNodeStatus{},
		LastReplicaBlockers: []LastReplicaBlocker{},
		BlockingPDBs:        []BlockingPDB{},
		StuckMigrations:     []StuckMigrationInfo{},
		UnevictedPods:       []DrainBlockingPod{},
	}

	var (
		nodesRes    kubectlResult
		podsRes     kubectlResult
		vmisRes     kubectlResult
		vmimsRes    kubectlResult
		pvcsRes     kubectlResult
		replicasRes kubectlResult
		pdbsRes     kubectlResult
		kvRes       kubectlResult
	)

	batch := newKubectlBatch(exec)
	batch.Run(&nodesRes, "get", "nodes", "-o", "json")
	batch.Run(&podsRes, "get", "pods", "-A", "-o", "json")
	batch.Run(&vmisRes, "get", "virtualmachineinstances.kubevirt.io", "-A", "-o", "json")
	batch.Run(&vmimsRes, "get", "virtualmachineinstancemigrations.kubevirt.io", "-A", "-o", "json")
	batch.Run(&pvcsRes, "get", "pvc", "-A", "-o", "json")
	batch.Run(&replicasRes, "get", "replicas.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&pdbsRes, "get", "pdb", "-A", "-o", "json")
	batch.Run(&kvRes, "get", "kubevirt.kubevirt.io", "kubevirt", "-n", "harvester-system", "-o", "json")
	batch.Wait()

	if nodesRes.err != nil && strings.TrimSpace(nodesRes.stdout) == "" {
		return nil, fmt.Errorf("failed to query cluster nodes (is the simulator running?): %s", formatKubectlErr(nodesRes.err, nodesRes.stderr))
	}

	if kvRes.err == nil && strings.TrimSpace(kvRes.stdout) != "" {
		if kv := parseKubeVirtConfig(kvRes.stdout); kv != nil {
			data.KubeVirtCPUModel = kv.CPUModel
		}
	}

	// 1. Parse Nodes & find target/draining nodes
	drainingNodes := map[string]bool{}
	analyzeDrainNodes(nodesRes.stdout, targetNode, data, report, drainingNodes)

	// 2. Un-evicted non-DaemonSet pods on draining/target nodes
	if podsRes.err != nil && strings.TrimSpace(podsRes.stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %s", formatKubectlErr(podsRes.err, podsRes.stderr)))
	} else if strings.TrimSpace(podsRes.stdout) != "" {
		analyzeDrainPods(podsRes.stdout, targetNode, drainingNodes, data)
	}

	// 3. Last Healthy Replica check (VMI -> PVC -> PV -> Longhorn Replicas)
	if vmisRes.err != nil && strings.TrimSpace(vmisRes.stdout) == "" && !isMissingResourceErr(vmisRes.stderr, vmisRes.err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vmis: %s", formatKubectlErr(vmisRes.err, vmisRes.stderr)))
	}
	if replicasRes.err != nil && strings.TrimSpace(replicasRes.stdout) == "" && !isMissingResourceErr(replicasRes.stderr, replicasRes.err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("replicas: %s", formatKubectlErr(replicasRes.err, replicasRes.stderr)))
	}
	if vmisRes.err == nil && strings.TrimSpace(vmisRes.stdout) != "" &&
		replicasRes.err == nil && strings.TrimSpace(replicasRes.stdout) != "" {
		analyzeLastHealthyReplicas(vmisRes.stdout, pvcsRes.stdout, replicasRes.stdout, targetNode, drainingNodes, data, report)
	}

	// 4. Blocking PDBs (disruptionsAllowed == 0)
	if pdbsRes.err != nil && strings.TrimSpace(pdbsRes.stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pdbs: %s", formatKubectlErr(pdbsRes.err, pdbsRes.stderr)))
	} else if strings.TrimSpace(pdbsRes.stdout) != "" {
		analyzeBlockingPDBs(pdbsRes.stdout, data, report)
	}

	// 5. Stuck VM Migrations
	if vmimsRes.err != nil && strings.TrimSpace(vmimsRes.stdout) == "" && !isMissingResourceErr(vmimsRes.stderr, vmimsRes.err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vmims: %s", formatKubectlErr(vmimsRes.err, vmimsRes.stderr)))
	} else if vmimsRes.err == nil && strings.TrimSpace(vmimsRes.stdout) != "" {
		analyzeStuckMigrations(vmimsRes.stdout, targetNode, data, report)
	}

	finalizeReport(report, data, fmt.Sprintf(
		"%d cordoned/draining nodes, %d last-healthy-replica blockers, %d zero-disruption PDBs, %d active/stuck migrations, %d un-evicted pods.",
		data.Summary.NodesDrainingOrCordoned, data.Summary.LastReplicaBlockers,
		data.Summary.BlockingPDBs, data.Summary.StuckMigrations, data.Summary.UnevictedPods,
	))

	return report, nil
}

func analyzeDrainNodes(raw, targetNode string, data *DrainDiagnosticsData, report *DiagnosticReport, drainingNodes map[string]bool) {
	var list struct {
		Items []struct {
			Metadata struct {
				Name        string            `json:"name"`
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
			Spec struct {
				Unschedulable bool `json:"unschedulable"`
			} `json:"spec"`
			Status struct {
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return
	}

	for _, item := range list.Items {
		if targetNode != "" && item.Metadata.Name != targetNode {
			continue
		}
		ready := false
		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				ready = c.Status == "True"
			}
		}
		drainReq := strings.EqualFold(item.Metadata.Annotations["harvesterhci.io/drain-requested"], "true")
		drainForced := strings.EqualFold(item.Metadata.Annotations["harvesterhci.io/drain-forced"], "true")
		maintStatus := item.Metadata.Annotations["harvesterhci.io/maintain-status"]

		ns := DrainNodeStatus{
			Name:           item.Metadata.Name,
			Ready:          ready,
			Unschedulable:  item.Spec.Unschedulable,
			DrainRequested: drainReq,
			DrainForced:    drainForced,
			MaintainStatus: maintStatus,
		}
		data.Nodes = append(data.Nodes, ns)

		if ns.Unschedulable || ns.DrainRequested || ns.MaintainStatus != "" {
			drainingNodes[ns.Name] = true
			data.Summary.NodesDrainingOrCordoned++
			if ns.DrainRequested || (ns.MaintainStatus != "" && !strings.EqualFold(ns.MaintainStatus, "completed")) {
				report.Findings = append(report.Findings, Finding{
					Severity:   SeverityWarning,
					Category:   "drain",
					Resource:   "node/" + ns.Name,
					Title:      fmt.Sprintf("Node %s is cordoned/draining (%s)", ns.Name, defaultString(ns.MaintainStatus, "unschedulable")),
					Message:    fmt.Sprintf("unschedulable=%v, drain-requested=%v, drain-forced=%v", ns.Unschedulable, ns.DrainRequested, ns.DrainForced),
					Suggestion: "Check Last Healthy Replica blockers, zero-disruption PDBs, and stuck VM migrations below.",
				})
			}
		}
	}

	sort.Slice(data.Nodes, func(i, j int) bool { return data.Nodes[i].Name < data.Nodes[j].Name })
}

func analyzeDrainPods(raw, targetNode string, drainingNodes map[string]bool, data *DrainDiagnosticsData) {
	var list struct {
		Items []struct {
			Metadata struct {
				Name            string `json:"name"`
				Namespace       string `json:"namespace"`
				OwnerReferences []struct {
					Kind string `json:"kind"`
				} `json:"ownerReferences"`
			} `json:"metadata"`
			Spec struct {
				NodeName string `json:"nodeName"`
			} `json:"spec"`
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return
	}

	nodePodCounts := map[string]int{}
	for _, item := range list.Items {
		if item.Status.Phase == "Succeeded" || item.Status.Phase == "Failed" || item.Spec.NodeName == "" {
			continue
		}
		if targetNode != "" && item.Spec.NodeName != targetNode {
			continue
		}
		if targetNode == "" && !drainingNodes[item.Spec.NodeName] {
			continue
		}
		ownerKind := ""
		isDaemonSet := false
		for _, ref := range item.Metadata.OwnerReferences {
			ownerKind = ref.Kind
			if ref.Kind == "DaemonSet" {
				isDaemonSet = true
				break
			}
		}
		if isDaemonSet {
			continue
		}
		nodePodCounts[item.Spec.NodeName]++
		data.UnevictedPods = append(data.UnevictedPods, DrainBlockingPod{
			Namespace: item.Metadata.Namespace,
			Name:      item.Metadata.Name,
			NodeName:  item.Spec.NodeName,
			OwnerKind: ownerKind,
			Phase:     item.Status.Phase,
		})
	}

	for i := range data.Nodes {
		data.Nodes[i].ActivePods = nodePodCounts[data.Nodes[i].Name]
	}
	data.Summary.UnevictedPods = len(data.UnevictedPods)
	sort.Slice(data.UnevictedPods, func(i, j int) bool {
		if data.UnevictedPods[i].NodeName != data.UnevictedPods[j].NodeName {
			return data.UnevictedPods[i].NodeName < data.UnevictedPods[j].NodeName
		}
		return data.UnevictedPods[i].Name < data.UnevictedPods[j].Name
	})
}

func analyzeLastHealthyReplicas(
	vmisRaw, pvcsRaw, replicasRaw, targetNode string,
	drainingNodes map[string]bool,
	data *DrainDiagnosticsData,
	report *DiagnosticReport,
) {
	// Map ns/pvcName -> pvName
	pvcToPV := map[string]string{}
	if strings.TrimSpace(pvcsRaw) != "" {
		var pvcList struct {
			Items []struct {
				Metadata struct {
					Namespace string `json:"namespace"`
					Name      string `json:"name"`
				} `json:"metadata"`
				Spec struct {
					VolumeName string `json:"volumeName"`
				} `json:"spec"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(pvcsRaw), &pvcList); err == nil {
			for _, p := range pvcList.Items {
				if p.Spec.VolumeName != "" {
					pvcToPV[fmt.Sprintf("%s/%s", p.Metadata.Namespace, p.Metadata.Name)] = p.Spec.VolumeName
				}
			}
		}
	}

	// Map longhorn volumeName -> nodes hosting healthy running replicas
	volHealthyNodes := map[string][]string{}
	var repList struct {
		Items []struct {
			Spec struct {
				VolumeName string `json:"volumeName"`
				NodeID     string `json:"nodeID"`
				FailedAt   string `json:"failedAt"`
			} `json:"spec"`
			Status struct {
				CurrentState string `json:"currentState"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(replicasRaw), &repList); err != nil {
		return
	}
	for _, r := range repList.Items {
		if strings.EqualFold(r.Status.CurrentState, "running") && r.Spec.FailedAt == "" && r.Spec.NodeID != "" {
			volHealthyNodes[r.Spec.VolumeName] = append(volHealthyNodes[r.Spec.VolumeName], r.Spec.NodeID)
		}
	}

	// Inspect running VMIs
	var vmiList struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Volumes []rawVMVolumeSpec `json:"volumes"`
			} `json:"spec"`
			Status struct {
				NodeName string `json:"nodeName"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(vmisRaw), &vmiList); err != nil {
		return
	}

	for _, vmi := range vmiList.Items {
		node := vmi.Status.NodeName
		if node == "" {
			continue
		}
		if targetNode != "" && node != targetNode {
			continue
		}
		for _, vs := range vmi.Spec.Volumes {
			pvcName := ""
			if vs.PersistentVolumeClaim != nil {
				pvcName = vs.PersistentVolumeClaim.ClaimName
			} else if vs.DataVolume != nil {
				pvcName = vs.DataVolume.Name
			}
			if pvcName == "" {
				continue
			}
			pvName := pvcToPV[fmt.Sprintf("%s/%s", vmi.Metadata.Namespace, pvcName)]
			if pvName == "" {
				continue
			}
			healthyNodes := volHealthyNodes[pvName]
			if len(healthyNodes) == 1 && healthyNodes[0] == node {
				blocker := LastReplicaBlocker{
					NodeName:       node,
					VMNamespace:    vmi.Metadata.Namespace,
					VMName:         vmi.Metadata.Name,
					PVCName:        pvcName,
					LonghornVolume: pvName,
					HealthyCount:   1,
				}
				data.LastReplicaBlockers = append(data.LastReplicaBlockers, blocker)
				sev := SeverityWarning
				if drainingNodes[node] || targetNode == node {
					sev = SeverityCritical
				}
				report.Findings = append(report.Findings, Finding{
					Severity:   sev,
					Category:   "drain",
					Resource:   fmt.Sprintf("vm/%s/%s", blocker.VMNamespace, blocker.VMName),
					Title:      fmt.Sprintf("Last healthy Longhorn replica on node %s blocks drain", node),
					Message:    fmt.Sprintf("VM %s/%s PVC %s (volume %s) has only 1 healthy replica, located on %s.", blocker.VMNamespace, blocker.VMName, pvcName, pvName, node),
					Suggestion: "Wait for Longhorn to rebuild replicas on another node or check Storage Diagnostics for disk/scheduling blocks.",
				})
			}
		}
	}

	data.Summary.LastReplicaBlockers = len(data.LastReplicaBlockers)
}

func analyzeBlockingPDBs(raw string, data *DrainDiagnosticsData, report *DiagnosticReport) {
	var list struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"metadata"`
			Status struct {
				CurrentHealthy     int `json:"currentHealthy"`
				DesiredHealthy     int `json:"desiredHealthy"`
				ExpectedPods       int `json:"expectedPods"`
				DisruptionsAllowed int `json:"disruptionsAllowed"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return
	}

	for _, item := range list.Items {
		if item.Status.ExpectedPods > 0 && item.Status.DisruptionsAllowed == 0 {
			data.BlockingPDBs = append(data.BlockingPDBs, BlockingPDB{
				Namespace:          item.Metadata.Namespace,
				Name:               item.Metadata.Name,
				CurrentHealthy:     item.Status.CurrentHealthy,
				DesiredHealthy:     item.Status.DesiredHealthy,
				ExpectedPods:       item.Status.ExpectedPods,
				DisruptionsAllowed: item.Status.DisruptionsAllowed,
			})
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
		ex := data.BlockingPDBs[0]
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityWarning,
			Category:   "drain",
			Resource:   fmt.Sprintf("pdb (%d with 0 disruptions allowed)", len(data.BlockingPDBs)),
			Title:      fmt.Sprintf("%d PodDisruptionBudgets allow 0 disruptions", len(data.BlockingPDBs)),
			Message:    fmt.Sprintf("Example: %s/%s (healthy=%d/%d, expected=%d) may block node eviction.", ex.Namespace, ex.Name, ex.CurrentHealthy, ex.DesiredHealthy, ex.ExpectedPods),
			Suggestion: "Check if pods matching these PDBs are on a draining node; restore unhealthy replicas or temporarily relax maxUnavailable.",
		})
	}
}

func analyzeStuckMigrations(raw, targetNode string, data *DrainDiagnosticsData, report *DiagnosticReport) {
	var list struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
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
		if targetNode != "" && item.Status.MigrationState.SourceNode != targetNode && item.Status.MigrationState.TargetNode != targetNode {
			continue
		}
		data.StuckMigrations = append(data.StuckMigrations, StuckMigrationInfo{
			Namespace:  item.Metadata.Namespace,
			Name:       item.Metadata.Name,
			VMIName:    item.Spec.VMIName,
			Phase:      phase,
			SourceNode: item.Status.MigrationState.SourceNode,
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
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityWarning,
			Category:   "drain",
			Resource:   fmt.Sprintf("vmim/%s/%s", ex.Namespace, ex.Name),
			Title:      fmt.Sprintf("%d active/in-progress VM migrations detected", len(data.StuckMigrations)),
			Message:    fmt.Sprintf("Example: %s/%s for VM %s is in phase %s.", ex.Namespace, ex.Name, ex.VMIName, ex.Phase),
			Suggestion: hint,
		})
	}
}
