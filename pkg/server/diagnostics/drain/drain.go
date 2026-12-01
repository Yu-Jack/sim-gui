package drain

import (
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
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
	OnTargetNode   bool   `json:"onTargetNode"`
}

type BlockingPDB struct {
	Namespace          string   `json:"namespace"`
	Name               string   `json:"name"`
	CurrentHealthy     int      `json:"currentHealthy"`
	DesiredHealthy     int      `json:"desiredHealthy"`
	ExpectedPods       int      `json:"expectedPods"`
	DisruptionsAllowed int      `json:"disruptionsAllowed"`
	MatchingNodes      []string `json:"matchingNodes"`
	TargetNodes        []string `json:"targetNodes"`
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
	LastReplicaCheck    DrainCheckStatus     `json:"lastReplicaCheck"`
	PDBCheck            DrainCheckStatus     `json:"pdbCheck"`
}

type DrainCheckStatus struct {
	Complete bool     `json:"complete"`
	Reasons  []string `json:"reasons"`
}

func incompleteDrainCheck(check *DrainCheckStatus, reason string) {
	check.Complete = false
	for _, existing := range check.Reasons {
		if existing == reason {
			return
		}
	}
	check.Reasons = append(check.Reasons, reason)
}

// RunDrainDiagnostics identifies Maintenance Mode and Node Drain blockers:
// cordoned/draining nodes, Last Healthy Replica VM blockers, zero-disruption PDBs,
// stuck VMIMs, and un-evicted non-DaemonSet pods.
func RunDrainDiagnostics(exec executor.Executor, version model.Version, workspaceName, targetNode string) (*common.DiagnosticReport, error) {
	report := common.NewReport("drain", workspaceName, version)

	data := &DrainDiagnosticsData{
		TargetNode:          targetNode,
		Nodes:               []DrainNodeStatus{},
		LastReplicaBlockers: []LastReplicaBlocker{},
		BlockingPDBs:        []BlockingPDB{},
		StuckMigrations:     []StuckMigrationInfo{},
		UnevictedPods:       []DrainBlockingPod{},
		LastReplicaCheck:    DrainCheckStatus{Complete: true, Reasons: []string{}},
		PDBCheck:            DrainCheckStatus{Complete: true, Reasons: []string{}},
	}

	var (
		nodesRes      common.KubectlResult
		podsRes       common.KubectlResult
		vmisRes       common.KubectlResult
		vmimsRes      common.KubectlResult
		pvcsRes       common.KubectlResult
		replicasRes   common.KubectlResult
		pdbsRes       common.KubectlResult
		kvRes         common.KubectlResult
		pvsRes        common.KubectlResult
		namespacesRes common.KubectlResult
	)

	batch := common.NewKubectlBatch(exec)
	batch.Run(&nodesRes, "get", "nodes", "-o", "json")
	batch.Run(&podsRes, "get", "pods", "-A", "-o", "json")
	batch.Run(&vmisRes, "get", "virtualmachineinstances.kubevirt.io", "-A", "-o", "json")
	batch.Run(&vmimsRes, "get", "virtualmachineinstancemigrations.kubevirt.io", "-A", "-o", "json")
	batch.Run(&pvcsRes, "get", "pvc", "-A", "-o", "json")
	batch.Run(&pvsRes, "get", "pv", "-o", "json")
	batch.Run(&replicasRes, "get", "replicas.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&pdbsRes, "get", "pdb", "-A", "-o", "json")
	batch.Run(&kvRes, "get", "kubevirt.kubevirt.io", "kubevirt", "-n", "harvester-system", "-o", "json")
	if version.Type != model.VersionTypeRuntime {
		batch.Run(&namespacesRes, "get", "namespaces", "-o", "json")
	}
	batch.Wait()

	if nodesRes.Err != nil {
		return nil, fmt.Errorf("failed to query cluster nodes (is the simulator running?): %s", common.FormatKubectlErr(nodesRes.Err, nodesRes.Stderr))
	}

	if kvRes.Err == nil && strings.TrimSpace(kvRes.Stdout) != "" {
		if kv := common.ParseKubeVirtConfig(kvRes.Stdout); kv != nil {
			data.KubeVirtCPUModel = kv.CPUModel
		}
	}

	// 1. Parse Nodes & find target/draining nodes
	drainingNodes := map[string]bool{}
	if err := analyzeDrainNodes(nodesRes.Stdout, targetNode, data, report, drainingNodes); err != nil {
		return nil, err
	}

	if version.Type != model.VersionTypeRuntime {
		var namespaces corev1.NamespaceList
		if namespacesRes.Err != nil || json.Unmarshal([]byte(namespacesRes.Stdout), &namespaces) != nil || namespaces.Items == nil || report.BundleContext == nil || len(report.BundleContext.CollectedNamespaces) == 0 {
			incompleteDrainCheck(&data.LastReplicaCheck, "Bundle namespace coverage could not be determined.")
			incompleteDrainCheck(&data.PDBCheck, "Bundle namespace coverage could not be determined.")
		} else {
			names := make([]string, 0, len(namespaces.Items))
			for _, ns := range namespaces.Items {
				names = append(names, ns.Name)
			}
			report.BundleContext.PopulateUncollectedNamespaces(names)
			if len(report.BundleContext.UncollectedNamespaces) > 0 {
				reason := "Namespaces not collected in bundle: " + strings.Join(report.BundleContext.UncollectedNamespaces, ", ")
				incompleteDrainCheck(&data.LastReplicaCheck, reason)
				incompleteDrainCheck(&data.PDBCheck, reason)
			}
		}
	}

	// 2. Un-evicted non-DaemonSet pods on draining/target nodes
	if podsRes.Err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %s", common.FormatKubectlErr(podsRes.Err, podsRes.Stderr)))
		incompleteDrainCheck(&data.PDBCheck, "Pod data could not be retrieved.")
	}
	if strings.TrimSpace(podsRes.Stdout) != "" {
		analyzeDrainPods(podsRes.Stdout, targetNode, drainingNodes, data)
	}

	// 3. Last Healthy Replica check (VMI -> PVC -> PV -> Longhorn Replicas)
	if vmisRes.Err != nil && strings.TrimSpace(vmisRes.Stdout) == "" && !common.IsMissingResourceErr(vmisRes.Stderr, vmisRes.Err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vmis: %s", common.FormatKubectlErr(vmisRes.Err, vmisRes.Stderr)))
	}
	if replicasRes.Err != nil && strings.TrimSpace(replicasRes.Stdout) == "" && !common.IsMissingResourceErr(replicasRes.Stderr, replicasRes.Err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("replicas: %s", common.FormatKubectlErr(replicasRes.Err, replicasRes.Stderr)))
	}
	for _, input := range []struct {
		name   string
		result common.KubectlResult
	}{{"VMIs", vmisRes}, {"PVCs", pvcsRes}, {"PVs", pvsRes}, {"Longhorn replicas", replicasRes}} {
		if input.result.Err != nil || strings.TrimSpace(input.result.Stdout) == "" {
			incompleteDrainCheck(&data.LastReplicaCheck, fmt.Sprintf("%s could not be retrieved: %s", input.name, common.FormatKubectlErr(input.result.Err, input.result.Stderr)))
		}
	}
	if vmisRes.Err == nil && pvcsRes.Err == nil && pvsRes.Err == nil && replicasRes.Err == nil {
		if err := analyzeLastHealthyReplicas(vmisRes.Stdout, pvcsRes.Stdout, pvsRes.Stdout, replicasRes.Stdout, targetNode, drainingNodes, data, report); err != nil {
			incompleteDrainCheck(&data.LastReplicaCheck, err.Error())
		}
	}

	// 4. Blocking PDBs (disruptionsAllowed == 0)
	if pdbsRes.Err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pdbs: %s", common.FormatKubectlErr(pdbsRes.Err, pdbsRes.Stderr)))
		incompleteDrainCheck(&data.PDBCheck, "PDB data could not be retrieved.")
	}
	if err := analyzeBlockingPDBs(pdbsRes.Stdout, podsRes.Stdout, targetNode, drainingNodes, data, report); err != nil {
		incompleteDrainCheck(&data.PDBCheck, err.Error())
	}

	// 5. Stuck VM Migrations
	if vmimsRes.Err != nil && strings.TrimSpace(vmimsRes.Stdout) == "" && !common.IsMissingResourceErr(vmimsRes.Stderr, vmimsRes.Err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vmims: %s", common.FormatKubectlErr(vmimsRes.Err, vmimsRes.Stderr)))
	} else if vmimsRes.Err == nil && strings.TrimSpace(vmimsRes.Stdout) != "" {
		analyzeStuckMigrations(vmimsRes.Stdout, targetNode, data, report)
	}

	common.FinalizeReport(report, data, fmt.Sprintf(
		"%d cordoned/draining nodes, %d potential last-replica risks, %d zero-disruption PDBs, %d active migrations, %d non-DaemonSet pods on selected nodes.",
		data.Summary.NodesDrainingOrCordoned, data.Summary.LastReplicaBlockers,
		data.Summary.BlockingPDBs, data.Summary.StuckMigrations, data.Summary.UnevictedPods,
	))
	if report.Status == common.HealthStatusHealthy && (!data.LastReplicaCheck.Complete || !data.PDBCheck.Complete) {
		report.Status = common.HealthStatusUnknown
	}

	return report, nil
}

