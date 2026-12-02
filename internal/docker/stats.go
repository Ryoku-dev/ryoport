package docker

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// Stats is one sample of a container's counters. CPU needs two samples:
// pass the previous one to CPUPercent.
type Stats struct {
	Read        time.Time `json:"read"`
	CPUTotal    uint64    `json:"cpuTotal"`  // nanoseconds the container has run
	SystemCPU   uint64    `json:"systemCpu"` // nanoseconds every host CPU has run
	OnlineCPUs  int       `json:"onlineCpus"`
	MemoryUsed  uint64    `json:"memoryUsed"` // without the page cache it can drop
	MemoryLimit uint64    `json:"memoryLimit"`
	NetRx       uint64    `json:"netRx"`
	NetTx       uint64    `json:"netTx"`
	BlockRead   uint64    `json:"blockRead"`
	BlockWrite  uint64    `json:"blockWrite"`
	PIDs        uint64    `json:"pids"`
}

type statsAnswer struct {
	Read     string
	CPUStats struct {
		CPUUsage struct {
			TotalUsage  uint64   `json:"total_usage"`
			PercpuUsage []uint64 `json:"percpu_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs     int    `json:"online_cpus"`
	} `json:"cpu_stats"`
	MemoryStats struct {
		Usage uint64
		Limit uint64
		Stats map[string]uint64
	} `json:"memory_stats"`
	Networks map[string]struct {
		RxBytes uint64 `json:"rx_bytes"`
		TxBytes uint64 `json:"tx_bytes"`
	}
	BlkioStats struct {
		IOServiceBytesRecursive []struct {
			Op    string
			Value uint64
		} `json:"io_service_bytes_recursive"`
	} `json:"blkio_stats"`
	PidsStats struct {
		Current uint64
	} `json:"pids_stats"`
}

// Stats takes one sample without waiting for the engine's own second sample.
func (c *Client) Stats(ctx context.Context, name string) (Stats, error) {
	var raw statsAnswer
	query := url.Values{"stream": {"false"}, "one-shot": {"true"}}
	if err := c.getJSON(ctx, containerPath(name, "/stats"), query, &raw); err != nil {
		return Stats{}, err
	}
	return raw.stats(), nil
}

func (raw statsAnswer) stats() Stats {
	out := Stats{
		Read:        engineTime(raw.Read),
		CPUTotal:    raw.CPUStats.CPUUsage.TotalUsage,
		SystemCPU:   raw.CPUStats.SystemCPUUsage,
		OnlineCPUs:  raw.CPUStats.OnlineCPUs,
		MemoryUsed:  raw.MemoryStats.Usage,
		MemoryLimit: raw.MemoryStats.Limit,
		PIDs:        raw.PidsStats.Current,
	}
	if out.OnlineCPUs == 0 {
		out.OnlineCPUs = len(raw.CPUStats.CPUUsage.PercpuUsage)
	}
	// The docker command subtracts the inactive page cache the same way:
	// cgroup v2 names it inactive_file, v1 total_inactive_file.
	cache, ok := raw.MemoryStats.Stats["inactive_file"]
	if !ok {
		cache = raw.MemoryStats.Stats["total_inactive_file"]
	}
	if cache < out.MemoryUsed {
		out.MemoryUsed -= cache
	}
	for _, network := range raw.Networks {
		out.NetRx += network.RxBytes
		out.NetTx += network.TxBytes
	}
	for _, entry := range raw.BlkioStats.IOServiceBytesRecursive {
		switch strings.ToLower(entry.Op) {
		case "read":
			out.BlockRead += entry.Value
		case "write":
			out.BlockWrite += entry.Value
		}
	}
	return out
}

// CPUPercent is the share of one CPU the container used between two samples,
// as the docker command shows it: 100 is one full core, 400 four.
func CPUPercent(previous, current Stats) (float64, bool) {
	if current.CPUTotal < previous.CPUTotal || current.SystemCPU <= previous.SystemCPU || previous.SystemCPU == 0 {
		return 0, false
	}
	cpus := current.OnlineCPUs
	if cpus <= 0 {
		cpus = 1
	}
	used := float64(current.CPUTotal - previous.CPUTotal)
	total := float64(current.SystemCPU - previous.SystemCPU)
	return used / total * float64(cpus) * 100, true
}
