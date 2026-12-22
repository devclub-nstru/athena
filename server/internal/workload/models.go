package workload

import (
	"regexp"
	"strings"
	"time"
)

// Kind distinguishes application services from shared/project infrastructure.
type Kind string

const (
	KindService Kind = "service"
	KindInfra   Kind = "infra"
)

func (k Kind) IsValid() bool {
	return k == KindService || k == KindInfra
}

// Status mirrors the PostgreSQL workload_status ENUM.
type Status string

const (
	StatusPending     Status = "pending"
	StatusPulling     Status = "pulling"
	StatusWaitingDeps Status = "waiting_deps"
	StatusRunning     Status = "running"
	StatusDegraded    Status = "degraded"
	StatusStopped     Status = "stopped"
	StatusFailed      Status = "failed"
)

// Project groups related services and links to shared infrastructure.
type Project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	CreatedBy   *string   `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// VolumeMount defines a named persistent Docker volume mounted into a container.
type VolumeMount struct {
	Name             string `json:"name"`
	ContainerPath    string `json:"container_path"`
	DockerVolumeName string `json:"docker_volume_name,omitempty"`
}

// ExecTarget carries the resolved running container and decrypted environment
// needed by engine-specific infraops modules without exposing workload internals.
type ExecTarget struct {
	WorkloadID   string
	WorkloadSlug string
	SpecID       string
	ContainerID  string
	Env          map[string]string
}

// Workload represents a service or infrastructure component managed by Athena.
// Shared infra workloads have ProjectID == nil and can be attached to multiple projects.
type Workload struct {
	ID              string        `json:"id"`
	ProjectID       *string       `json:"project_id,omitempty"`
	SpecID          *string       `json:"spec_id,omitempty"`
	Kind            Kind          `json:"kind"`
	Name            string        `json:"name"`
	Slug            string        `json:"slug"`
	Image           string        `json:"image"`
	DesiredReplicas int           `json:"desired_replicas"`
	Status          Status        `json:"status"`
	LastError       string        `json:"last_error,omitempty"`
	Volumes         []VolumeMount `json:"volumes"`
	CreatedBy       *string       `json:"created_by,omitempty"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

// Port defines a port exposed by a workload container.
type Port struct {
	ID            string `json:"id,omitempty"`
	WorkloadID    string `json:"workload_id,omitempty"`
	ContainerPort int    `json:"container_port"`
	HostPort      *int   `json:"host_port,omitempty"`
	Protocol      string `json:"protocol"`
}

// EnvVarRecord is the encrypted database row stored in workload_env_vars.
type EnvVarRecord struct {
	ID             string    `json:"id"`
	WorkloadID     string    `json:"workload_id"`
	Key            string    `json:"key"`
	ValueEncrypted string    `json:"-"`
	IsSecret       bool      `json:"is_secret"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// EnvVarView is the safe API view of an env var (secrets are masked).
type EnvVarView struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	IsSecret  bool      `json:"is_secret"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Instance represents an observed Docker container replica for a workload.
type Instance struct {
	ID            string    `json:"id"`
	WorkloadID    string    `json:"workload_id"`
	ReplicaIndex  int       `json:"replica_index"`
	ContainerID   string    `json:"container_id"`
	ContainerName string    `json:"container_name"`
	NodeName      string    `json:"node_name"`
	State         string    `json:"state"`
	HealthStatus  string    `json:"health_status"`
	HostPorts     []int     `json:"host_ports"`
	LastCheckedAt time.Time `json:"last_checked_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// MaskedSecretValue is returned in place of decrypted secret env values on GET.
const MaskedSecretValue = "••••••••"

var nonSlugChars = regexp.MustCompile(`[^a-z0-9-]+`)

// Slugify produces a DNS-safe lowercase identifier for workloads and projects.
func Slugify(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = nonSlugChars.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}
