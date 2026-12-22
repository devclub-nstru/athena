package workload

// CreateProjectRequest creates a new project.
type CreateProjectRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug,omitempty"`
	Description string `json:"description,omitempty"`
}

// UpdateProjectRequest updates project metadata.
type UpdateProjectRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

// AttachInfraRequest attaches or detaches shared infra for a project.
type AttachInfraRequest struct {
	WorkloadID string `json:"workload_id"`
	Detach     bool   `json:"detach,omitempty"`
}

// DependencyEdge represents a directed depends_on link between two workloads.
type DependencyEdge struct {
	WorkloadID  string `json:"workload_id"`
	DependsOnID string `json:"depends_on_id"`
}

// ProjectDetailResponse returns a project along with its services, shared infra, and dependency edges.
type ProjectDetailResponse struct {
	Project     Project          `json:"project"`
	Workloads   []Workload       `json:"workloads"`
	SharedInfra []Workload       `json:"shared_infra"`
	Edges       []DependencyEdge `json:"edges"`
}

// ProjectListResponse wraps a list of projects.
type ProjectListResponse struct {
	Projects []Project `json:"projects"`
}

// PortInput is the request payload for a workload port mapping.
type PortInput struct {
	ContainerPort int    `json:"container_port"`
	HostPort      *int   `json:"host_port,omitempty"`
	Protocol      string `json:"protocol,omitempty"` // default tcp
}

// EnvVarInput is the request payload for creating/updating a workload env var.
type EnvVarInput struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	IsSecret bool   `json:"is_secret"`
}

// CreateWorkloadRequest defines a new service or infra workload.
type CreateWorkloadRequest struct {
	ProjectID       *string       `json:"project_id,omitempty"`
	SpecID          *string       `json:"spec_id,omitempty"`
	Kind            Kind          `json:"kind"`
	Name            string        `json:"name"`
	Slug            string        `json:"slug,omitempty"`
	Image           string        `json:"image"`
	DesiredReplicas int           `json:"desired_replicas"`
	Ports           []PortInput   `json:"ports,omitempty"`
	Volumes         []VolumeMount `json:"volumes,omitempty"`
	Env             []EnvVarInput `json:"env,omitempty"`
	DependsOn       []string      `json:"depends_on,omitempty"`
}

// LogsResponse is returned by GET /api/workloads/{id}/logs.
type LogsResponse struct {
	WorkloadID   string `json:"workload_id"`
	ReplicaIndex int    `json:"replica_index"`
	ContainerID  string `json:"container_id"`
	Logs         string `json:"logs"`
}

// CreateDatabaseRequest creates a new database inside a Postgres workload.
type CreateDatabaseRequest struct {
	Name string `json:"name"`
}

// DatabasesResponse lists databases inside a Postgres workload.
type DatabasesResponse struct {
	Databases []string `json:"databases"`
}

// PostgresRole describes a role/user inside a running Postgres instance.
type PostgresRole struct {
	Name      string `json:"name"`
	Superuser bool   `json:"superuser"`
	CanLogin  bool   `json:"can_login"`
	CreateDB  bool   `json:"create_db"`
}

// PostgresRolesResponse lists roles inside a Postgres workload.
type PostgresRolesResponse struct {
	Roles []PostgresRole `json:"roles"`
}

// CreatePostgresRoleRequest creates a new role/user inside a Postgres workload.
type CreatePostgresRoleRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	CanLogin bool   `json:"can_login"`
	CreateDB bool   `json:"create_db"`
	GrantDB  string `json:"grant_db,omitempty"`
}

// UpdatePostgresRolePasswordRequest changes a Postgres role's password.
type UpdatePostgresRolePasswordRequest struct {
	Password string `json:"password"`
}

// RedisInfoResponse holds parsed runtime metrics from Redis INFO + DBSIZE.
type RedisInfoResponse struct {
	Version          string  `json:"version"`
	Role             string  `json:"role"`
	UptimeSeconds    int64   `json:"uptime_seconds"`
	ConnectedClients int64   `json:"connected_clients"`
	UsedMemoryBytes  int64   `json:"used_memory_bytes"`
	UsedMemoryHuman  string  `json:"used_memory_human"`
	TotalKeys        int64   `json:"total_keys"`
	KeyspaceHits     int64   `json:"keyspace_hits"`
	KeyspaceMisses   int64   `json:"keyspace_misses"`
	HitRatePercent   float64 `json:"hit_rate_percent"`
	AOFEnabled       bool    `json:"aof_enabled"`
}

// UpdateWorkloadRequest updates mutable workload properties.
type UpdateWorkloadRequest struct {
	Name            *string       `json:"name,omitempty"`
	Image           *string       `json:"image,omitempty"`
	DesiredReplicas *int          `json:"desired_replicas,omitempty"`
	Ports           []PortInput   `json:"ports,omitempty"`
	Volumes         []VolumeMount `json:"volumes,omitempty"`
}

// ScaleWorkloadRequest updates a workload's desired replica count.
type ScaleWorkloadRequest struct {
	DesiredReplicas int `json:"desired_replicas"`
}

// SetEnvRequest upserts one or more environment variables on a workload.
type SetEnvRequest struct {
	Vars []EnvVarInput `json:"vars"`
}

// RevealEnvResponse returns a decrypted secret env var value (audited).
type RevealEnvResponse struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// SetDependenciesRequest replaces a workload's depends_on list.
type SetDependenciesRequest struct {
	DependsOn []string `json:"depends_on"`
}

// WorkloadDetailResponse includes ports, masked env vars, dependencies, and instances.
type WorkloadDetailResponse struct {
	Workload   Workload     `json:"workload"`
	Ports      []Port       `json:"ports"`
	Env        []EnvVarView `json:"env"`
	DependsOn  []string     `json:"depends_on"`
	Dependents []string     `json:"dependents"`
	Instances  []Instance   `json:"instances"`
}

// WorkloadListResponse wraps a list of workloads.
type WorkloadListResponse struct {
	Workloads []Workload `json:"workloads"`
}

// InstanceListResponse wraps a list of observed replica instances.
type InstanceListResponse struct {
	Instances []Instance `json:"instances"`
}

// DependencyGraphResponse represents a workload's upstream & downstream relations.
type DependencyGraphResponse struct {
	WorkloadID string     `json:"workload_id"`
	DependsOn  []Workload `json:"depends_on"`
	Dependents []Workload `json:"dependents"`
}
