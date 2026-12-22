package infraspec

import (
	"fmt"
	"slices"
	"strings"
)

// PortSpec describes a default port mapping defined by an infra template.
type PortSpec struct {
	ContainerPort int    `json:"container_port"`
	HostPort      *int   `json:"host_port,omitempty"`
	Protocol      string `json:"protocol"`
	Label         string `json:"label"`
}

// EnvOption describes an allowed choice for a select-typed env field.
type EnvOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// EnvCondition specifies an env var whose values disable an optional resource
// (such as a conditional persistent volume).
type EnvCondition struct {
	Key           string   `json:"key"`
	DisableValues []string `json:"disable_values"`
}

// IsEnabled evaluates the condition against an environment map.
func (c *EnvCondition) IsEnabled(env map[string]string) bool {
	if c == nil || c.Key == "" {
		return true
	}
	val := strings.ToLower(strings.TrimSpace(env[c.Key]))
	for _, dis := range c.DisableValues {
		if val == strings.ToLower(strings.TrimSpace(dis)) {
			return false
		}
	}
	return true
}

// EnvFieldSpec defines a typed environment variable field rendered in the UI
// and validated when provisioning an infra workload from a spec.
type EnvFieldSpec struct {
	Key                 string      `json:"key"`
	Label               string      `json:"label"`
	Description         string      `json:"description,omitempty"`
	DefaultValue        string      `json:"default_value,omitempty"`
	Placeholder         string      `json:"placeholder,omitempty"`
	InputType           string      `json:"input_type"` // "text" | "secret" | "select"
	Options             []EnvOption `json:"options,omitempty"`
	Required            bool        `json:"required"`
	IsSecret            bool        `json:"is_secret"`
	RequiresVolumeReset bool        `json:"requires_volume_reset,omitempty"`
}

// VolumeSpec describes a persistent named Docker volume mounted for an infra workload.
type VolumeSpec struct {
	Name           string        `json:"name"`
	ContainerPath  string        `json:"container_path"`
	Label          string        `json:"label"`
	EnabledWhenEnv *EnvCondition `json:"enabled_when_env,omitempty"`
}

// Spec describes a curated, supported shared-infrastructure image template.
type Spec struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Category         string         `json:"category"`
	Description      string         `json:"description"`
	Image            string         `json:"image"`
	SupportsReplicas bool           `json:"supports_replicas"`
	DefaultReplicas  int            `json:"default_replicas"`
	Ports            []PortSpec     `json:"ports"`
	Volumes          []VolumeSpec   `json:"volumes"`
	EnvFields        []EnvFieldSpec `json:"env_fields"`

	buildCmd func(env map[string]string) []string
}

// DockerVolumeName returns the canonical Docker named-volume identifier for a workload mount.
func DockerVolumeName(workloadSlug, mountName string) string {
	return fmt.Sprintf("athena-%s-%s", workloadSlug, mountName)
}

// EnvMap converts a slice of "KEY=VALUE" entries into a map.
func EnvMap(entries []string) map[string]string {
	out := make(map[string]string, len(entries))
	for _, entry := range entries {
		if k, v, ok := strings.Cut(entry, "="); ok {
			out[k] = v
		}
	}
	return out
}

// ResolveVolumes returns the subset of spec volumes active for the given environment.
func (s *Spec) ResolveVolumes(env map[string]string) []VolumeSpec {
	if s == nil {
		return nil
	}
	active := make([]VolumeSpec, 0, len(s.Volumes))
	for _, v := range s.Volumes {
		if v.EnabledWhenEnv.IsEnabled(env) {
			active = append(active, v)
		}
	}
	return active
}

// BuildCommand synthesizes the container startup Cmd for this spec given its environment,
// or nil if the image's default entrypoint/CMD should be used.
func (s *Spec) BuildCommand(env map[string]string) []string {
	if s == nil || s.buildCmd == nil {
		return nil
	}
	return s.buildCmd(env)
}

func intPtr(v int) *int { return &v }

