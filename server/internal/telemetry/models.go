package telemetry

import "time"

// OverviewResponse is returned by GET /api/telemetry/overview.
type OverviewResponse struct {
	Timestamp time.Time      `json:"timestamp"`
	Host      HostMetrics    `json:"host"`
	Docker    DockerSummary  `json:"docker"`
	History   []HistoryPoint `json:"history"`
}

// HostMetrics captures live host OS resource utilization.
type HostMetrics struct {
	CPUPercent       float64 `json:"cpu_percent"`
	CPUCores         int     `json:"cpu_cores"`
	MemoryUsedBytes  uint64  `json:"memory_used_bytes"`
	MemoryTotalBytes uint64  `json:"memory_total_bytes"`
	MemoryPercent    float64 `json:"memory_percent"`
	DiskUsedBytes    uint64  `json:"disk_used_bytes"`
	DiskTotalBytes   uint64  `json:"disk_total_bytes"`
	DiskPercent      float64 `json:"disk_percent"`
	NetRxBytes       uint64  `json:"net_rx_bytes"`
	NetTxBytes       uint64  `json:"net_tx_bytes"`
	NetRxBps         float64 `json:"net_rx_bps"`
	NetTxBps         float64 `json:"net_tx_bps"`
	UptimeSeconds    uint64  `json:"uptime_seconds"`
}

// AggregateStats sums live resource usage across a set of containers.
type AggregateStats struct {
	CPUPercent      float64 `json:"cpu_percent"`
	MemoryBytes     uint64  `json:"memory_bytes"`
	NetRxBytes      uint64  `json:"net_rx_bytes"`
	NetTxBytes      uint64  `json:"net_tx_bytes"`
	BlockReadBytes  uint64  `json:"block_read_bytes"`
	BlockWriteBytes uint64  `json:"block_write_bytes"`
}

// ContainerTelemetry combines container identity/state with live stats.
type ContainerTelemetry struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Image            string  `json:"image"`
	Managed          bool    `json:"managed"`
	WorkloadID       string  `json:"workload_id,omitempty"`
	WorkloadName     string  `json:"workload_name,omitempty"`
	ReplicaIndex     int     `json:"replica_index"`
	State            string  `json:"state"`
	HealthStatus     string  `json:"health_status"`
	HostPorts        []int   `json:"host_ports"`
	CPUPercent       float64 `json:"cpu_percent"`
	MemoryUsageBytes uint64  `json:"memory_usage_bytes"`
	MemoryLimitBytes uint64  `json:"memory_limit_bytes"`
	NetRxBytes       uint64  `json:"net_rx_bytes"`
	NetTxBytes       uint64  `json:"net_tx_bytes"`
	BlockReadBytes   uint64  `json:"block_read_bytes"`
	BlockWriteBytes  uint64  `json:"block_write_bytes"`
}

// DockerSummary holds daemon info, managed vs unmanaged aggregates, and container list.
type DockerSummary struct {
	Available         bool                 `json:"available"`
	Version           string               `json:"version,omitempty"`
	OS                string               `json:"os,omitempty"`
	Arch              string               `json:"arch,omitempty"`
	NCPUs             int                  `json:"ncpus"`
	MemTotalBytes     uint64               `json:"mem_total_bytes"`
	TotalContainers   int                  `json:"total_containers"`
	RunningContainers int                  `json:"running_containers"`
	ManagedCount      int                  `json:"managed_count"`
	UnmanagedCount    int                  `json:"unmanaged_count"`
	ManagedStats      AggregateStats       `json:"managed_stats"`
	UnmanagedStats    AggregateStats       `json:"unmanaged_stats"`
	CombinedStats     AggregateStats       `json:"combined_stats"`
	Containers        []ContainerTelemetry `json:"containers"`
}

// HistoryPoint is a single time-series sample stored in the bounded ring buffer.
type HistoryPoint struct {
	Timestamp         time.Time `json:"timestamp"`
	CPUPercent        float64   `json:"cpu_percent"`
	MemoryPercent     float64   `json:"memory_percent"`
	NetRxBps          float64   `json:"net_rx_bps"`
	NetTxBps          float64   `json:"net_tx_bps"`
	DockerCPUPercent  float64   `json:"docker_cpu_percent"`
	DockerMemoryBytes uint64    `json:"docker_memory_bytes"`
}