func analyzeDrainNodes(raw, targetNode string, data *DrainDiagnosticsData, report *common.DiagnosticReport, drainingNodes map[string]bool) error {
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
		return fmt.Errorf("cannot parse node data: %w", err)
	}
	if list.Items == nil {
		return fmt.Errorf("node data is not a valid list")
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

		isActiveMaintenance := ns.MaintainStatus != "" && !strings.EqualFold(ns.MaintainStatus, "completed")
		if ns.Unschedulable || ns.DrainRequested || isActiveMaintenance {
			drainingNodes[ns.Name] = true
			data.Summary.NodesDrainingOrCordoned++
			if ns.DrainRequested || isActiveMaintenance {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityWarning,
					Category:   "drain",
					Resource:   "node/" + ns.Name,
					Title:      fmt.Sprintf("Node %s is cordoned/draining (%s)", ns.Name, common.DefaultString(ns.MaintainStatus, "unschedulable")),
					Message:    fmt.Sprintf("unschedulable=%v, drain-requested=%v, drain-forced=%v", ns.Unschedulable, ns.DrainRequested, ns.DrainForced),
					Suggestion: "Check Last Healthy Replica blockers, zero-disruption PDBs, and stuck VM migrations below.",
				})
			}
		}
	}

	sort.Slice(data.Nodes, func(i, j int) bool { return data.Nodes[i].Name < data.Nodes[j].Name })
	return nil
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
	vmisRaw, pvcsRaw, pvsRaw, replicasRaw, targetNode string,
	drainingNodes map[string]bool,
	data *DrainDiagnosticsData,
	report *common.DiagnosticReport,
) error {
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
		if err := json.Unmarshal([]byte(pvcsRaw), &pvcList); err != nil {
			return fmt.Errorf("cannot parse PVC data: %w", err)
		}
		if pvcList.Items == nil {
			return fmt.Errorf("PVC data is not a valid list")
		}
		for _, p := range pvcList.Items {
			if p.Spec.VolumeName != "" {
				pvcToPV[fmt.Sprintf("%s/%s", p.Metadata.Namespace, p.Metadata.Name)] = p.Spec.VolumeName
			}
		}
	} else {
		return fmt.Errorf("PVC data is empty")
	}

	var pvs corev1.PersistentVolumeList
	if err := json.Unmarshal([]byte(pvsRaw), &pvs); err != nil {
		return fmt.Errorf("cannot parse PV data: %w", err)
	}
	if pvs.Items == nil {
		return fmt.Errorf("PV data is not a valid list")
	}
	pvToVolume := make(map[string]string, len(pvs.Items))
	for _, pv := range pvs.Items {
		if pv.Spec.CSI != nil && pv.Spec.CSI.Driver == "driver.longhorn.io" {
			pvToVolume[pv.Name] = pv.Spec.CSI.VolumeHandle
			if pv.Spec.CSI.VolumeHandle == "" {
				incompleteDrainCheck(&data.LastReplicaCheck, fmt.Sprintf("Longhorn PV %s has no volume handle.", pv.Name))
			}
		} else {
			pvToVolume[pv.Name] = ""
		}
	}
	// Map longhorn volumeName -> nodes hosting healthy running replicas
	volHealthyNodes := map[string][]string{}
	replicasWithoutNode := map[string]bool{}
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
		return fmt.Errorf("cannot parse Longhorn replica data: %w", err)
	}
	if repList.Items == nil {
		return fmt.Errorf("Longhorn replica data is not a valid list")
	}
	for _, r := range repList.Items {
		if strings.EqualFold(r.Status.CurrentState, "running") && r.Spec.FailedAt == "" {
			if r.Spec.VolumeName == "" {
				incompleteDrainCheck(&data.LastReplicaCheck, "A running replica has no volume name.")
			} else if r.Spec.NodeID == "" {
				replicasWithoutNode[r.Spec.VolumeName] = true
			} else {
				volHealthyNodes[r.Spec.VolumeName] = append(volHealthyNodes[r.Spec.VolumeName], r.Spec.NodeID)
			}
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
				Volumes []common.RawVMVolumeSpec `json:"volumes"`
			} `json:"spec"`
			Status struct {
				NodeName string `json:"nodeName"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(vmisRaw), &vmiList); err != nil {
		return fmt.Errorf("cannot parse VMI data: %w", err)
	}
	if vmiList.Items == nil {
		return fmt.Errorf("VMI data is not a valid list")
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
				incompleteDrainCheck(&data.LastReplicaCheck, fmt.Sprintf("PVC %s/%s is missing or not bound.", vmi.Metadata.Namespace, pvcName))
				continue
			}
			volumeName, found := pvToVolume[pvName]
			if !found {
				incompleteDrainCheck(&data.LastReplicaCheck, fmt.Sprintf("PV %s was not found.", pvName))
				continue
			}
			if volumeName == "" {
				continue
			}
			if replicasWithoutNode[volumeName] {
				incompleteDrainCheck(&data.LastReplicaCheck, fmt.Sprintf("A running replica for Longhorn volume %s has no node.", volumeName))
			}
			healthyNodes := volHealthyNodes[volumeName]
			if len(healthyNodes) == 0 {
				incompleteDrainCheck(&data.LastReplicaCheck, fmt.Sprintf("No running, non-failed replicas found for Longhorn volume %s; replica health could not be determined.", volumeName))
				continue
			}
			if len(healthyNodes) == 1 && healthyNodes[0] == node {
				blocker := LastReplicaBlocker{
					NodeName:       node,
					VMNamespace:    vmi.Metadata.Namespace,
					VMName:         vmi.Metadata.Name,
					PVCName:        pvcName,
					LonghornVolume: volumeName,
					HealthyCount:   1,
					OnTargetNode:   drainingNodes[node] || targetNode == node,
				}
				data.LastReplicaBlockers = append(data.LastReplicaBlockers, blocker)
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityWarning,
					Category:   "drain",
					Resource:   fmt.Sprintf("vm/%s/%s", blocker.VMNamespace, blocker.VMName),
					Title:      fmt.Sprintf("Potential last-replica risk on node %s", node),
					Message:    fmt.Sprintf("VM %s/%s PVC %s (volume %s) has only one running, non-failed replica in the available data, on %s. This does not confirm a blocked drain.", blocker.VMNamespace, blocker.VMName, pvcName, volumeName, node),
					Suggestion: "Verify Longhorn volume and replica health and whether replicas can be rebuilt on another node.",
				})
			}
		}
	}

	data.Summary.LastReplicaBlockers = len(data.LastReplicaBlockers)
	return nil
}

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

func isDaemonSetPod(refs []metav1.OwnerReference) bool {
	for _, ref := range refs {
		if ref.Kind == "DaemonSet" {
			return true
		}
	}
	return false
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
