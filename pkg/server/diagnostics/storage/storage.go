package storage

import (
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type StorageSummary struct {
	LonghornNodesTotal int `json:"longhornNodesTotal"`
	LonghornNodesReady int `json:"longhornNodesReady"`
	DisksTotal         int `json:"disksTotal"`
	DisksUnhealthy     int `json:"disksUnhealthy"`
	VolumesTotal       int `json:"volumesTotal"`
	VolumesHealthy     int `json:"volumesHealthy"`
	VolumesDegraded    int `json:"volumesDegraded"`
	VolumesFaulted     int `json:"volumesFaulted"`
	VolumesDetached    int `json:"volumesDetached"`
	ReplicasTotal      int `json:"replicasTotal"`
	ReplicasFailed     int `json:"replicasFailed"`
	PVCsTotal          int `json:"pvcsTotal"`
	PVCsUnbound        int `json:"pvcsUnbound"`
	PVsFailed          int `json:"pvsFailed"`
}

type LonghornDiskInfo struct {
	NodeName         string  `json:"nodeName"`
	DiskName         string  `json:"diskName"`
	Path             string  `json:"path"`
	AllowScheduling  bool    `json:"allowScheduling"`
	Ready            bool    `json:"ready"`
	Schedulable      bool    `json:"schedulable"`
	StorageMaximum   int64   `json:"storageMaximum"`
	StorageAvailable int64   `json:"storageAvailable"`
	StorageScheduled int64   `json:"storageScheduled"`
	UsedPercent      float64 `json:"usedPercent"`
	Message          string  `json:"message,omitempty"`
}

type LonghornNodeInfo struct {
	Name            string             `json:"name"`
	AllowScheduling bool               `json:"allowScheduling"`
	Ready           bool               `json:"ready"`
	Schedulable     bool               `json:"schedulable"`
	ReadyMessage    string             `json:"readyMessage,omitempty"`
	Disks           []LonghornDiskInfo `json:"disks"`
}

type StorageVolumeInfo struct {
	Name               string `json:"name"`
	State              string `json:"state"`
	Robustness         string `json:"robustness"`
	CurrentNodeID      string `json:"currentNodeID,omitempty"`
	NumberOfReplicas   int    `json:"numberOfReplicas"`
	ExpectedSCReplicas int    `json:"expectedSCReplicas,omitempty"`
	RunningReplicas    int    `json:"runningReplicas"`
	FailedReplicas     int    `json:"failedReplicas"`
	Size               string `json:"size,omitempty"`
	PVCNamespace       string `json:"pvcNamespace,omitempty"`
	PVCName            string `json:"pvcName,omitempty"`
	PVName             string `json:"pvName,omitempty"`
	VMNamespace        string `json:"vmNamespace,omitempty"`
	VMName             string `json:"vmName,omitempty"`
}

type FailedReplicaInfo struct {
	Name                string `json:"name"`
	VolumeName          string `json:"volumeName"`
	NodeID              string `json:"nodeID,omitempty"`
	DiskID              string `json:"diskID,omitempty"`
	DesireState         string `json:"desireState,omitempty"`
	CurrentState        string `json:"currentState"`
	InstanceManagerName string `json:"instanceManagerName,omitempty"`
	FailedAt            string `json:"failedAt,omitempty"`
}

type UnboundPVCInfo struct {
	Namespace    string `json:"namespace"`
	Name         string `json:"name"`
	Phase        string `json:"phase"`
	StorageClass string `json:"storageClass,omitempty"`
	VolumeName   string `json:"volumeName,omitempty"`
}

type StorageDiagnosticsData struct {
	Summary        StorageSummary      `json:"summary"`
	Nodes          []LonghornNodeInfo  `json:"nodes"`
	Volumes        []StorageVolumeInfo `json:"volumes"`
	FailedReplicas []FailedReplicaInfo `json:"failedReplicas"`
	UnboundPVCs    []UnboundPVCInfo    `json:"unboundPVCs"`
}

// RunStorageDiagnostics inspects Longhorn nodes, disks, volumes, replicas, and K8s PVCs/PVs.
func RunStorageDiagnostics(exec executor.Executor, version model.Version, workspaceName string) (*common.DiagnosticReport, error) {
	report := common.NewReport("storage", workspaceName, version)

	data := &StorageDiagnosticsData{
		Nodes:          []LonghornNodeInfo{},
		Volumes:        []StorageVolumeInfo{},
		FailedReplicas: []FailedReplicaInfo{},
		UnboundPVCs:    []UnboundPVCInfo{},
	}

	var (
		lhNodesRes    common.KubectlResult
		lhVolumesRes  common.KubectlResult
		lhReplicasRes common.KubectlResult
		pvcsRes       common.KubectlResult
		pvsRes        common.KubectlResult
		scsRes        common.KubectlResult
		vmsRes        common.KubectlResult
	)

	batch := common.NewKubectlBatch(exec)
	batch.Run(&lhNodesRes, "get", "nodes.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&lhVolumesRes, "get", "volumes.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&lhReplicasRes, "get", "replicas.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&pvcsRes, "get", "pvc", "-A", "-o", "json")
	batch.Run(&pvsRes, "get", "pv", "-o", "json")
	batch.Run(&scsRes, "get", "storageclass", "-o", "json")
	batch.Run(&vmsRes, "get", "virtualmachines.kubevirt.io", "-A", "-o", "json")
	batch.Wait()

	// If even PVCs fail and Longhorn fails, cluster is likely unreachable.
	if pvcsRes.Err != nil && strings.TrimSpace(pvcsRes.Stdout) == "" && lhVolumesRes.Err != nil && strings.TrimSpace(lhVolumesRes.Stdout) == "" {
		return nil, fmt.Errorf("failed to query storage resources (is the simulator running?): %s", common.FormatKubectlErr(pvcsRes.Err, pvcsRes.Stderr))
	}

	// 1. Longhorn Nodes & Disks
	if lhNodesRes.Err != nil && strings.TrimSpace(lhNodesRes.Stdout) == "" {
		if !common.IsMissingResourceErr(lhNodesRes.Stderr, lhNodesRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn nodes: %s", common.FormatKubectlErr(lhNodesRes.Err, lhNodesRes.Stderr)))
		}
	} else if err := analyzeLonghornNodes(lhNodesRes.Stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn nodes: %v", err))
	}

	// 2. Longhorn Replicas (compute per-volume counts first)
	volRunningReps := map[string]int{}
	volFailedReps := map[string]int{}
	if lhReplicasRes.Err != nil && strings.TrimSpace(lhReplicasRes.Stdout) == "" {
		if !common.IsMissingResourceErr(lhReplicasRes.Stderr, lhReplicasRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn replicas: %s", common.FormatKubectlErr(lhReplicasRes.Err, lhReplicasRes.Stderr)))
		}
	} else if err := analyzeLonghornReplicas(lhReplicasRes.Stdout, data, report, volRunningReps, volFailedReps); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn replicas: %v", err))
	}

	// Build StorageClass -> expected numberOfReplicas and PVC -> StorageClass maps
	if scsRes.Err != nil && strings.TrimSpace(scsRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("storageclasses: %s", common.FormatKubectlErr(scsRes.Err, scsRes.Stderr)))
	}
	scReplicas := parseStorageClassReplicas(scsRes.Stdout)
	pvcSCMap := map[string]string{}
	if pvcsRes.Err != nil && strings.TrimSpace(pvcsRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pvcs: %s", common.FormatKubectlErr(pvcsRes.Err, pvcsRes.Stderr)))
	} else if strings.TrimSpace(pvcsRes.Stdout) != "" {
		if err := analyzeStoragePVCs(pvcsRes.Stdout, data, report, pvcSCMap); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("pvcs: %v", err))
		}
	}

	// 3. Longhorn Volumes
	pvcVMMap := parsePVCToVMMap(vmsRes.Stdout)
	if lhVolumesRes.Err != nil && strings.TrimSpace(lhVolumesRes.Stdout) == "" {
		if !common.IsMissingResourceErr(lhVolumesRes.Stderr, lhVolumesRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn volumes: %s", common.FormatKubectlErr(lhVolumesRes.Err, lhVolumesRes.Stderr)))
		}
	} else if err := analyzeStorageVolumes(lhVolumesRes.Stdout, data, report, volRunningReps, volFailedReps, pvcSCMap, scReplicas, pvcVMMap); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn volumes: %v", err))
	}

	// 4. PVs
	if pvsRes.Err != nil && strings.TrimSpace(pvsRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pvs: %s", common.FormatKubectlErr(pvsRes.Err, pvsRes.Stderr)))
	} else if strings.TrimSpace(pvsRes.Stdout) != "" {
		if err := analyzeStoragePVs(pvsRes.Stdout, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("pvs: %v", err))
		}
	}

	common.FinalizeReport(report, data, fmt.Sprintf(
		"Longhorn nodes %d/%d ready, %d/%d disks unhealthy, %d volumes (%d healthy, %d degraded, %d faulted), %d failed replicas, %d unbound PVCs.",
		data.Summary.LonghornNodesReady, data.Summary.LonghornNodesTotal,
		data.Summary.DisksUnhealthy, data.Summary.DisksTotal,
		data.Summary.VolumesTotal, data.Summary.VolumesHealthy, data.Summary.VolumesDegraded, data.Summary.VolumesFaulted,
		data.Summary.ReplicasFailed, data.Summary.PVCsUnbound,
	))

	return report, nil
}

