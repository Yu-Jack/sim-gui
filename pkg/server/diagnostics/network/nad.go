package network

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func analyzeNADs(raw string, cnSet map[string]bool, data *NetworkDiagnosticsData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string            `json:"name"`
				Namespace string            `json:"namespace"`
				Labels    map[string]string `json:"labels"`
			} `json:"metadata"`
			Spec struct {
				Config string `json:"config"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.NADsTotal = len(list.Items)
	for _, item := range list.Items {
		cn := item.Metadata.Labels["network.harvesterhci.io/clusternetwork"]
		var cfg struct {
			Type   string `json:"type"`
			Bridge string `json:"bridge"`
			Vlan   *int   `json:"vlan"`
		}
		valid := json.Unmarshal([]byte(item.Spec.Config), &cfg) == nil

		nad := NADInfo{
			Namespace:      item.Metadata.Namespace,
			Name:           item.Metadata.Name,
			ClusterNetwork: cn,
			CNIType:        cfg.Type,
			Bridge:         cfg.Bridge,
			VlanID:         cfg.Vlan,
			ValidConfig:    valid,
			Config:         strings.TrimSpace(item.Spec.Config),
		}
		data.NADs = append(data.NADs, nad)

		if !valid {
			data.Summary.NADsInvalid++
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "network",
				Resource:   fmt.Sprintf("nad/%s/%s", nad.Namespace, nad.Name),
				Title:      "NAD has invalid JSON spec.config",
				Message:    fmt.Sprintf("NetworkAttachmentDefinition %s/%s spec.config could not be parsed as JSON.", nad.Namespace, nad.Name),
				Suggestion: "Inspect spec.config on this NetworkAttachmentDefinition.",
			})
		}

		if cn != "" && cn != "mgmt" && len(cnSet) > 0 && !cnSet[cn] {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "network",
				Resource:   fmt.Sprintf("nad/%s/%s", nad.Namespace, nad.Name),
				Title:      fmt.Sprintf("NAD references missing ClusterNetwork %q", cn),
				Message:    fmt.Sprintf("NAD %s/%s labels clusterNetwork=%q, which does not exist.", nad.Namespace, nad.Name, cn),
				Suggestion: "Create the missing ClusterNetwork or update the NAD configuration.",
			})
		}
	}

	sort.Slice(data.NADs, func(i, j int) bool {
		if data.NADs[i].Namespace != data.NADs[j].Namespace {
			return data.NADs[i].Namespace < data.NADs[j].Namespace
		}
		return data.NADs[i].Name < data.NADs[j].Name
	})
	return nil
}
