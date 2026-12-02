package storage

import (
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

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