func analyzeLonghornNodes(raw string, data *StorageDiagnosticsData, report *common.DiagnosticReport) error {
	type lhCond struct {
		Status  string `json:"status"`
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				AllowScheduling bool `json:"allowScheduling"`
				Disks           map[string]struct {
					Path            string `json:"path"`
					AllowScheduling bool   `json:"allowScheduling"`
				} `json:"disks"`
			} `json:"spec"`
			Status struct {
				Conditions map[string]lhCond `json:"conditions"`
				DiskStatus map[string]struct {
					StorageMaximum   int64             `json:"storageMaximum"`
					StorageAvailable int64             `json:"storageAvailable"`
					StorageScheduled int64             `json:"storageScheduled"`
					Conditions       map[string]lhCond `json:"conditions"`
				} `json:"diskStatus"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	for _, item := range list.Items {
		readyCond := item.Status.Conditions["Ready"]
		schedCond := item.Status.Conditions["Schedulable"]
		nodeReady := strings.EqualFold(readyCond.Status, "True")
		nodeSched := strings.EqualFold(schedCond.Status, "True")

		nodeInfo := LonghornNodeInfo{
			Name:            item.Metadata.Name,
			AllowScheduling: item.Spec.AllowScheduling,
			Ready:           nodeReady,
			Schedulable:     nodeSched,
			ReadyMessage:    common.DefaultString(readyCond.Message, readyCond.Reason),
			Disks:           []LonghornDiskInfo{},
		}

		data.Summary.LonghornNodesTotal++
		if nodeReady {
			data.Summary.LonghornNodesReady++
		} else {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "storage",
				Resource:   "longhorn-node/" + item.Metadata.Name,
				Title:      "Longhorn node is NotReady",
				Message:    common.DefaultString(nodeInfo.ReadyMessage, "Longhorn node Ready condition is False"),
				Suggestion: "Check longhorn-manager and instance-manager pods on this node.",
			})
		}

		if !nodeSched || !item.Spec.AllowScheduling {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "storage",
				Resource:   "longhorn-node/" + item.Metadata.Name,
				Title:      "Longhorn node scheduling is disabled or unschedulable",
				Message:    common.DefaultString(schedCond.Message, fmt.Sprintf("allowScheduling=%v, schedulable=%v", item.Spec.AllowScheduling, nodeSched)),
				Suggestion: "Verify whether the node is in maintenance/draining or out of disk space.",
			})
		}

		for diskName, diskSpec := range item.Spec.Disks {
			ds := item.Status.DiskStatus[diskName]
			dReady := strings.EqualFold(ds.Conditions["Ready"].Status, "True")
			dSched := strings.EqualFold(ds.Conditions["Schedulable"].Status, "True")
			var usedPct float64
			if ds.StorageMaximum > 0 {
				usedPct = float64(ds.StorageMaximum-ds.StorageAvailable) / float64(ds.StorageMaximum) * 100.0
			}
			msg := ds.Conditions["Ready"].Message
			if msg == "" && !dSched {
				msg = ds.Conditions["Schedulable"].Message
			}

			diskInfo := LonghornDiskInfo{
				NodeName:         item.Metadata.Name,
				DiskName:         diskName,
				Path:             diskSpec.Path,
				AllowScheduling:  diskSpec.AllowScheduling,
				Ready:            dReady,
				Schedulable:      dSched,
				StorageMaximum:   ds.StorageMaximum,
				StorageAvailable: ds.StorageAvailable,
				StorageScheduled: ds.StorageScheduled,
				UsedPercent:      usedPct,
				Message:          msg,
			}
			nodeInfo.Disks = append(nodeInfo.Disks, diskInfo)
			data.Summary.DisksTotal++

			if !dReady || !dSched || usedPct >= 85 {
				data.Summary.DisksUnhealthy++
			}
			if !dReady {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityCritical,
					Category:   "storage",
					Resource:   fmt.Sprintf("longhorn-disk/%s/%s", item.Metadata.Name, diskName),
					Title:      "Longhorn disk is NotReady",
					Message:    common.DefaultString(msg, fmt.Sprintf("Disk %s (%s) on node %s is not ready.", diskName, diskSpec.Path, item.Metadata.Name)),
					Suggestion: fmt.Sprintf("Check mount status and kernel/dmesg errors for %s on node %s.", diskSpec.Path, item.Metadata.Name),
				})
			} else if usedPct >= 95 {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityCritical,
					Category:   "storage",
					Resource:   fmt.Sprintf("longhorn-disk/%s/%s", item.Metadata.Name, diskName),
					Title:      fmt.Sprintf("Longhorn disk almost full (%.1f%% used)", usedPct),
					Message:    fmt.Sprintf("Disk %s (%s) on node %s has critically low available space.", diskName, diskSpec.Path, item.Metadata.Name),
					Suggestion: "Free up space, clean unused snapshots/backups, or add storage capacity.",
				})
			} else if usedPct >= 85 || !dSched {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityWarning,
					Category:   "storage",
					Resource:   fmt.Sprintf("longhorn-disk/%s/%s", item.Metadata.Name, diskName),
					Title:      fmt.Sprintf("Longhorn disk warning (schedulable=%v, %.1f%% used)", dSched, usedPct),
					Message:    common.DefaultString(msg, fmt.Sprintf("Disk %s (%s) on node %s may block replica scheduling.", diskName, diskSpec.Path, item.Metadata.Name)),
					Suggestion: "Check Longhorn minimal available percentage and disk scheduling settings.",
				})
			}
		}

		sort.Slice(nodeInfo.Disks, func(i, j int) bool { return nodeInfo.Disks[i].DiskName < nodeInfo.Disks[j].DiskName })
		data.Nodes = append(data.Nodes, nodeInfo)
	}

	sort.Slice(data.Nodes, func(i, j int) bool { return data.Nodes[i].Name < data.Nodes[j].Name })
	return nil
}

func analyzeLonghornReplicas(
	raw string,
	data *StorageDiagnosticsData,
	report *common.DiagnosticReport,
	volRunningReps map[string]int,
	volFailedReps map[string]int,
) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				VolumeName  string `json:"volumeName"`
				NodeID      string `json:"nodeID"`
				DiskID      string `json:"diskID"`
				DesireState string `json:"desireState"`
				FailedAt    string `json:"failedAt"`
			} `json:"spec"`
			Status struct {
				CurrentState        string `json:"currentState"`
				InstanceManagerName string `json:"instanceManagerName"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.ReplicasTotal = len(list.Items)
	for _, item := range list.Items {
		state := strings.ToLower(item.Status.CurrentState)
		desire := strings.ToLower(item.Spec.DesireState)
		stateMismatch := desire != "" && desire != state

		if state == "running" && item.Spec.FailedAt == "" {
			volRunningReps[item.Spec.VolumeName]++
		}
		if item.Spec.FailedAt != "" || state == "error" || stateMismatch {
			data.Summary.ReplicasFailed++
			volFailedReps[item.Spec.VolumeName]++
			data.FailedReplicas = append(data.FailedReplicas, FailedReplicaInfo{
				Name:                item.Metadata.Name,
				VolumeName:          item.Spec.VolumeName,
				NodeID:              item.Spec.NodeID,
				DiskID:              item.Spec.DiskID,
				DesireState:         item.Spec.DesireState,
				CurrentState:        item.Status.CurrentState,
				InstanceManagerName: item.Status.InstanceManagerName,
				FailedAt:            item.Spec.FailedAt,
			})
		}
	}

	sort.Slice(data.FailedReplicas, func(i, j int) bool { return data.FailedReplicas[i].Name < data.FailedReplicas[j].Name })

	if data.Summary.ReplicasFailed > 0 {
		ex := data.FailedReplicas[0]
		imHint := "Check instance-manager logs on affected nodes and Longhorn manager logs for replica rebuild failures."
		if ex.InstanceManagerName != "" {
			imHint = fmt.Sprintf("Check logs/longhorn-system/%s.log and grep for %s.", ex.InstanceManagerName, ex.Name)
		}
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "storage",
			Resource:   fmt.Sprintf("longhorn-replicas (%d unhealthy)", data.Summary.ReplicasFailed),
			Title:      fmt.Sprintf("%d Longhorn replicas failed or mismatched desireState", data.Summary.ReplicasFailed),
			Message:    fmt.Sprintf("Example: %s (volume=%s, node=%s, desire=%s, current=%s, instanceManager=%s)", ex.Name, ex.VolumeName, ex.NodeID, common.DefaultString(ex.DesireState, "-"), ex.CurrentState, common.DefaultString(ex.InstanceManagerName, "-")),
			Suggestion: imHint,
		})
	}

	return nil
}

