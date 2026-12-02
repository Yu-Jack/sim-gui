package storage

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

type vmOwnerRef struct {
	namespace string
	name      string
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
