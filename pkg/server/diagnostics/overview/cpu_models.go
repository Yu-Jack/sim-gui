package overview

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

const (
	// cpuModelNodeLabelPrefix is set to "true" by the KubeVirt node-labeller for
	// every named CPU model a node can run; virt-launcher pods of a VM using a
	// named model get a matching nodeSelector.
	cpuModelNodeLabelPrefix = "cpu-model.node.kubevirt.io/"
	maxCPUModelVMNames      = 10
)

// isNamedCPUModel reports whether model produces a cpu-model.node.kubevirt.io
// nodeSelector. host-model and host-passthrough are resolved per node instead.
func isNamedCPUModel(model string) bool {
	switch model {
	case "", "host-model", "host-passthrough":
		return false
	}
	return true
}

// analyzeCPUModels checks each named CPU model in use (the KubeVirt cluster
// default and any explicit VM spec.template.spec.domain.cpu.model) against the
// node cpu-model labels, so a default model that no node supports any more
// (e.g. after an OS/kernel upgrade dropped CPU features) is reported directly.
func analyzeCPUModels(nodesRaw, vmsRaw, defaultModel string, data *OverviewData, report *common.DiagnosticReport) error {
	data.KubeVirtCPUModel = defaultModel

	var nodes common.KubeList[struct {
		Metadata common.KubeObjectMeta `json:"metadata"`
	}]
	if err := json.Unmarshal([]byte(nodesRaw), &nodes); err != nil {
		return fmt.Errorf("nodes: %w", err)
	}

	var vms common.KubeList[common.VirtualMachineResource]
	if strings.TrimSpace(vmsRaw) != "" {
		if err := json.Unmarshal([]byte(vmsRaw), &vms); err != nil {
			return fmt.Errorf("virtualmachines: %w", err)
		}
	}

	usage := map[string]*CPUModelCompatibility{}
	get := func(model string) *CPUModelCompatibility {
		if c, ok := usage[model]; ok {
			return c
		}
		// Non-nil slices so JSON always emits arrays (never null) for the UI.
		c := &CPUModelCompatibility{
			Model:            model,
			IsDefault:        model == defaultModel,
			SupportedNodes:   []string{},
			UnsupportedNodes: []string{},
			VMNames:          []string{},
		}
		usage[model] = c
		return c
	}
	if isNamedCPUModel(defaultModel) {
		get(defaultModel)
	}
	for _, vm := range vms.Items {
		model := vm.Spec.Template.Spec.Domain.CPU.Model
		if model == "" {
			model = defaultModel
		}
		if !isNamedCPUModel(model) {
			continue
		}
		c := get(model)
		c.VMs++
		if len(c.VMNames) < maxCPUModelVMNames {
			c.VMNames = append(c.VMNames, vm.Metadata.Namespace+"/"+vm.Metadata.Name)
		}
	}
	if len(usage) == 0 {
		return nil
	}

	labelledNodes := 0
	for _, n := range nodes.Items {
		hasCPULabels := false
		for k := range n.Metadata.Labels {
			if strings.HasPrefix(k, cpuModelNodeLabelPrefix) {
				hasCPULabels = true
				break
			}
		}
		if hasCPULabels {
			labelledNodes++
		}
		for model, c := range usage {
			if n.Metadata.Labels[cpuModelNodeLabelPrefix+model] == "true" {
				c.SupportedNodes = append(c.SupportedNodes, n.Metadata.Name)
			} else {
				c.UnsupportedNodes = append(c.UnsupportedNodes, n.Metadata.Name)
			}
		}
	}

	models := make([]CPUModelCompatibility, 0, len(usage))
	for _, c := range usage {
		sort.Strings(c.SupportedNodes)
		sort.Strings(c.UnsupportedNodes)
		models = append(models, *c)
	}
	sort.Slice(models, func(i, j int) bool {
		if models[i].IsDefault != models[j].IsDefault {
			return models[i].IsDefault
		}
		return models[i].Model < models[j].Model
	})
	data.CPUModels = models

	if labelledNodes == 0 {
		report.Warnings = append(report.Warnings,
			"cpu models: no node has cpu-model.node.kubevirt.io/* labels; CPU model compatibility could not be evaluated")
		return nil
	}

	for _, c := range models {
		if len(c.UnsupportedNodes) == 0 {
			continue
		}
		report.Findings = append(report.Findings, cpuModelFinding(c, len(nodes.Items)))
	}
	return nil
}

func cpuModelFinding(c CPUModelCompatibility, nodesTotal int) common.Finding {
	kind := "VM CPU model"
	vmScope := "VMs set it explicitly"
	if c.IsDefault {
		kind = "Cluster default CPU model"
		vmScope = "VMs use it (explicitly or via the KubeVirt default)"
	}

	severity := common.SeverityInfo
	switch {
	case len(c.SupportedNodes) == 0 && c.VMs > 0:
		severity = common.SeverityCritical
	case c.VMs > 0:
		severity = common.SeverityWarning
	}

	msg := fmt.Sprintf("%d/%d nodes support %s; %d %s. Unsupported nodes: %s.",
		len(c.SupportedNodes), nodesTotal, c.Model, c.VMs, vmScope, strings.Join(c.UnsupportedNodes, ", "))
	if len(c.VMNames) > 0 {
		more := ""
		if c.VMs > len(c.VMNames) {
			more = fmt.Sprintf(" (+%d more)", c.VMs-len(c.VMNames))
		}
		msg += " Affected VMs: " + strings.Join(c.VMNames, ", ") + more + "."
	}

	suggestion := "virt-launcher pods of these VMs require node label " + cpuModelNodeLabelPrefix + c.Model +
		"=true, so they cannot be scheduled or live-migrated to unsupported nodes. Compare cpu-model/cpu-feature node labels across versions (an OS/kernel upgrade can drop CPU features such as hle/rtm)"
	if c.IsDefault {
		suggestion += ", or change KubeVirt spec.configuration.cpuModel to a model every node supports."
	} else {
		suggestion += ", or change the VM's spec.template.spec.domain.cpu.model."
	}

	return common.Finding{
		Severity:   severity,
		Category:   "cpu-model",
		Resource:   "cpu-model/" + c.Model,
		Title:      fmt.Sprintf("%s %s is supported by %d/%d nodes (%d VMs affected)", kind, c.Model, len(c.SupportedNodes), nodesTotal, c.VMs),
		Message:    msg,
		Suggestion: suggestion,
	}
}
