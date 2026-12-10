package simruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/docker/docker/api/types/container"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

// Usage is a simulator container's current resource consumption.
type Usage struct {
	CPUMillicores int64
	MemoryBytes   int64
}

// UsageProvider is implemented by runtimes that can report resource usage.
// Names without data are omitted from the result rather than reported as zero.
type UsageProvider interface {
	Usage(ctx context.Context, names []string) (map[string]Usage, error)
}

const dockerStatsConcurrency = 4

// Usage samples Docker container stats. Containers that cannot be sampled are omitted.
func (d *Docker) Usage(ctx context.Context, names []string) (map[string]Usage, error) {
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		result = make(map[string]Usage, len(names))
		sem    = make(chan struct{}, dockerStatsConcurrency)
	)
	for _, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			usage, ok := d.sample(ctx, name)
			if ok {
				mu.Lock()
				result[name] = usage
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (d *Docker) sample(ctx context.Context, name string) (Usage, bool) {
	containers, err := d.client.FindRunningContainer(name)
	if err != nil || len(containers) == 0 {
		return Usage{}, false
	}
	// Non-streaming stats include a previous CPU sample, which CPU rate needs.
	resp, err := d.client.APIClient.ContainerStats(ctx, containers[0].ID, false)
	if err != nil {
		return Usage{}, false
	}
	defer resp.Body.Close()
	var stats container.StatsResponse
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		return Usage{}, false
	}
	return usageFromDockerStats(&stats)
}

func usageFromDockerStats(stats *container.StatsResponse) (Usage, bool) {
	cpuDelta := float64(stats.CPUStats.CPUUsage.TotalUsage) - float64(stats.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(stats.CPUStats.SystemUsage) - float64(stats.PreCPUStats.SystemUsage)
	cpus := float64(stats.CPUStats.OnlineCPUs)
	if cpus == 0 {
		cpus = float64(len(stats.CPUStats.CPUUsage.PercpuUsage))
	}
	if systemDelta <= 0 || cpuDelta < 0 || cpus == 0 {
		return Usage{}, false
	}
	memory := stats.MemoryStats.Usage
	// Match `docker stats`: exclude reclaimable page cache.
	cache := stats.MemoryStats.Stats["inactive_file"]
	if cache == 0 {
		cache = stats.MemoryStats.Stats["total_inactive_file"]
	}
	if cache < memory {
		memory -= cache
	}
	return Usage{CPUMillicores: int64(cpuDelta / systemDelta * cpus * 1000), MemoryBytes: int64(memory)}, true
}

// Usage reads the simulator containers' usage from the metrics.k8s.io API.
// It fails when the metrics API is unavailable or not permitted.
func (k *Kubernetes) Usage(ctx context.Context, names []string) (map[string]Usage, error) {
	raw, err := k.client.CoreV1().RESTClient().Get().
		AbsPath("/apis/metrics.k8s.io/v1beta1/namespaces/"+k.config.Namespace+"/pods").
		Param("labelSelector", labels.Set{managedByLabel: "sim-gui"}.AsSelector().String()).
		DoRaw(ctx)
	if err != nil {
		return nil, fmt.Errorf("read pod metrics: %w", err)
	}
	return k.parsePodMetrics(raw, names)
}

func (k *Kubernetes) parsePodMetrics(raw []byte, names []string) (map[string]Usage, error) {
	var list struct {
		Items []struct {
			Metadata   metav1.ObjectMeta `json:"metadata"`
			Containers []struct {
				Name  string            `json:"name"`
				Usage map[string]string `json:"usage"`
			} `json:"containers"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("parse pod metrics: %w", err)
	}
	wanted := make(map[string]string, len(names))
	for _, name := range names {
		wanted[k.objectName(name)] = name
	}
	result := make(map[string]Usage, len(names))
	for _, pod := range list.Items {
		name, ok := wanted[pod.Metadata.Labels[instanceLabel]]
		if !ok {
			continue
		}
		for _, c := range pod.Containers {
			if c.Name != "simulator" {
				continue
			}
			cpu, cpuErr := resource.ParseQuantity(c.Usage["cpu"])
			memory, memErr := resource.ParseQuantity(c.Usage["memory"])
			if cpuErr != nil || memErr != nil {
				continue
			}
			result[name] = Usage{CPUMillicores: cpu.MilliValue(), MemoryBytes: memory.Value()}
		}
	}
	return result, nil
}
