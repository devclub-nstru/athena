package telemetry

import (
	"context"
	"log/slog"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/devclub-nstru/athena/internal/runtime"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gopsnet "github.com/shirou/gopsutil/v4/net"
)

const (
	DefaultSampleInterval = 10 * time.Second
	maxHistoryPoints      = 60 // 10 minutes at 10s interval
	maxStatsConcurrency   = 6
)

// DockerStatsReader is the narrow consumer seam telemetry needs from Docker.
type DockerStatsReader interface {
	IsHealthy() bool
	InspectDaemonInfo(ctx context.Context) (*runtime.DaemonInfo, error)
	ListAllContainers(ctx context.Context) ([]runtime.ContainerInfo, error)
	GetContainerStats(ctx context.Context, containerID string) (*runtime.ContainerStats, error)
}

// Collector periodically samples host OS and Docker container metrics into a
// bounded in-memory ring buffer so API reads are instant and low-overhead.
type Collector struct {
	rt       DockerStatsReader
	interval time.Duration
	logger   *slog.Logger

	mu       sync.RWMutex
	latest   OverviewResponse
	history  []HistoryPoint
	prevTime time.Time
	prevRx   uint64
	prevTx   uint64
	hasPrev  bool
}

// NewCollector constructs a telemetry Collector.
func NewCollector(rt DockerStatsReader, interval time.Duration, logger *slog.Logger) *Collector {
	if interval <= 0 {
		interval = DefaultSampleInterval
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Collector{
		rt:       rt,
		interval: interval,
		logger:   logger,
		latest: OverviewResponse{
			Docker:  DockerSummary{Containers: []ContainerTelemetry{}},
			History: []HistoryPoint{},
		},
		history: make([]HistoryPoint, 0, maxHistoryPoints),
	}
}

// Start runs an immediate initial sample and then samples on interval until ctx is canceled.
func (c *Collector) Start(ctx context.Context) {
	go func() {
		c.SampleOnce(ctx)
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.SampleOnce(ctx)
			}
		}
	}()
}

// Snapshot returns the most recent cached telemetry overview.
func (c *Collector) Snapshot() OverviewResponse {
	c.mu.RLock()
	defer c.mu.RUnlock()

	hist := make([]HistoryPoint, len(c.history))
	copy(hist, c.history)
	out := c.latest
	out.History = hist
	return out
}

// SampleOnce collects host + Docker metrics, updates throughput deltas, and
// appends a point to the bounded history ring buffer.
func (c *Collector) SampleOnce(ctx context.Context) {
	now := time.Now().UTC()
	hostMetrics := c.collectHost(ctx, now)
	dockerSummary := c.collectDocker(ctx)

	point := HistoryPoint{
		Timestamp:         now,
		CPUPercent:        round2(hostMetrics.CPUPercent),
		MemoryPercent:     round2(hostMetrics.MemoryPercent),
		NetRxBps:          round2(hostMetrics.NetRxBps),
		NetTxBps:          round2(hostMetrics.NetTxBps),
		DockerCPUPercent:  round2(dockerSummary.CombinedStats.CPUPercent),
		DockerMemoryBytes: dockerSummary.CombinedStats.MemoryBytes,
	}

	c.mu.Lock()
	if len(c.history) >= maxHistoryPoints {
		copy(c.history, c.history[1:])
		c.history[len(c.history)-1] = point
	} else {
		c.history = append(c.history, point)
	}
	c.latest = OverviewResponse{
		Timestamp: now,
		Host:      hostMetrics,
		Docker:    dockerSummary,
	}
	c.mu.Unlock()
}

func (c *Collector) collectHost(ctx context.Context, now time.Time) HostMetrics {
	var hm HostMetrics

	if cores, err := cpu.CountsWithContext(ctx, true); err == nil {
		hm.CPUCores = cores
	}
	if pcts, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(pcts) > 0 {
		hm.CPUPercent = round2(pcts[0])
	}
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
		hm.MemoryUsedBytes = vm.Used
		hm.MemoryTotalBytes = vm.Total
		hm.MemoryPercent = round2(vm.UsedPercent)
	}
	if usage, err := disk.UsageWithContext(ctx, "/"); err == nil && usage != nil {
		hm.DiskUsedBytes = usage.Used
		hm.DiskTotalBytes = usage.Total
		hm.DiskPercent = round2(usage.UsedPercent)
	}
	if uptime, err := host.UptimeWithContext(ctx); err == nil {
		hm.UptimeSeconds = uptime
	}
	if counters, err := gopsnet.IOCountersWithContext(ctx, false); err == nil && len(counters) > 0 {
		hm.NetRxBytes = counters[0].BytesRecv
		hm.NetTxBytes = counters[0].BytesSent
		hm.NetRxBps, hm.NetTxBps = c.computeNetRates(now, hm.NetRxBytes, hm.NetTxBytes)
	}
	return hm
}

