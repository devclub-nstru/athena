package runtime

import "context"

// Labels attached to every container managed by Athena.
const (
	LabelManaged      = "athena.managed"
	LabelWorkloadID   = "athena.workload_id"
	LabelWorkloadName = "athena.workload_name"
	LabelReplicaIndex = "athena.replica_index"
)

// PortBinding describes a container port and optional host port mapping.
type PortBinding struct {
	ContainerPort int
	HostPort      int // 0 = ephemeral / internal-only when BindHost is false
	Protocol      string
	BindHost      bool
}

// ContainerSpec describes a single replica container to create and start.
type ContainerSpec struct {
	Name         string
	Image        string
	WorkloadID   string
	WorkloadName string
	ReplicaIndex int
	Network      string
	Env          []string // KEY=VALUE entries
	Ports        []PortBinding
	Aliases      []string // Docker network DNS aliases
}

// ContainerInfo represents runtime state observed for a managed container.
type ContainerInfo struct {
	ID           string
	Name         string
	Image        string
	WorkloadID   string
	ReplicaIndex int
	State        string // created | running | exited | paused | dead | ...
	HealthStatus string // healthy | unhealthy | starting | none
	HostPorts    []int
}

// Runtime abstracts container lifecycle management so local Docker can later
// be extended with remote worker nodes without changing the scheduler.
type Runtime interface {
	Ping(ctx context.Context) error
	IsHealthy() bool
	StartMonitor(ctx context.Context)
	EnsureNetwork(ctx context.Context, name string) error
	PullImage(ctx context.Context, image string) error
	CreateAndStartContainer(ctx context.Context, spec ContainerSpec) (string, error)
	StopContainer(ctx context.Context, containerID string, timeoutSeconds int) error
	RemoveContainer(ctx context.Context, containerID string, force bool) error
	ListManagedContainers(ctx context.Context) ([]ContainerInfo, error)
}
