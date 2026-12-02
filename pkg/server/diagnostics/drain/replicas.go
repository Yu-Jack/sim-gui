package drain

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	corev1 "k8s.io/api/core/v1"
)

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
