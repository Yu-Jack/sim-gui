package network

import (
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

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
