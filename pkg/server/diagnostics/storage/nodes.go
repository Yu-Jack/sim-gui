package storage

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

type lhCond struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// lhConds accepts both the legacy map form (keyed by condition type) and the
// array form emitted by newer Longhorn versions.
type lhConds map[string]lhCond

func (c *lhConds) UnmarshalJSON(b []byte) error {
	trimmed := strings.TrimSpace(string(b))
	if trimmed == "null" {
		*c = nil
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var arr []lhCond
		if err := json.Unmarshal(b, &arr); err != nil {
			return err
		}
		m := make(lhConds, len(arr))
		for _, cond := range arr {
			m[cond.Type] = cond
		}
		*c = m
		return nil
	}
	var m map[string]lhCond
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	*c = m
	return nil
}

func analyzeLonghornNodes(raw string, data *StorageDiagnosticsData, report *common.DiagnosticReport) error {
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
				Conditions lhConds `json:"conditions"`
				DiskStatus map[string]struct {
					StorageMaximum   int64   `json:"storageMaximum"`
					StorageAvailable int64   `json:"storageAvailable"`
					StorageScheduled int64   `json:"storageScheduled"`
					Conditions       lhConds `json:"conditions"`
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
