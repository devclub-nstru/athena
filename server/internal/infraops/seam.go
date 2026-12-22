package infraops

import (
	"context"

	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/workload"
)

// TargetResolver resolves a running container and decrypted env vars for a workload
// matching an expected curated infra spec ID.
type TargetResolver interface {
	ResolveExecTarget(ctx context.Context, workloadID, expectedSpecID string) (*workload.ExecTarget, error)
}

// ContainerExecutor runs a non-interactive command inside a running container.
type ContainerExecutor interface {
	ExecInContainer(ctx context.Context, containerID string, cmd []string) (string, error)
}

// Auditor persists security/operational audit events.
type Auditor interface {
	Record(ctx context.Context, ev audit.Event)
}
