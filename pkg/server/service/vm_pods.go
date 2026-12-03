package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	"gopkg.in/yaml.v3"
)

type PodInfo struct {
	Name         string `json:"name"`
	CreationTime string `json:"creationTime"`
}

type MigrationInfo struct {
	Name         string `json:"name"`
	CreationTime string `json:"creationTime"`
	SourcePod    string `json:"sourcePod"`
	TargetPod    string `json:"targetPod"`
	Yaml         string `json:"yaml"`
}

type VirtualMachinePodsResult struct {
	VMName     string          `json:"vmName"`
	Pods       []PodInfo       `json:"pods"`
	Migrations []MigrationInfo `json:"migrations"`
	Error      string          `json:"error,omitempty"`
}

type podList struct {
	Items []struct {
		Metadata struct {
			Name              string            `yaml:"name"`
			Labels            map[string]string `yaml:"labels"`
			CreationTimestamp string            `yaml:"creationTimestamp"`
		} `yaml:"metadata"`
	} `yaml:"items"`
}

// GetVMPods returns the virt-launcher pods (newest first) and VMIM history of a VirtualMachine.
func (s *Service) GetVMPods(ctx context.Context, workspaceName, versionID, namespace, vmName string) VirtualMachinePodsResult {
	fail := func(format string, args ...any) VirtualMachinePodsResult {
		return VirtualMachinePodsResult{VMName: vmName, Error: fmt.Sprintf(format, args...)}
	}

	exec, err := s.GetExecutorContext(ctx, workspaceName, versionID)
	if err != nil {
		return fail("Failed to get executor: %v", err)
	}

	_, stderr, err := utils.ExecKubectl(exec, "get", "virtualmachine", vmName, "-n", namespace, "-o", "yaml")
	if err != nil || stderr != "" {
		return fail("VirtualMachine '%s' not found in namespace '%s'", vmName, namespace)
	}

	// kubectl get pods also returns terminated pods, which are needed for migration history.
	podsYAML, stderr, err := utils.ExecKubectl(exec, "get", "pods", "-n", namespace, "-l", fmt.Sprintf("harvesterhci.io/vmName=%s", vmName), "-o", "yaml")
	if err != nil {
		return fail("Failed to get pods for VM: %v", err)
	}
	if stderr != "" {
		return fail("Failed to list pods: %s", stderr)
	}

	var pl podList
	if err := yaml.Unmarshal([]byte(podsYAML), &pl); err != nil {
		return fail("Failed to parse pods: %v", err)
	}

	pods := make([]PodInfo, 0)
	for _, pod := range pl.Items {
		if pod.Metadata.Name != "" {
			pods = append(pods, PodInfo{Name: pod.Metadata.Name, CreationTime: pod.Metadata.CreationTimestamp})
		}
	}

	// Fall back to name-prefix matching when the label selector finds nothing.
	if len(pods) == 0 {
		allPodsYAML, _, err := utils.ExecKubectl(exec, "get", "pods", "-n", namespace, "-o", "yaml")
		if err == nil {
			var all podList
			if err := yaml.Unmarshal([]byte(allPodsYAML), &all); err == nil {
				for _, pod := range all.Items {
					if strings.HasPrefix(pod.Metadata.Name, vmName+"-") {
						pods = append(pods, PodInfo{Name: pod.Metadata.Name, CreationTime: pod.Metadata.CreationTimestamp})
					}
				}
			}
		}
	}

	sort.Slice(pods, func(i, j int) bool {
		ti, errI := time.Parse(time.RFC3339, pods[i].CreationTime)
		tj, errJ := time.Parse(time.RFC3339, pods[j].CreationTime)
		if errI != nil || errJ != nil {
			return false
		}
		return ti.After(tj)
	})

	// Parse individual YAMLs directly from the list response instead of making N+1 kubectl calls.
	migrationsYAML, _, err := utils.ExecKubectl(exec, "get", "virtualmachineinstancemigrations", "-n", namespace, "-l", fmt.Sprintf("kubevirt.io/vmi-name=%s", vmName), "-o", "yaml")
	migrations := make([]MigrationInfo, 0)
	if err == nil && strings.TrimSpace(migrationsYAML) != "" {
		if parsed, parseErr := parseMigrationsFromListYAML(migrationsYAML); parseErr == nil {
			migrations = parsed
		}
	}

	sort.Slice(migrations, func(i, j int) bool {
		ti, errI := time.Parse(time.RFC3339, migrations[i].CreationTime)
		tj, errJ := time.Parse(time.RFC3339, migrations[j].CreationTime)
		if errI != nil || errJ != nil {
			return false
		}
		return ti.After(tj)
	})

	return VirtualMachinePodsResult{VMName: vmName, Pods: pods, Migrations: migrations}
}

func parseMigrationsFromListYAML(listYAML string) ([]MigrationInfo, error) {
	var rawList struct {
		Items []yaml.Node `yaml:"items"`
	}
	if err := yaml.Unmarshal([]byte(listYAML), &rawList); err != nil {
		return nil, err
	}

	type migrationItem struct {
		Metadata struct {
			Name              string `yaml:"name"`
			CreationTimestamp string `yaml:"creationTimestamp"`
		} `yaml:"metadata"`
		Status struct {
			MigrationState struct {
				SourcePod string `yaml:"sourcePod"`
				TargetPod string `yaml:"targetPod"`
			} `yaml:"migrationState"`
		} `yaml:"status"`
	}

	migrations := make([]MigrationInfo, 0, len(rawList.Items))
	for i := range rawList.Items {
		var mig migrationItem
		if err := rawList.Items[i].Decode(&mig); err != nil || mig.Metadata.Name == "" {
			continue
		}
		itemBytes, err := yaml.Marshal(&rawList.Items[i])
		if err != nil {
			continue
		}
		migrations = append(migrations, MigrationInfo{
			Name:         mig.Metadata.Name,
			CreationTime: mig.Metadata.CreationTimestamp,
			SourcePod:    mig.Status.MigrationState.SourcePod,
			TargetPod:    mig.Status.MigrationState.TargetPod,
			Yaml:         string(itemBytes),
		})
	}
	return migrations, nil
}