func parseStorageClassReplicas(raw string) map[string]int {
	res := map[string]int{}
	if strings.TrimSpace(raw) == "" {
		return res
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Parameters map[string]string `json:"parameters"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return res
	}
	for _, item := range list.Items {
		if v, ok := item.Parameters["numberOfReplicas"]; ok {
			var n int
			if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err == nil && n > 0 {
				res[item.Metadata.Name] = n
			}
		}
	}
	return res
}

type vmOwnerRef struct {
	namespace string
	name      string
}

func parsePVCToVMMap(raw string) map[string]vmOwnerRef {
	res := map[string]vmOwnerRef{}
	if strings.TrimSpace(raw) == "" {
		return res
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Template struct {
					Spec struct {
						Volumes []common.RawVMVolumeSpec `json:"volumes"`
					} `json:"spec"`
				} `json:"template"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return res
	}
	for _, vm := range list.Items {
		for _, vs := range vm.Spec.Template.Spec.Volumes {
			pvcName := ""
			if vs.PersistentVolumeClaim != nil {
				pvcName = vs.PersistentVolumeClaim.ClaimName
			} else if vs.DataVolume != nil {
				pvcName = vs.DataVolume.Name
			}
			if pvcName != "" {
				res[fmt.Sprintf("%s/%s", vm.Metadata.Namespace, pvcName)] = vmOwnerRef{
					namespace: vm.Metadata.Namespace,
					name:      vm.Metadata.Name,
				}
			}
		}
	}
	return res
}

