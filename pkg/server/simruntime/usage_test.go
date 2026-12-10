package simruntime

import (
	"testing"

	"github.com/docker/docker/api/types/container"
)

func TestUsageFromDockerStats(t *testing.T) {
	stats := &container.StatsResponse{}
	stats.CPUStats.CPUUsage.TotalUsage, stats.PreCPUStats.CPUUsage.TotalUsage = 2_000_000, 1_000_000
	stats.CPUStats.SystemUsage, stats.PreCPUStats.SystemUsage = 40_000_000, 20_000_000
	stats.CPUStats.OnlineCPUs = 4
	stats.MemoryStats.Usage = 300
	stats.MemoryStats.Stats = map[string]uint64{"inactive_file": 100}
	usage, ok := usageFromDockerStats(stats)
	if !ok || usage.CPUMillicores != 200 || usage.MemoryBytes != 200 {
		t.Fatalf("unexpected usage: %+v ok=%v", usage, ok)
	}
	stats.PreCPUStats.SystemUsage = stats.CPUStats.SystemUsage
	if _, ok := usageFromDockerStats(stats); ok {
		t.Fatal("a missing previous sample must be unknown, not zero")
	}
}
