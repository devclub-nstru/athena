package runtime

import (
	"context"
	"io"
)

// Labels attached to every container managed by Athena.
const (
	LabelManaged      = "athena.managed"
	LabelWorkloadID   = "athena.workload_id"
	LabelWorkloadName = "athena.workload_name"
	LabelReplicaIndex = "athena.replica_index"
	LabelSpecHash     = "athena.spec_hash"
)

// PortBinding describes a container port and optional host port mapping.
type PortBinding struct {
	ContainerPort int
	HostPort      int // 0 = ephemeral / internal-only when BindHost is false
	Protocol      string
	BindHost      bool
}

// VolumeMount describes a named Docker volume bound into a container path.
type VolumeMount struct {
	VolumeName    string
	ContainerPath string
}

// ContainerSpec describes a single replica container to create and start.
type ContainerSpec struct {
	Name         string
	Image        string
	Cmd          []string
	WorkloadID   string
	WorkloadName string
	ReplicaIndex int
	SpecHash     string
	Network      string
	Env          []string // KEY=VALUE entries
	Ports        []PortBinding
	Volumes      []VolumeMount
	Aliases      []string // Docker network DNS aliases
}

// ContainerInfo represents runtime state observed for a container.
type ContainerInfo struct {
	ID           string
	Name         string
	Image        string
	Managed      bool
	WorkloadID   string
	WorkloadName string
	ReplicaIndex int
	SpecHash     string
	State        string // created | running | exited | paused | dead | ...
	HealthStatus string // healthy | unhealthy | starting | none
	HostPorts    []int
}

// ContainerStats holds live resource usage metrics for a running container.
type ContainerStats struct {
	CPUPercent       float64
	MemoryUsageBytes uint64
	MemoryLimitBytes uint64
	NetRxBytes       uint64
	NetTxBytes       uint64
	BlockReadBytes   uint64
	BlockWriteBytes  uint64
}

// DaemonInfo holds summary metadata about the Docker daemon.
type DaemonInfo struct {
	Version           string
	OperatingSystem   string
	Architecture      string
	NCPUs             int
	MemTotalBytes     uint64
	ContainersTotal   int
	ContainersRunning int
}

// Runtime abstracts container lifecycle and telemetry management so local Docker
// can later be extended with remote worker nodes without changing callers.
type Runtime interface {
	Ping(ctx context.Context) error
	IsHealthy() bool
	StartMonitor(ctx context.Context)
	EnsureNetwork(ctx context.Context, name string) error
	PullImage(ctx context.Context, image string) error
	CreateAndStartContainer(ctx context.Context, spec ContainerSpec) (string, error)
	StopContainer(ctx context.Context, containerID string, timeoutSeconds int) error
	RemoveContainer(ctx context.Context, containerID string, force bool) error
	RemoveVolume(ctx context.Context, name string, force bool) error
	ExecInContainer(ctx context.Context, containerID string, cmd []string) (string, error)
	ListManagedContainers(ctx context.Context) ([]ContainerInfo, error)
	ListAllContainers(ctx context.Context) ([]ContainerInfo, error)
	InspectDaemonInfo(ctx context.Context) (*DaemonInfo, error)
	GetContainerStats(ctx context.Context, containerID string) (*ContainerStats, error)
	GetContainerLogs(ctx context.Context, containerID string, tail int) (string, error)
	StreamContainerLogs(ctx context.Context, containerID string, tail int) (io.ReadCloser, error)
}
