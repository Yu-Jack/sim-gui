package diagnostics

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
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
func RunNetworkDiagnostics(exec executor.Executor, version model.Version, workspaceName string) (*DiagnosticReport, error) {
	report := &DiagnosticReport{
		Module:        "network",
		Workspace:     workspaceName,
		VersionID:     version.ID,
		GeneratedAt:   time.Now().UTC(),
		Findings:      []Finding{},
		BundleContext: InspectBundleContext(version),
	}

	data := &NetworkDiagnosticsData{
		ClusterNetworks: []ClusterNetworkInfo{},
		VlanConfigs:     []VlanConfigInfo{},
		VlanStatuses:    []VlanStatusInfo{},
		NADs:            []NADInfo{},
	}

	type kubectlResult struct {
		stdout string
		stderr string
		err    error
	}

	var (
		nodesRes      kubectlResult
		namespacesRes kubectlResult
		cnRes         kubectlResult
		vcRes         kubectlResult
		vsRes         kubectlResult
		nadsRes       kubectlResult
	)

	var wg sync.WaitGroup
	run := func(dst *kubectlResult, args ...string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dst.stdout, dst.stderr, dst.err = utils.ExecKubectl(exec, args...)
		}()
	}

	run(&nodesRes, "get", "nodes", "-o", "json")
	run(&namespacesRes, "get", "namespaces", "-o", "json")
	run(&cnRes, "get", "clusternetworks.network.harvesterhci.io", "-o", "json")
	run(&vcRes, "get", "vlanconfigs.network.harvesterhci.io", "-o", "json")
	run(&vsRes, "get", "vlanstatuses.network.harvesterhci.io", "-o", "json")
	run(&nadsRes, "get", "network-attachment-definitions.k8s.cni.cncf.io", "-A", "-o", "json")
	wg.Wait()

	if nodesRes.err != nil && strings.TrimSpace(nodesRes.stdout) == "" {
		return nil, fmt.Errorf("failed to query cluster nodes (is the simulator running?): %s", formatKubectlErr(nodesRes.err, nodesRes.stderr))
	}

	if namespacesRes.err == nil && strings.TrimSpace(namespacesRes.stdout) != "" && report.BundleContext != nil {
		report.BundleContext.PopulateUncollectedNamespaces(parseNodeNames(namespacesRes.stdout))
	}

	nodeNames := parseNodeNames(nodesRes.stdout)
	data.Summary.NodesTotal = len(nodeNames)

	cnSet := map[string]bool{}
	if cnRes.err != nil && strings.TrimSpace(cnRes.stdout) == "" {
		if !isMissingResourceErr(cnRes.stderr, cnRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("clusternetworks: %s", formatKubectlErr(cnRes.err, cnRes.stderr)))
		}
	} else if err := analyzeClusterNetworks(cnRes.stdout, data, report, cnSet); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("clusternetworks: %v", err))
	}

	if vcRes.err != nil && strings.TrimSpace(vcRes.stdout) == "" {
		if !isMissingResourceErr(vcRes.stderr, vcRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("vlanconfigs: %s", formatKubectlErr(vcRes.err, vcRes.stderr)))
		}
	} else if err := analyzeVlanConfigs(vcRes.stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vlanconfigs: %v", err))
	}

	if vsRes.err != nil && strings.TrimSpace(vsRes.stdout) == "" {
		if !isMissingResourceErr(vsRes.stderr, vsRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("vlanstatuses: %s", formatKubectlErr(vsRes.err, vsRes.stderr)))
		}
	} else if err := analyzeVlanStatuses(vsRes.stdout, nodeNames, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vlanstatuses: %v", err))
	}

	if nadsRes.err != nil && strings.TrimSpace(nadsRes.stdout) == "" {
		if !isMissingResourceErr(nadsRes.stderr, nadsRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("nads: %s", formatKubectlErr(nadsRes.err, nadsRes.stderr)))
		}
	} else if err := analyzeNADs(nadsRes.stdout, cnSet, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("nads: %v", err))
	}

	sortFindings(report.Findings)
	report.Counts = countFindings(report.Findings)
	report.Status = computeHealthStatus(report.Counts)
	report.Data = data
	report.Summary = fmt.Sprintf(
		"%d ClusterNetworks, %d VlanConfigs, %d VlanStatuses (%d not ready), %d NADs (%d invalid) across %d nodes.",
		data.Summary.ClusterNetworksTotal, data.Summary.VlanConfigsTotal,
		data.Summary.VlanStatusesTotal, data.Summary.VlanStatusesNotReady,
		data.Summary.NADsTotal, data.Summary.NADsInvalid, data.Summary.NodesTotal,
	)

	return report, nil
}

func parseNodeNames(raw string) []string {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	names := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		names = append(names, item.Metadata.Name)
	}
	sort.Strings(names)
	return names
}

func analyzeClusterNetworks(raw string, data *NetworkDiagnosticsData, report *DiagnosticReport, cnSet map[string]bool) error {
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
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityCritical,
				Category:   "network",
				Resource:   "clusternetwork/" + cn.Name,
				Title:      fmt.Sprintf("ClusterNetwork %s is NotReady", cn.Name),
				Message:    defaultString(cn.Message, "ClusterNetwork Ready condition is False"),
				Suggestion: "Check harvester-network-controller pods and VlanConfig/VlanStatus resources.",
			})
		}
	}

	sort.Slice(data.ClusterNetworks, func(i, j int) bool { return data.ClusterNetworks[i].Name < data.ClusterNetworks[j].Name })
	return nil
}

func analyzeVlanConfigs(raw string, data *NetworkDiagnosticsData, report *DiagnosticReport) error {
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
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityWarning,
				Category:   "network",
				Resource:   "vlanconfig/" + vc.Name,
				Title:      fmt.Sprintf("VlanConfig %s failed to apply", vc.Name),
				Message:    defaultString(vc.Message, "VlanConfig Applied/Ready condition is False"),
				Suggestion: "Check harvester-network-controller daemonset logs on target nodes.",
			})
		}
	}

	sort.Slice(data.VlanConfigs, func(i, j int) bool { return data.VlanConfigs[i].Name < data.VlanConfigs[j].Name })
	return nil
}

func analyzeVlanStatuses(raw string, nodeNames []string, data *NetworkDiagnosticsData, report *DiagnosticReport) error {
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
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityCritical,
				Category:   "network",
				Resource:   fmt.Sprintf("vlanstatus/%s", vs.Name),
				Title:      fmt.Sprintf("VlanStatus on node %s (%s) is NotReady", vs.Node, vs.ClusterNetwork),
				Message:    defaultString(vs.Message, "VlanStatus Ready condition is False"),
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
				report.Findings = append(report.Findings, Finding{
					Severity:   SeverityWarning,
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

func analyzeNADs(raw string, cnSet map[string]bool, data *NetworkDiagnosticsData, report *DiagnosticReport) error {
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
		}
		data.NADs = append(data.NADs, nad)

		if !valid {
			data.Summary.NADsInvalid++
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityWarning,
				Category:   "network",
				Resource:   fmt.Sprintf("nad/%s/%s", nad.Namespace, nad.Name),
				Title:      "NAD has invalid JSON spec.config",
				Message:    fmt.Sprintf("NetworkAttachmentDefinition %s/%s spec.config could not be parsed as JSON.", nad.Namespace, nad.Name),
				Suggestion: "Inspect spec.config on this NetworkAttachmentDefinition.",
			})
		}

		if cn != "" && cn != "mgmt" && len(cnSet) > 0 && !cnSet[cn] {
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityCritical,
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
