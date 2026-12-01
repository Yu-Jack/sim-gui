package network

import (
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type NetworkSummary struct {
	NodesTotal           int `json:"nodesTotal"`
	ClusterNetworksTotal int `json:"clusterNetworksTotal"`
	VlanConfigsTotal     int `json:"vlanConfigsTotal"`
	VlanStatusesTotal    int `json:"vlanStatusesTotal"`
	VlanStatusesNotReady int `json:"vlanStatusesNotReady"`
	NADsTotal            int `json:"nadsTotal"`
	NADsInvalid          int `json:"nadsInvalid"`
}

type ClusterNetworkInfo struct {
	Name        string `json:"name"`
	Ready       bool   `json:"ready"`
	Message     string `json:"message,omitempty"`
	Description string `json:"description,omitempty"`
}

type VlanConfigInfo struct {
	Name           string            `json:"name"`
	ClusterNetwork string            `json:"clusterNetwork"`
	NodeSelector   map[string]string `json:"nodeSelector,omitempty"`
	UplinkNICs     []string          `json:"uplinkNICs,omitempty"`
	BondMode       string            `json:"bondMode,omitempty"`
	MTU            int               `json:"mtu,omitempty"`
	Applied        bool              `json:"applied"`
	Message        string            `json:"message,omitempty"`
}

type VlanStatusInfo struct {
	Name           string `json:"name"`
	Node           string `json:"node"`
	ClusterNetwork string `json:"clusterNetwork"`
	VlanConfig     string `json:"vlanConfig,omitempty"`
	Ready          bool   `json:"ready"`
	Message        string `json:"message,omitempty"`
}

type NADInfo struct {
	Namespace      string `json:"namespace"`
	Name           string `json:"name"`
	ClusterNetwork string `json:"clusterNetwork,omitempty"`
	CNIType        string `json:"cniType,omitempty"`
	Bridge         string `json:"bridge,omitempty"`
	VlanID         *int   `json:"vlanID,omitempty"`
	ValidConfig    bool   `json:"validConfig"`
	Config         string `json:"config,omitempty"`
}

type NetworkDiagnosticsData struct {
	Summary         NetworkSummary       `json:"summary"`
	ClusterNetworks []ClusterNetworkInfo `json:"clusterNetworks"`
	VlanConfigs     []VlanConfigInfo     `json:"vlanConfigs"`
	VlanStatuses    []VlanStatusInfo     `json:"vlanStatuses"`
	NADs            []NADInfo            `json:"nads"`
}

// RunNetworkDiagnostics inspects Harvester ClusterNetworks, VlanConfigs, VlanStatuses,
// and Multus NetworkAttachmentDefinitions, checking node coverage and config consistency.
func RunNetworkDiagnostics(exec executor.Executor, version model.Version, workspaceName string) (*common.DiagnosticReport, error) {
	report := common.NewReport("network", workspaceName, version)

	data := &NetworkDiagnosticsData{
		ClusterNetworks: []ClusterNetworkInfo{},
		VlanConfigs:     []VlanConfigInfo{},
		VlanStatuses:    []VlanStatusInfo{},
		NADs:            []NADInfo{},
	}

	var (
		nodesRes      common.KubectlResult
		namespacesRes common.KubectlResult
		cnRes         common.KubectlResult
		vcRes         common.KubectlResult
		vsRes         common.KubectlResult
		nadsRes       common.KubectlResult
	)

	batch := common.NewKubectlBatch(exec)
	batch.Run(&nodesRes, "get", "nodes", "-o", "json")
	batch.Run(&namespacesRes, "get", "namespaces", "-o", "json")
	batch.Run(&cnRes, "get", "clusternetworks.network.harvesterhci.io", "-o", "json")
	batch.Run(&vcRes, "get", "vlanconfigs.network.harvesterhci.io", "-o", "json")
	batch.Run(&vsRes, "get", "vlanstatuses.network.harvesterhci.io", "-o", "json")
	batch.Run(&nadsRes, "get", "network-attachment-definitions.k8s.cni.cncf.io", "-A", "-o", "json")
	batch.Wait()

	if nodesRes.Err != nil && strings.TrimSpace(nodesRes.Stdout) == "" {
		return nil, fmt.Errorf("failed to query cluster nodes (is the simulator running?): %s", common.FormatKubectlErr(nodesRes.Err, nodesRes.Stderr))
	}

	if namespacesRes.Err == nil && strings.TrimSpace(namespacesRes.Stdout) != "" && report.BundleContext != nil {
		report.BundleContext.PopulateUncollectedNamespaces(common.ParseMetadataNames(namespacesRes.Stdout))
	}

	nodeNames := common.ParseMetadataNames(nodesRes.Stdout)
	data.Summary.NodesTotal = len(nodeNames)

	cnSet := map[string]bool{}
	if cnRes.Err != nil && strings.TrimSpace(cnRes.Stdout) == "" {
		if !common.IsMissingResourceErr(cnRes.Stderr, cnRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("clusternetworks: %s", common.FormatKubectlErr(cnRes.Err, cnRes.Stderr)))
		}
	} else if err := analyzeClusterNetworks(cnRes.Stdout, data, report, cnSet); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("clusternetworks: %v", err))
	}

	if vcRes.Err != nil && strings.TrimSpace(vcRes.Stdout) == "" {
		if !common.IsMissingResourceErr(vcRes.Stderr, vcRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("vlanconfigs: %s", common.FormatKubectlErr(vcRes.Err, vcRes.Stderr)))
		}
	} else if err := analyzeVlanConfigs(vcRes.Stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vlanconfigs: %v", err))
	}

	if vsRes.Err != nil && strings.TrimSpace(vsRes.Stdout) == "" {
		if !common.IsMissingResourceErr(vsRes.Stderr, vsRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("vlanstatuses: %s", common.FormatKubectlErr(vsRes.Err, vsRes.Stderr)))
		}
	} else if err := analyzeVlanStatuses(vsRes.Stdout, nodeNames, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vlanstatuses: %v", err))
	}

	if nadsRes.Err != nil && strings.TrimSpace(nadsRes.Stdout) == "" {
		if !common.IsMissingResourceErr(nadsRes.Stderr, nadsRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("nads: %s", common.FormatKubectlErr(nadsRes.Err, nadsRes.Stderr)))
		}
	} else if err := analyzeNADs(nadsRes.Stdout, cnSet, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("nads: %v", err))
	}

	common.FinalizeReport(report, data, fmt.Sprintf(
		"%d ClusterNetworks, %d VlanConfigs, %d VlanStatuses (%d not ready), %d NADs (%d invalid) across %d nodes.",
		data.Summary.ClusterNetworksTotal, data.Summary.VlanConfigsTotal,
		data.Summary.VlanStatusesTotal, data.Summary.VlanStatusesNotReady,
		data.Summary.NADsTotal, data.Summary.NADsInvalid, data.Summary.NodesTotal,
	))

	return report, nil
}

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