// Catalog returns all manually supported shared-infrastructure specs.
func Catalog() []Spec {
	redisAOFDisable := []string{"no", "false", "0"}
	redisAOFCond := &EnvCondition{
		Key:           "REDIS_AOF_ENABLED",
		DisableValues: redisAOFDisable,
	}

	return []Spec{
		{
			ID:               "postgres",
			Name:             "PostgreSQL",
			Category:         "database",
			Description:      "Relational database (single-instance by default; not horizontally replicated automatically).",
			Image:            "postgres:18-alpine",
			SupportsReplicas: false,
			DefaultReplicas:  1,
			Ports: []PortSpec{
				{
					ContainerPort: 5432,
					HostPort:      intPtr(5432),
					Protocol:      "tcp",
					Label:         "PostgreSQL",
				},
			},
			Volumes: []VolumeSpec{
				{
					Name:          "pgdata",
					ContainerPath: "/var/lib/postgresql",
					Label:         "PostgreSQL data",
				},
			},
			EnvFields: []EnvFieldSpec{
				{
					Key:                 "POSTGRES_DB",
					Label:               "Database name",
					Placeholder:         "app",
					DefaultValue:        "app",
					InputType:           "text",
					Required:            true,
					IsSecret:            false,
					RequiresVolumeReset: true,
				},
				{
					Key:                 "POSTGRES_USER",
					Label:               "Username",
					Placeholder:         "postgres",
					DefaultValue:        "postgres",
					InputType:           "text",
					Required:            true,
					IsSecret:            false,
					RequiresVolumeReset: true,
				},
				{
					Key:                 "POSTGRES_PASSWORD",
					Label:               "Password",
					Description:         "Stored encrypted with AES-256-GCM using Athena's secrets key.",
					Placeholder:         "Enter a strong password",
					InputType:           "secret",
					Required:            true,
					IsSecret:            true,
					RequiresVolumeReset: true,
				},
			},
		},
		{
			ID:               "redis",
			Name:             "Redis",
			Category:         "cache",
			Description:      "In-memory data store with optional AOF persistence to /data.",
			Image:            "redis:8-alpine",
			SupportsReplicas: false,
			DefaultReplicas:  1,
			Ports: []PortSpec{
				{
					ContainerPort: 6379,
					HostPort:      intPtr(6379),
					Protocol:      "tcp",
					Label:         "Redis",
				},
			},
			Volumes: []VolumeSpec{
				{
					Name:           "redisdata",
					ContainerPath:  "/data",
					Label:          "Redis AOF data",
					EnabledWhenEnv: redisAOFCond,
				},
			},
			EnvFields: []EnvFieldSpec{
				{
					Key:         "REDIS_PASSWORD",
					Label:       "Password",
					Description: "Stored encrypted with AES-256-GCM and enforced via --requirepass.",
					Placeholder: "Enter a strong password",
					InputType:   "secret",
					Required:    true,
					IsSecret:    true,
				},
				{
					Key:          "REDIS_AOF_ENABLED",
					Label:        "Persistence (AOF)",
					Description:  "Use 'yes' to mount a persistent volume at /data, or 'no' for ephemeral in-memory mode.",
					DefaultValue: "yes",
					InputType:    "select",
					Options: []EnvOption{
						{Value: "yes", Label: "Persistent AOF (mounts /data volume)"},
						{Value: "no", Label: "Ephemeral in-memory (no volume)"},
					},
					Required: true,
					IsSecret: false,
				},
			},
			buildCmd: func(env map[string]string) []string {
				cmd := []string{"redis-server"}
				if pw := env["REDIS_PASSWORD"]; pw != "" {
					cmd = append(cmd, "--requirepass", pw)
				}
				aof := strings.ToLower(strings.TrimSpace(env["REDIS_AOF_ENABLED"]))
				if slices.Contains(redisAOFDisable, aof) {
					return cmd
				}
				return append(cmd, "--appendonly", "yes", "--dir", "/data")
			},
		},
	}
}

// FindByID returns the Spec with the given ID, or nil if unsupported.
func FindByID(id string) *Spec {
	for _, s := range Catalog() {
		if s.ID == id {
			cp := s
			return &cp
		}
	}
	return nil
}
