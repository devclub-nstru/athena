package telemetry

import (
	"context"
	"testing"
	"time"

	"github.com/devclub-nstru/athena/internal/runtime"
)

type fakeTelemetryRuntime struct {
	runtime.Runtime
	healthy    bool
	containers []runtime.ContainerInfo
	stats      map[string]*runtime.ContainerStats
}

func (f *fakeTelemetryRuntime) IsHealthy() bool { return f.healthy }
func (f *fakeTelemetryRuntime) InspectDaemonInfo(_ context.Context) (*runtime.DaemonInfo, error) {
	return &runtime.DaemonInfo{Version: "27.0.0", NCPUs: 8, MemTotalBytes: 16 << 30}, nil
}
func (f *fakeTelemetryRuntime) ListAllContainers(_ context.Context) ([]runtime.ContainerInfo, error) {
	return f.containers, nil
}
func (f *fakeTelemetryRuntime) GetContainerStats(_ context.Context, id string) (*runtime.ContainerStats, error) {
	return f.stats[id], nil
}

func TestCollectorAggregationAndRingBufferCap(t *testing.T) {
	rt := &fakeTelemetryRuntime{
		healthy: true,
		containers: []runtime.ContainerInfo{
			{ID: "c1", Name: "athena-api-0", Image: "api:1", Managed: true, WorkloadName: "api", State: "running"},
			{ID: "c2", Name: "external-redis", Image: "redis:7", Managed: false, State: "running"},
			{ID: "c3", Name: "stopped-job", Image: "alpine", Managed: false, State: "exited"},
		},
		stats: map[string]*runtime.ContainerStats{
			"c1": {CPUPercent: 12.5, MemoryUsageBytes: 200 << 20, NetRxBytes: 1000, NetTxBytes: 500},
			"c2": {CPUPercent: 3.5, MemoryUsageBytes: 100 << 20, NetRxBytes: 400, NetTxBytes: 200},
		},
	}

	col := NewCollector(rt, time.Second, nil)
	ctx := context.Background()

	// Sample more than maxHistoryPoints to verify ring buffer stays strictly bounded.
	for i := 0; i < maxHistoryPoints+10; i++ {
		col.SampleOnce(ctx)
	}

	snap := col.Snapshot()
	if len(snap.History) != maxHistoryPoints {
		t.Fatalf("history len = %d, want %d", len(snap.History), maxHistoryPoints)
	}
	if !snap.Docker.Available {
		t.Fatal("expected docker.available = true")
	}
	if snap.Docker.ManagedCount != 1 || snap.Docker.UnmanagedCount != 2 {
		t.Fatalf("counts = managed:%d unmanaged:%d, want 1/2", snap.Docker.ManagedCount, snap.Docker.UnmanagedCount)
	}
	if snap.Docker.RunningContainers != 2 || snap.Docker.TotalContainers != 3 {
		t.Fatalf("running/total = %d/%d, want 2/3", snap.Docker.RunningContainers, snap.Docker.TotalContainers)
	}
	if snap.Docker.CombinedStats.MemoryBytes != (300 << 20) {
		t.Fatalf("combined mem = %d, want %d", snap.Docker.CombinedStats.MemoryBytes, 300<<20)
	}
	if snap.Docker.CombinedStats.CPUPercent != 16.0 {
		t.Fatalf("combined cpu = %v, want 16.0", snap.Docker.CombinedStats.CPUPercent)
	}
}

func TestCollectorNetworkRateDelta(t *testing.T) {
	col := NewCollector(nil, time.Second, nil)
	t0 := time.Now()
	rx0, tx0 := col.computeNetRates(t0, 1000, 500)
	if rx0 != 0 || tx0 != 0 {
		t.Fatalf("first sample should yield 0 rate, got (%v, %v)", rx0, tx0)
	}
	rx1, tx1 := col.computeNetRates(t0.Add(10*time.Second), 3000, 1500)
	if rx1 != 200 || tx1 != 100 {
		t.Fatalf("rate = (%v, %v), want (200, 100)", rx1, tx1)
	}
}
