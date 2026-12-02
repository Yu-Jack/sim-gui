package vm

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func linkVMStorage(
	volSpecs []common.RawVMVolumeSpec,
	namespace string,
	pvcsRes common.KubectlResult,
	scsRes common.KubectlResult,
	vmImagesRes common.KubectlResult,
	lhVolsRes common.KubectlResult,
	lhReplicasRes common.KubectlResult,
	data *VMInspectorData,
	report *common.DiagnosticReport,
	pvcNames map[string]struct{},
) {
	if len(volSpecs) == 0 {
		return
	}

	hasPVCVolume := false
	for _, vs := range volSpecs {
		if vs.PersistentVolumeClaim != nil || vs.DataVolume != nil {
			hasPVCVolume = true
			break
		}
	}

	type pvcItem struct {
		Name         string
		Phase        string
		StorageClass string
		VolumeName   string
		Capacity     string
	}
	pvcMap := map[string]pvcItem{}
	pvcQuerySucceeded := false
	if hasPVCVolume {
		if pvcsRes.Err != nil && strings.TrimSpace(pvcsRes.Stdout) == "" {
			report.Warnings = append(report.Warnings, fmt.Sprintf("pvcs: %s", common.FormatKubectlErr(pvcsRes.Err, pvcsRes.Stderr)))
		} else if strings.TrimSpace(pvcsRes.Stdout) != "" {
			var list struct {
				Items []struct {
					Metadata struct {
						Name string `json:"name"`
					} `json:"metadata"`
					Spec struct {
						StorageClassName string `json:"storageClassName"`
						VolumeName       string `json:"volumeName"`
					} `json:"spec"`
					Status struct {
						Phase    string            `json:"phase"`
						Capacity map[string]string `json:"capacity"`
					} `json:"status"`
				} `json:"items"`
			}
			if err := json.Unmarshal([]byte(pvcsRes.Stdout), &list); err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf("pvcs: %v", err))
			} else {
				pvcQuerySucceeded = true
				for _, item := range list.Items {
					pvcMap[item.Metadata.Name] = pvcItem{
						Name:         item.Metadata.Name,
						Phase:        item.Status.Phase,
						StorageClass: item.Spec.StorageClassName,
						VolumeName:   item.Spec.VolumeName,
						Capacity:     item.Status.Capacity["storage"],
					}
				}
			}
		}
	}

	// StorageClass -> backingImage parameter map (best-effort enrichment)
	scBackingImage := map[string]string{}
	if hasPVCVolume && strings.TrimSpace(scsRes.Stdout) != "" {
		var list struct {
			Items []struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
				Parameters map[string]string `json:"parameters"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(scsRes.Stdout), &list); err == nil {
			for _, item := range list.Items {
				if bi := item.Parameters["backingImage"]; bi != "" {
					scBackingImage[item.Metadata.Name] = bi
				}
			}
		}
	}

	// VirtualMachineImage indexed by status.storageClassName (best-effort enrichment)
	vmImageBySC := map[string]VMImageInfo{}
	if hasPVCVolume && strings.TrimSpace(vmImagesRes.Stdout) != "" {
		var list struct {
			Items []struct {
				Metadata struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
				} `json:"metadata"`
				Spec struct {
					DisplayName string `json:"displayName"`
					Backend     string `json:"backend"`
				} `json:"spec"`
				Status struct {
					StorageClassName string                 `json:"storageClassName"`
					Progress         int                    `json:"progress"`
					Size             int64                  `json:"size"`
					VirtualSize      int64                  `json:"virtualSize"`
					Conditions       []common.KubeCondition `json:"conditions"`
				} `json:"status"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(vmImagesRes.Stdout), &list); err == nil {
			for _, item := range list.Items {
				imported := false
				for _, c := range item.Status.Conditions {
					if c.Type == "Imported" && strings.EqualFold(c.Status, "True") {
						imported = true
					}
				}
				info := VMImageInfo{
					Namespace:   item.Metadata.Namespace,
					Name:        item.Metadata.Name,
					DisplayName: common.DefaultString(item.Spec.DisplayName, item.Metadata.Name),
					Backend:     item.Spec.Backend,
					Progress:    item.Status.Progress,
					Imported:    imported,
					Size:        item.Status.Size,
					VirtualSize: item.Status.VirtualSize,
				}
				if item.Status.StorageClassName != "" {
					info.BackingImage = scBackingImage[item.Status.StorageClassName]
					vmImageBySC[item.Status.StorageClassName] = info
				} else {
					fallbackSC := "longhorn-" + item.Metadata.Name
					info.BackingImage = scBackingImage[fallbackSC]
					vmImageBySC[fallbackSC] = info
				}
			}
		}
	}

	// Longhorn Replicas grouped by volumeName
	replicasByVol := map[string][]VMVolumeReplicaInfo{}
	if hasPVCVolume {
		if lhReplicasRes.Err != nil && strings.TrimSpace(lhReplicasRes.Stdout) == "" {
			if !common.IsMissingResourceErr(lhReplicasRes.Stderr, lhReplicasRes.Err) {
				report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn replicas: %s", common.FormatKubectlErr(lhReplicasRes.Err, lhReplicasRes.Stderr)))
			}
		} else if strings.TrimSpace(lhReplicasRes.Stdout) != "" {
			var list struct {
				Items []struct {
					Metadata struct {
						Name string `json:"name"`
					} `json:"metadata"`
					Spec struct {
						VolumeName        string `json:"volumeName"`
						NodeID            string `json:"nodeID"`
						DesireState       string `json:"desireState"`
						DiskPath          string `json:"diskPath"`
						DataDirectoryName string `json:"dataDirectoryName"`
						FailedAt          string `json:"failedAt"`
					} `json:"spec"`
					Status struct {
						CurrentState        string `json:"currentState"`
						InstanceManagerName string `json:"instanceManagerName"`
					} `json:"status"`
				} `json:"items"`
			}
			if err := json.Unmarshal([]byte(lhReplicasRes.Stdout), &list); err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn replicas: %v", err))
			} else {
				for _, item := range list.Items {
					if item.Spec.VolumeName == "" {
						continue
					}
					dataPath := ""
					diskPath := strings.TrimRight(item.Spec.DiskPath, "/")
					if diskPath != "" && item.Spec.DataDirectoryName != "" {
						dataPath = fmt.Sprintf("%s/replicas/%s", diskPath, item.Spec.DataDirectoryName)
					} else if diskPath != "" {
						dataPath = diskPath
					}
					replicasByVol[item.Spec.VolumeName] = append(replicasByVol[item.Spec.VolumeName], VMVolumeReplicaInfo{
						Name:                item.Metadata.Name,
						NodeID:              item.Spec.NodeID,
						DesireState:         item.Spec.DesireState,
						CurrentState:        item.Status.CurrentState,
						InstanceManagerName: item.Status.InstanceManagerName,
						DiskPath:            item.Spec.DiskPath,
						DataDirectoryName:   item.Spec.DataDirectoryName,
						DataPath:            dataPath,
						FailedAt:            item.Spec.FailedAt,
					})
				}
				for volName := range replicasByVol {
					sort.Slice(replicasByVol[volName], func(i, j int) bool {
						return replicasByVol[volName][i].NodeID < replicasByVol[volName][j].NodeID
					})
				}
			}
		}
	}

	type lhItem struct {
		Name             string
		State            string
		Robustness       string
		CurrentNodeID    string
		NumberOfReplicas int
		AccessMode       string
		DataEngine       string
		DataLocality     string
		Migratable       *bool
		Encrypted        bool
		ActualSize       int64
		BackingImage     string
		Frontend         string
		EngineImage      string
	}
	lhByName := map[string]lhItem{}
	lhByPVC := map[string]lhItem{}
	if hasPVCVolume {
		if lhVolsRes.Err != nil && strings.TrimSpace(lhVolsRes.Stdout) == "" {
			if !common.IsMissingResourceErr(lhVolsRes.Stderr, lhVolsRes.Err) {
				report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn volumes: %s", common.FormatKubectlErr(lhVolsRes.Err, lhVolsRes.Stderr)))
			}
		} else if strings.TrimSpace(lhVolsRes.Stdout) != "" {
			var list struct {
				Items []struct {
					Metadata struct {
						Name string `json:"name"`
					} `json:"metadata"`
					Spec struct {
						NumberOfReplicas int    `json:"numberOfReplicas"`
						AccessMode       string `json:"accessMode"`
						DataEngine       string `json:"dataEngine"`
						DataLocality     string `json:"dataLocality"`
						Migratable       *bool  `json:"migratable"`
						Encrypted        bool   `json:"encrypted"`
						BackingImage     string `json:"backingImage"`
						Frontend         string `json:"frontend"`
						Image            string `json:"image"`
					} `json:"spec"`
					Status struct {
						State            string `json:"state"`
						Robustness       string `json:"robustness"`
						CurrentNodeID    string `json:"currentNodeID"`
						ActualSize       int64  `json:"actualSize"`
						CurrentImage     string `json:"currentImage"`
						KubernetesStatus struct {
							Namespace string `json:"namespace"`
							PVCName   string `json:"pvcName"`
						} `json:"kubernetesStatus"`
					} `json:"status"`
				} `json:"items"`
			}
			if err := json.Unmarshal([]byte(lhVolsRes.Stdout), &list); err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn volumes: %v", err))
			} else {
				for _, item := range list.Items {
					engImg := item.Status.CurrentImage
					if engImg == "" {
						engImg = item.Spec.Image
					}
					lh := lhItem{
						Name:             item.Metadata.Name,
						State:            item.Status.State,
						Robustness:       item.Status.Robustness,
						CurrentNodeID:    item.Status.CurrentNodeID,
						NumberOfReplicas: item.Spec.NumberOfReplicas,
						AccessMode:       item.Spec.AccessMode,
						DataEngine:       item.Spec.DataEngine,
						DataLocality:     item.Spec.DataLocality,
						Migratable:       item.Spec.Migratable,
						Encrypted:        item.Spec.Encrypted,
						ActualSize:       item.Status.ActualSize,
						BackingImage:     item.Spec.BackingImage,
						Frontend:         item.Spec.Frontend,
						EngineImage:      engImg,
					}
					lhByName[lh.Name] = lh
					if item.Status.KubernetesStatus.Namespace == namespace && item.Status.KubernetesStatus.PVCName != "" {
						lhByPVC[item.Status.KubernetesStatus.PVCName] = lh
					}
				}
			}
		}
	}

	for _, vs := range volSpecs {
		chain := VMVolumeChain{DiskName: vs.Name, SourceType: "other"}
		switch {
		case vs.PersistentVolumeClaim != nil:
			chain.SourceType = "pvc"
			chain.PVCName = vs.PersistentVolumeClaim.ClaimName
		case vs.DataVolume != nil:
			chain.SourceType = "dataVolume"
			chain.PVCName = vs.DataVolume.Name
		case vs.ContainerDisk != nil:
			chain.SourceType = "containerDisk"
		case vs.CloudInitNoCloud != nil || vs.CloudInitConfigDrive != nil:
			chain.SourceType = "cloudInit"
		}

		if chain.PVCName != "" {
			pvcNames[chain.PVCName] = struct{}{}
			if pvcQuerySucceeded {
				if pvc, ok := pvcMap[chain.PVCName]; ok {
					chain.PVCPhase = pvc.Phase
					chain.StorageClass = pvc.StorageClass
					chain.Capacity = pvc.Capacity
					chain.PVName = pvc.VolumeName
				} else {
					chain.PVCPhase = "Missing"
					report.Findings = append(report.Findings, common.Finding{
						Severity:   common.SeverityCritical,
						Category:   "storage",
						Resource:   fmt.Sprintf("pvc/%s/%s", namespace, chain.PVCName),
						Title:      fmt.Sprintf("Referenced PVC %s not found", chain.PVCName),
						Message:    fmt.Sprintf("VM disk %q references PVC %s/%s which does not exist.", chain.DiskName, namespace, chain.PVCName),
						Suggestion: "Verify whether the PVC was deleted or failed to be created from volumeClaimTemplates.",
					})
				}
			} else {
				chain.PVCPhase = "Unknown"
			}

			if chain.StorageClass != "" {
				if img, ok := vmImageBySC[chain.StorageClass]; ok {
					imgCopy := img
					chain.VMImage = &imgCopy
				} else if bi := scBackingImage[chain.StorageClass]; bi != "" {
					// VirtualMachineImage CR may live in an uncollected namespace; still surface its backingImage
					chain.VMImage = &VMImageInfo{BackingImage: bi}
				}
			}

			if chain.PVCPhase != "" && chain.PVCPhase != "Bound" && chain.PVCPhase != "Missing" && chain.PVCPhase != "Unknown" {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityCritical,
					Category:   "storage",
					Resource:   fmt.Sprintf("pvc/%s/%s", namespace, chain.PVCName),
					Title:      fmt.Sprintf("PVC %s is %s (not Bound)", chain.PVCName, chain.PVCPhase),
					Message:    fmt.Sprintf("VM disk %q cannot attach while PVC phase is %s.", chain.DiskName, chain.PVCPhase),
					Suggestion: "Check StorageClass, Longhorn CSI provisioner logs, and PVC events.",
				})
			}

			var lh lhItem
			var foundLH bool
			if chain.PVName != "" {
				lh, foundLH = lhByName[chain.PVName]
			}
			if !foundLH {
				lh, foundLH = lhByPVC[chain.PVCName]
			}
			if !foundLH && chain.StorageClass != "" && !strings.Contains(strings.ToLower(chain.StorageClass), "longhorn") {
				chain.IsThirdPartyCSI = true
			}
			if foundLH {
				chain.LonghornVolumeName = lh.Name
				chain.LonghornState = lh.State
				chain.LonghornRobustness = lh.Robustness
				chain.CurrentNodeID = lh.CurrentNodeID
				chain.NumberOfReplicas = lh.NumberOfReplicas
				chain.AccessMode = lh.AccessMode
				chain.DataEngine = lh.DataEngine
				chain.DataLocality = lh.DataLocality
				chain.Migratable = lh.Migratable
				chain.Encrypted = lh.Encrypted
				chain.ActualSize = lh.ActualSize
				chain.BackingImage = lh.BackingImage
				chain.Frontend = lh.Frontend
				chain.EngineImage = lh.EngineImage
				if reps := replicasByVol[lh.Name]; len(reps) > 0 {
					chain.Replicas = reps
				}
				if chain.VMImage == nil && lh.BackingImage != "" {
					chain.VMImage = &VMImageInfo{BackingImage: lh.BackingImage}
				}

				rob := strings.ToLower(lh.Robustness)
				if rob == "faulted" {
					report.Findings = append(report.Findings, common.Finding{
						Severity:   common.SeverityCritical,
						Category:   "storage",
						Resource:   "longhorn-volume/" + lh.Name,
						Title:      fmt.Sprintf("Attached Longhorn volume %s is Faulted", lh.Name),
						Message:    fmt.Sprintf("Disk %q (PVC %s) maps to faulted Longhorn volume %s.", chain.DiskName, chain.PVCName, lh.Name),
						Suggestion: "Check replicas and instance-manager logs in longhorn-system.",
					})
				} else if rob == "degraded" {
					report.Findings = append(report.Findings, common.Finding{
						Severity:   common.SeverityWarning,
						Category:   "storage",
						Resource:   "longhorn-volume/" + lh.Name,
						Title:      fmt.Sprintf("Attached Longhorn volume %s is Degraded", lh.Name),
						Message:    fmt.Sprintf("Disk %q (PVC %s) is running with degraded replicas on node %s.", chain.DiskName, chain.PVCName, common.DefaultString(lh.CurrentNodeID, "-")),
						Suggestion: "Check Longhorn node disk space and replica rebuild status.",
					})
				}
			}
		}

		data.Volumes = append(data.Volumes, chain)
	}
}
