package vm

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

func ListVMInventory(exec executor.Executor) (*VMInventory, error) {
	stdout, stderr, err := utils.ExecKubectl(exec, "get", "virtualmachines.kubevirt.io", "-A", "-o", "json")
	if err != nil && strings.TrimSpace(stdout) == "" {
		if common.IsMissingResourceErr(stderr, err) {
			return &VMInventory{
				Namespaces:     []string{},
				VMsByNamespace: map[string][]string{},
			}, nil
		}
		return nil, fmt.Errorf("failed to list VirtualMachines: %s", common.FormatKubectlErr(err, stderr))
	}

	var list struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(stdout), &list); err != nil {
		return nil, fmt.Errorf("failed to parse VirtualMachine list: %w", err)
	}

	vmsByNS := map[string][]string{}
	for _, item := range list.Items {
		if item.Metadata.Namespace == "" || item.Metadata.Name == "" {
			continue
		}
		vmsByNS[item.Metadata.Namespace] = append(vmsByNS[item.Metadata.Namespace], item.Metadata.Name)
	}

	namespaces := make([]string, 0, len(vmsByNS))
	for ns := range vmsByNS {
		sort.Strings(vmsByNS[ns])
		namespaces = append(namespaces, ns)
	}
	sort.Strings(namespaces)

	return &VMInventory{
		Namespaces:     namespaces,
		VMsByNamespace: vmsByNS,
	}, nil
}

// ListMigrationVMInventory queries all VirtualMachineInstanceMigrations across all namespaces
// and returns only namespaces and VM names that have at least one migration record.
func ListMigrationVMInventory(exec executor.Executor) (*VMInventory, error) {
	stdout, stderr, err := utils.ExecKubectl(exec, "get", "virtualmachineinstancemigrations.kubevirt.io", "-A", "-o", "json")
	if err != nil && strings.TrimSpace(stdout) == "" {
		if common.IsMissingResourceErr(stderr, err) {
			return &VMInventory{
				Namespaces:     []string{},
				VMsByNamespace: map[string][]string{},
			}, nil
		}
		return nil, fmt.Errorf("failed to list VirtualMachineInstanceMigrations: %s", common.FormatKubectlErr(err, stderr))
	}

	var list struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				VMIName string `json:"vmiName"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(stdout), &list); err != nil {
		return nil, fmt.Errorf("failed to parse VirtualMachineInstanceMigration list: %w", err)
	}

	seen := map[string]map[string]struct{}{}
	for _, item := range list.Items {
		ns := item.Metadata.Namespace
		vm := item.Spec.VMIName
		if ns == "" || vm == "" {
			continue
		}
		if seen[ns] == nil {
			seen[ns] = map[string]struct{}{}
		}
		seen[ns][vm] = struct{}{}
	}

	namespaces := make([]string, 0, len(seen))
	vmsByNS := make(map[string][]string, len(seen))
	for ns, vmSet := range seen {
		namespaces = append(namespaces, ns)
		vms := make([]string, 0, len(vmSet))
		for vm := range vmSet {
			vms = append(vms, vm)
		}
		sort.Strings(vms)
		vmsByNS[ns] = vms
	}
	sort.Strings(namespaces)

	return &VMInventory{
		Namespaces:      namespaces,
		VMsByNamespace:  vmsByNS,
		TotalMigrations: len(list.Items),
	}, nil
}

// RunVMInspector inspects a single VirtualMachine end-to-end across VM, VMI,
// virt-launcher pods, migrations, PVC -> PV -> Longhorn Volume chain, NAD networks, and events.
