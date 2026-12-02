package network

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func analyzeClusterNetworks(raw string, data *NetworkDiagnosticsData, report *common.DiagnosticReport, cnSet map[string]bool) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name        string            `json:"name"`
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
			Status struct {
				Conditions []struct {
					Type    string `json:"type"`
					Status  string `json:"status"`
					Message string `json:"message"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.ClusterNetworksTotal = len(list.Items)
	for _, item := range list.Items {
		cnSet[item.Metadata.Name] = true
		ready := true
		msg := ""
		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				ready = strings.EqualFold(c.Status, "True")
				msg = c.Message
			}
		}

		cn := ClusterNetworkInfo{
			Name:        item.Metadata.Name,
			Ready:       ready,
			Message:     msg,
			Description: item.Metadata.Annotations["field.cattle.io/description"],
		}
		data.ClusterNetworks = append(data.ClusterNetworks, cn)

		if !ready {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "network",
				Resource:   "clusternetwork/" + cn.Name,
				Title:      fmt.Sprintf("ClusterNetwork %s is NotReady", cn.Name),
				Message:    common.DefaultString(cn.Message, "ClusterNetwork Ready condition is False"),
				Suggestion: "Check harvester-network-controller pods and VlanConfig/VlanStatus resources.",
			})
		}
	}

	sort.Slice(data.ClusterNetworks, func(i, j int) bool { return data.ClusterNetworks[i].Name < data.ClusterNetworks[j].Name })
	return nil
}

func analyzeVlanConfigs(raw string, data *NetworkDiagnosticsData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				ClusterNetwork string            `json:"clusterNetwork"`
				NodeSelector   map[string]string `json:"nodeSelector"`
				Uplink         struct {
					NICs        []string `json:"nics"`
					BondOptions *struct {
						Mode string `json:"mode"`
					} `json:"bondOptions"`
					LinkAttributes *struct {
						MTU int `json:"mtu"`
					} `json:"linkAttributes"`
				} `json:"uplink"`
			} `json:"spec"`
			Status struct {
				Conditions []struct {
					Type    string `json:"type"`
					Status  string `json:"status"`
					Message string `json:"message"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.VlanConfigsTotal = len(list.Items)
	for _, item := range list.Items {
		applied := true
		msg := ""
		for _, c := range item.Status.Conditions {
			if c.Type == "Applied" || c.Type == "Ready" {
				if strings.EqualFold(c.Status, "False") {
					applied = false
					msg = c.Message
				}
			}
		}

		bondMode := ""
		if item.Spec.Uplink.BondOptions != nil {
			bondMode = item.Spec.Uplink.BondOptions.Mode
		}
		mtu := 0
		if item.Spec.Uplink.LinkAttributes != nil {
			mtu = item.Spec.Uplink.LinkAttributes.MTU
		}

		vc := VlanConfigInfo{
			Name:           item.Metadata.Name,
			ClusterNetwork: item.Spec.ClusterNetwork,
			NodeSelector:   item.Spec.NodeSelector,
			UplinkNICs:     item.Spec.Uplink.NICs,
			BondMode:       bondMode,
			MTU:            mtu,
			Applied:        applied,
			Message:        msg,
		}
		data.VlanConfigs = append(data.VlanConfigs, vc)

		if !applied {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "network",
				Resource:   "vlanconfig/" + vc.Name,
				Title:      fmt.Sprintf("VlanConfig %s failed to apply", vc.Name),
				Message:    common.DefaultString(vc.Message, "VlanConfig Applied/Ready condition is False"),
				Suggestion: "Check harvester-network-controller daemonset logs on target nodes.",
			})
		}
	}

	sort.Slice(data.VlanConfigs, func(i, j int) bool { return data.VlanConfigs[i].Name < data.VlanConfigs[j].Name })
	return nil
}

func analyzeVlanStatuses(raw string, nodeNames []string, data *NetworkDiagnosticsData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Node           string `json:"node"`
				ClusterNetwork string `json:"clusterNetwork"`
				VlanConfig     string `json:"vlanConfig"`
				Conditions     []struct {
					Type    string `json:"type"`
					Status  string `json:"status"`
					Message string `json:"message"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.VlanStatusesTotal = len(list.Items)
	cnNodeCoverage := map[string]map[string]bool{}

	for _, item := range list.Items {
		ready := true
		msg := ""
		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				ready = strings.EqualFold(c.Status, "True")
				msg = c.Message
			}
		}

		vs := VlanStatusInfo{
			Name:           item.Metadata.Name,
			Node:           item.Status.Node,
			ClusterNetwork: item.Status.ClusterNetwork,
			VlanConfig:     item.Status.VlanConfig,
			Ready:          ready,
			Message:        msg,
		}
		data.VlanStatuses = append(data.VlanStatuses, vs)

		if vs.ClusterNetwork != "" && vs.Node != "" {
			if cnNodeCoverage[vs.ClusterNetwork] == nil {
				cnNodeCoverage[vs.ClusterNetwork] = map[string]bool{}
			}
			cnNodeCoverage[vs.ClusterNetwork][vs.Node] = true
		}

		if !ready {
			data.Summary.VlanStatusesNotReady++
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "network",
				Resource:   fmt.Sprintf("vlanstatus/%s", vs.Name),
				Title:      fmt.Sprintf("VlanStatus on node %s (%s) is NotReady", vs.Node, vs.ClusterNetwork),
				Message:    common.DefaultString(vs.Message, "VlanStatus Ready condition is False"),
				Suggestion: fmt.Sprintf("Check physical NIC link state and harvester-network-controller logs on node %s.", vs.Node),
			})
		}
	}

	// Check if any ClusterNetwork has partial node coverage (common live migration blocker!)
	if len(nodeNames) > 1 {
		for cn, covered := range cnNodeCoverage {
			var missing []string
			for _, n := range nodeNames {
				if !covered[n] {
					missing = append(missing, n)
				}
			}
			if len(missing) > 0 {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityWarning,
					Category:   "network",
					Resource:   "clusternetwork/" + cn,
					Title:      fmt.Sprintf("ClusterNetwork %s missing VlanStatus on %d node(s)", cn, len(missing)),
					Message:    fmt.Sprintf("Nodes without VlanStatus for %s: %s", cn, strings.Join(missing, ", ")),
					Suggestion: "VMs attached to this ClusterNetwork cannot live-migrate to nodes missing its VlanConfig/VlanStatus.",
				})
			}
		}
	}

	sort.Slice(data.VlanStatuses, func(i, j int) bool {
		if data.VlanStatuses[i].ClusterNetwork != data.VlanStatuses[j].ClusterNetwork {
			return data.VlanStatuses[i].ClusterNetwork < data.VlanStatuses[j].ClusterNetwork
		}
		return data.VlanStatuses[i].Node < data.VlanStatuses[j].Node
	})
	return nil
}