func (c *Collector) computeNetRates(now time.Time, rx, tx uint64) (rxBps, txBps float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.hasPrev {
		elapsed := now.Sub(c.prevTime).Seconds()
		if elapsed > 0 {
			if rx >= c.prevRx {
				rxBps = float64(rx-c.prevRx) / elapsed
			}
			if tx >= c.prevTx {
				txBps = float64(tx-c.prevTx) / elapsed
			}
		}
	}
	c.prevTime = now
	c.prevRx = rx
	c.prevTx = tx
	c.hasPrev = true
	return round2(rxBps), round2(txBps)
}

func (c *Collector) collectDocker(ctx context.Context) DockerSummary {
	summary := DockerSummary{
		Containers: []ContainerTelemetry{},
	}
	if c.rt == nil || !c.rt.IsHealthy() {
		return summary
	}

	infoCtx, cancelInfo := context.WithTimeout(ctx, 3*time.Second)
	info, err := c.rt.InspectDaemonInfo(infoCtx)
	cancelInfo()
	if err != nil {
		c.logger.Debug("telemetry docker info failed", "error", err)
		return summary
	}

	listCtx, cancelList := context.WithTimeout(ctx, 5*time.Second)
	containers, err := c.rt.ListAllContainers(listCtx)
	cancelList()
	if err != nil {
		c.logger.Debug("telemetry list containers failed", "error", err)
		return summary
	}

	summary.Available = true
	summary.Version = info.Version
	summary.OS = info.OperatingSystem
	summary.Arch = info.Architecture
	summary.NCPUs = info.NCPUs
	summary.MemTotalBytes = info.MemTotalBytes
	summary.TotalContainers = len(containers)

	items := make([]ContainerTelemetry, len(containers))
	sem := make(chan struct{}, maxStatsConcurrency)
	var wg sync.WaitGroup

	for i, ct := range containers {
		ports := ct.HostPorts
		if ports == nil {
			ports = []int{}
		}
		items[i] = ContainerTelemetry{
			ID:           ct.ID,
			Name:         ct.Name,
			Image:        ct.Image,
			Managed:      ct.Managed,
			WorkloadID:   ct.WorkloadID,
			WorkloadName: ct.WorkloadName,
			ReplicaIndex: ct.ReplicaIndex,
			State:        ct.State,
			HealthStatus: ct.HealthStatus,
			HostPorts:    ports,
		}
		if ct.State != "running" {
			continue
		}
		wg.Add(1)
		go func(idx int, containerID string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			statsCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			st, err := c.rt.GetContainerStats(statsCtx, containerID)
			cancel()
			if err != nil || st == nil {
				return
			}
			items[idx].CPUPercent = round2(st.CPUPercent)
			items[idx].MemoryUsageBytes = st.MemoryUsageBytes
			items[idx].MemoryLimitBytes = st.MemoryLimitBytes
			items[idx].NetRxBytes = st.NetRxBytes
			items[idx].NetTxBytes = st.NetTxBytes
			items[idx].BlockReadBytes = st.BlockReadBytes
			items[idx].BlockWriteBytes = st.BlockWriteBytes
		}(i, ct.ID)
	}
	wg.Wait()

	for _, item := range items {
		if item.State == "running" {
			summary.RunningContainers++
		}
		if item.Managed {
			summary.ManagedCount++
			addAggregate(&summary.ManagedStats, item)
		} else {
			summary.UnmanagedCount++
			addAggregate(&summary.UnmanagedStats, item)
		}
		addAggregate(&summary.CombinedStats, item)
	}
	summary.ManagedStats.CPUPercent = round2(summary.ManagedStats.CPUPercent)
	summary.UnmanagedStats.CPUPercent = round2(summary.UnmanagedStats.CPUPercent)
	summary.CombinedStats.CPUPercent = round2(summary.CombinedStats.CPUPercent)

	sort.Slice(items, func(i, j int) bool {
		if items[i].MemoryUsageBytes != items[j].MemoryUsageBytes {
			return items[i].MemoryUsageBytes > items[j].MemoryUsageBytes
		}
		return items[i].Name < items[j].Name
	})
	summary.Containers = items
	return summary
}

func addAggregate(agg *AggregateStats, item ContainerTelemetry) {
	agg.CPUPercent += item.CPUPercent
	agg.MemoryBytes += item.MemoryUsageBytes
	agg.NetRxBytes += item.NetRxBytes
	agg.NetTxBytes += item.NetTxBytes
	agg.BlockReadBytes += item.BlockReadBytes
	agg.BlockWriteBytes += item.BlockWriteBytes
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