func analyzeStorageVolumes(
	raw string,
	data *StorageDiagnosticsData,
	report *common.DiagnosticReport,
	volRunningReps map[string]int,
	volFailedReps map[string]int,
	pvcSCMap map[string]string,
	scReplicas map[string]int,
	pvcVMMap map[string]vmOwnerRef,
) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Size             string `json:"size"`
				NumberOfReplicas int    `json:"numberOfReplicas"`
				NodeID           string `json:"nodeID"`
			} `json:"spec"`
			Status struct {
				State            string `json:"state"`
				Robustness       string `json:"robustness"`
				CurrentNodeID    string `json:"currentNodeID"`
				KubernetesStatus struct {
					Namespace string `json:"namespace"`
					PVCName   string `json:"pvcName"`
					PVName    string `json:"pvName"`
				} `json:"kubernetesStatus"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.VolumesTotal = len(list.Items)
	for _, item := range list.Items {
		state := strings.ToLower(item.Status.State)
		rob := strings.ToLower(item.Status.Robustness)
		nodeID := item.Status.CurrentNodeID
		if nodeID == "" {
			nodeID = item.Spec.NodeID
		}

		pvcKey := fmt.Sprintf("%s/%s", item.Status.KubernetesStatus.Namespace, item.Status.KubernetesStatus.PVCName)
		expectedSCReps := 0
		if scName, ok := pvcSCMap[pvcKey]; ok {
			expectedSCReps = scReplicas[scName]
		}

		vmOwner := pvcVMMap[pvcKey]
		v := StorageVolumeInfo{
			Name:               item.Metadata.Name,
			State:              item.Status.State,
			Robustness:         item.Status.Robustness,
			CurrentNodeID:      nodeID,
			NumberOfReplicas:   item.Spec.NumberOfReplicas,
			ExpectedSCReplicas: expectedSCReps,
			RunningReplicas:    volRunningReps[item.Metadata.Name],
			FailedReplicas:     volFailedReps[item.Metadata.Name],
			Size:               item.Spec.Size,
			PVCNamespace:       item.Status.KubernetesStatus.Namespace,
			PVCName:            item.Status.KubernetesStatus.PVCName,
			PVName:             item.Status.KubernetesStatus.PVName,
			VMNamespace:        vmOwner.namespace,
			VMName:             vmOwner.name,
		}
		data.Volumes = append(data.Volumes, v)

		switch {
		case rob == "faulted":
			data.Summary.VolumesFaulted++
		case rob == "degraded":
			data.Summary.VolumesDegraded++
		case state == "detached":
			data.Summary.VolumesDetached++
		case rob == "healthy":
			data.Summary.VolumesHealthy++
		}
	}

	// Sort faulted -> degraded -> detached -> healthy, then name
	rankVol := func(v StorageVolumeInfo) int {
		switch strings.ToLower(v.Robustness) {
		case "faulted":
			return 0
		case "degraded":
			return 1
		default:
			if strings.ToLower(v.State) == "detached" {
				return 2
			}
			return 3
		}
	}
	sort.Slice(data.Volumes, func(i, j int) bool {
		ri, rj := rankVol(data.Volumes[i]), rankVol(data.Volumes[j])
		if ri != rj {
			return ri < rj
		}
		return data.Volumes[i].Name < data.Volumes[j].Name
	})

	if data.Summary.VolumesFaulted > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityCritical,
			Category:   "storage",
			Resource:   fmt.Sprintf("longhorn-volumes (%d faulted)", data.Summary.VolumesFaulted),
			Title:      fmt.Sprintf("%d Longhorn volumes are faulted", data.Summary.VolumesFaulted),
			Message:    "Faulted volumes have no usable replicas and will cause VM disk I/O errors.",
			Suggestion: "Inspect failed replicas and instance-manager logs for the faulted volumes.",
		})
	}
	if data.Summary.VolumesDegraded > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "storage",
			Resource:   fmt.Sprintf("longhorn-volumes (%d degraded)", data.Summary.VolumesDegraded),
			Title:      fmt.Sprintf("%d Longhorn volumes are degraded", data.Summary.VolumesDegraded),
			Message:    "Degraded volumes have fewer healthy replicas than spec.numberOfReplicas.",
			Suggestion: "Check Longhorn node disk space and schedulable status to unblock replica rebuilding.",
		})
	}

	return nil
}

func analyzeStoragePVCs(raw string, data *StorageDiagnosticsData, report *common.DiagnosticReport, pvcSCMap map[string]string) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				StorageClassName string `json:"storageClassName"`
				VolumeName       string `json:"volumeName"`
			} `json:"spec"`
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.PVCsTotal = len(list.Items)
	for _, item := range list.Items {
		if item.Spec.StorageClassName != "" {
			pvcSCMap[fmt.Sprintf("%s/%s", item.Metadata.Namespace, item.Metadata.Name)] = item.Spec.StorageClassName
		}
		if item.Status.Phase != "Bound" {
			data.Summary.PVCsUnbound++
			data.UnboundPVCs = append(data.UnboundPVCs, UnboundPVCInfo{
				Namespace:    item.Metadata.Namespace,
				Name:         item.Metadata.Name,
				Phase:        item.Status.Phase,
				StorageClass: item.Spec.StorageClassName,
				VolumeName:   item.Spec.VolumeName,
			})
		}
	}

	sort.Slice(data.UnboundPVCs, func(i, j int) bool {
		if data.UnboundPVCs[i].Namespace != data.UnboundPVCs[j].Namespace {
			return data.UnboundPVCs[i].Namespace < data.UnboundPVCs[j].Namespace
		}
		return data.UnboundPVCs[i].Name < data.UnboundPVCs[j].Name
	})

	if data.Summary.PVCsUnbound > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "storage",
			Resource:   fmt.Sprintf("pvcs (%d unbound)", data.Summary.PVCsUnbound),
			Title:      fmt.Sprintf("%d PVCs are not Bound", data.Summary.PVCsUnbound),
			Message:    fmt.Sprintf("Example: %s/%s (phase=%s, sc=%s)", data.UnboundPVCs[0].Namespace, data.UnboundPVCs[0].Name, data.UnboundPVCs[0].Phase, data.UnboundPVCs[0].StorageClass),
			Suggestion: "Check PVC events and csi-provisioner logs in longhorn-system.",
		})
	}

	return nil
}

func analyzeStoragePVs(raw string, data *StorageDiagnosticsData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	var failedPVs []string
	for _, item := range list.Items {
		if item.Status.Phase == "Failed" {
			data.Summary.PVsFailed++
			failedPVs = append(failedPVs, item.Metadata.Name)
		}
	}

	if len(failedPVs) > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "storage",
			Resource:   fmt.Sprintf("pvs (%d failed)", len(failedPVs)),
			Title:      fmt.Sprintf("%d PersistentVolumes are in Failed phase", len(failedPVs)),
			Message:    "Failed PVs: " + strings.Join(failedPVs[:min(5, len(failedPVs))], ", "),
			Suggestion: "Inspect PV status.message and reclaim policy.",
		})
	}

	return nil
}
