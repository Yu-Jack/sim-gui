package admin

import (
	"context"
	"log"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
)

func (h *Handler) workspaceSummary(ctx context.Context, scoped *service.Service, ws model.Workspace) Workspace {
	summary := Workspace{Name: ws.Name, Versions: []Version{}}
	known := h.base != nil && h.base.Runtime != nil
	count := 0
	instances := make(map[string]int)
	for _, version := range ws.Versions {
		if version.Type == model.VersionTypeRuntime {
			continue
		}
		entry := Version{ID: version.ID}
		if known {
			name := scoped.InstanceName(ws.Name, version.ID)
			running, err := h.base.Runtime.Running(ctx, name)
			if err != nil {
				log.Printf("admin: simulator status unavailable: %v", err)
				known = false
			} else {
				entry.Running = &running
				if running {
					count++
					instances[name] = len(summary.Versions)
				}
			}
		}
		summary.Versions = append(summary.Versions, entry)
	}
	if !known {
		for i := range summary.Versions {
			summary.Versions[i].Running = nil
		}
		return summary
	}
	summary.RunningCount = &count
	provider, ok := h.base.Runtime.(simruntime.UsageProvider)
	if !ok || len(instances) == 0 {
		return summary
	}
	names := make([]string, 0, len(instances))
	for name := range instances {
		names = append(names, name)
	}
	usage, err := provider.Usage(ctx, names)
	if err != nil {
		log.Printf("admin: resource usage unavailable: %v", err)
		return summary
	}
	for name, index := range instances {
		if sample, ok := usage[name]; ok {
			cpu, memory := sample.CPUMillicores, sample.MemoryBytes
			summary.Versions[index].CPUMillicores, summary.Versions[index].MemoryBytes = &cpu, &memory
		}
	}
	return summary
}
