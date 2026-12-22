package infraspec

// PortSpec describes a default port mapping defined by an infra template.
type PortSpec struct {
	ContainerPort int    `json:"container_port"`
	HostPort      *int   `json:"host_port,omitempty"`
	Protocol      string `json:"protocol"`
	Label         string `json:"label"`
}

// EnvFieldSpec defines a typed environment variable field rendered in the UI
// and validated when provisioning an infra workload from a spec.
type EnvFieldSpec struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	Description  string `json:"description,omitempty"`
	DefaultValue string `json:"default_value,omitempty"`
	Placeholder  string `json:"placeholder,omitempty"`
	Required     bool   `json:"required"`
	IsSecret     bool   `json:"is_secret"`
}

// VolumeSpec describes a persistent named Docker volume mounted for an infra workload.
type VolumeSpec struct {
	Name          string `json:"name"`
	ContainerPath string `json:"container_path"`
	Label         string `json:"label"`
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
}

func intPtr(v int) *int { return &v }

// Catalog returns all manually supported shared-infrastructure specs.
func Catalog() []Spec {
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
					Key:          "POSTGRES_DB",
					Label:        "Database name",
					Placeholder:  "app",
					DefaultValue: "app",
					Required:     true,
					IsSecret:     false,
				},
				{
					Key:          "POSTGRES_USER",
					Label:        "Username",
					Placeholder:  "postgres",
					DefaultValue: "postgres",
					Required:     true,
					IsSecret:     false,
				},
				{
					Key:         "POSTGRES_PASSWORD",
					Label:       "Password",
					Description: "Stored encrypted with AES-256-GCM using Athena's secrets key.",
					Placeholder: "Enter a strong password",
					Required:    true,
					IsSecret:    true,
				},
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
