package storage

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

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
