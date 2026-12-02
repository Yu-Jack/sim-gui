package vm

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func linkVMNetworks(
	netSpecs []common.RawVMNetworkSpec,
	namespace string,
	nadsRes common.KubectlResult,
	data *VMInspectorData,
	report *common.DiagnosticReport,
) {
	type nadParsed struct {
		Bridge string
		VlanID *int
	}
	nadMap := map[string]nadParsed{}
	nadQuerySucceeded := false

	if nadsRes.Err != nil && strings.TrimSpace(nadsRes.Stdout) == "" {
		if !common.IsMissingResourceErr(nadsRes.Stderr, nadsRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("nads: %s", common.FormatKubectlErr(nadsRes.Err, nadsRes.Stderr)))
		}
	} else if strings.TrimSpace(nadsRes.Stdout) != "" {
		var list struct {
			Items []struct {
				Metadata struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
				} `json:"metadata"`
				Spec struct {
					Config string `json:"config"`
				} `json:"spec"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(nadsRes.Stdout), &list); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("nads: %v", err))
		} else {
			nadQuerySucceeded = true
			for _, item := range list.Items {
				var cfg struct {
					Bridge string `json:"bridge"`
					Vlan   *int   `json:"vlan"`
				}
				_ = json.Unmarshal([]byte(item.Spec.Config), &cfg)
				key := fmt.Sprintf("%s/%s", item.Metadata.Namespace, item.Metadata.Name)
				nadMap[key] = nadParsed{Bridge: cfg.Bridge, VlanID: cfg.Vlan}
			}
		}
	}

	ifaceByName := map[string]VMIInterfaceInfo{}
	for _, iface := range data.VMI.Interfaces {
		ifaceByName[iface.Name] = iface
	}

	for _, ns := range netSpecs {
		info := VMNetworkInfo{Name: ns.Name, Type: "pod"}
		if iface, ok := ifaceByName[ns.Name]; ok {
			info.MAC = iface.MAC
			info.IPAddress = iface.IPAddress
		}

		if ns.Multus != nil {
			info.Type = "multus"
			info.MultusNetworkName = ns.Multus.NetworkName
			lookupKey := ns.Multus.NetworkName
			if !strings.Contains(lookupKey, "/") {
				lookupKey = fmt.Sprintf("%s/%s", namespace, lookupKey)
			}
			if nadQuerySucceeded {
				nadNamespace := namespace
				if parts := strings.SplitN(lookupKey, "/", 2); len(parts) == 2 {
					nadNamespace = parts[0]
				}
				if nad, ok := nadMap[lookupKey]; ok {
					exists := true
					info.NADExists = &exists
					info.NADStatus = "found"
					info.Bridge = nad.Bridge
					info.VlanID = nad.VlanID
				} else if !report.BundleContext.IsNamespaceCollected(nadNamespace) {
					info.NADStatus = "not_collected"
					report.Findings = append(report.Findings, common.Finding{
						Severity:   common.SeverityInfo,
						Category:   "network",
						Resource:   "nad/" + lookupKey,
						Title:      fmt.Sprintf("NAD namespace %q was not collected in this support bundle", nadNamespace),
						Message:    fmt.Sprintf("VM network %q references Multus NAD %s, but namespace %q is not included in yamls/namespaced/ of this support bundle.", ns.Name, lookupKey, nadNamespace),
						Suggestion: fmt.Sprintf("Generate a support bundle with extra namespace %q selected, or verify the NAD on the live cluster.", nadNamespace),
					})
				} else {
					exists := false
					info.NADExists = &exists
					info.NADStatus = "missing"
					report.Findings = append(report.Findings, common.Finding{
						Severity:   common.SeverityCritical,
						Category:   "network",
						Resource:   "nad/" + lookupKey,
						Title:      fmt.Sprintf("Referenced NetworkAttachmentDefinition %s not found", lookupKey),
						Message:    fmt.Sprintf("VM network %q references Multus NAD %s which does not exist.", ns.Name, lookupKey),
						Suggestion: "Verify the NAD exists in the target namespace and matches a configured ClusterNetwork/VlanConfig.",
					})
				}
			}
		}

		data.Networks = append(data.Networks, info)
	}
}
