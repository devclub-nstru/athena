package infraops

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/workload"
)

type fakeTargetResolver struct {
	target *workload.ExecTarget
	err    error
}

func (f *fakeTargetResolver) ResolveExecTarget(_ context.Context, _, expectedSpecID string) (*workload.ExecTarget, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.target.SpecID != expectedSpecID {
		return nil, apperror.BadRequest("spec_mismatch", "wrong spec")
	}
	return f.target, nil
}

type fakeExecutor struct {
	calls [][]string
	fn    func(cmd []string) (string, error)
}

func (f *fakeExecutor) ExecInContainer(_ context.Context, _ string, cmd []string) (string, error) {
	f.calls = append(f.calls, cmd)
	if f.fn != nil {
		return f.fn(cmd)
	}
	return "", nil
}

type fakeAuditor struct {
	events []audit.Event
}

func (f *fakeAuditor) Record(_ context.Context, ev audit.Event) {
	f.events = append(f.events, ev)
}

func TestPostgresListAndDropProtection(t *testing.T) {
	targets := &fakeTargetResolver{
		target: &workload.ExecTarget{
			WorkloadID:  "w1",
			SpecID:      "postgres",
			ContainerID: "c1",
			Env:         map[string]string{"POSTGRES_USER": "admin", "POSTGRES_DB": "myapp"},
		},
	}
	exec := &fakeExecutor{
		fn: func(_ []string) (string, error) {
			return "app_extra\nmyapp\npostgres\n", nil
		},
	}
	aud := &fakeAuditor{}
	svc := NewPostgresService(targets, exec, aud, slog.New(slog.NewTextHandler(io.Discard, nil)))

	res, err := svc.ListDatabases(context.Background(), "w1")
	if err != nil {
		t.Fatalf("ListDatabases error: %v", err)
	}
	if len(res.Databases) != 3 {
		t.Fatalf("got %d dbs, want 3", len(res.Databases))
	}
	if len(res.ProtectedDatabases) != 2 || res.ProtectedDatabases[0] != "postgres" || res.ProtectedDatabases[1] != "myapp" {
		t.Fatalf("ProtectedDatabases = %v, want [postgres myapp]", res.ProtectedDatabases)
	}

	// Dropping primary POSTGRES_DB must be rejected before calling exec.
	exec.calls = nil
	err = svc.DropDatabase(context.Background(), "u1", "admin", "w1", "myapp")
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Code != "protected_database" {
		t.Fatalf("expected protected_database conflict, got %v", err)
	}
	if len(exec.calls) != 0 {
		t.Fatalf("expected zero exec calls for protected DB, got %d", len(exec.calls))
	}

	// Dropping non-protected DB succeeds and emits an audit event.
	if err := svc.DropDatabase(context.Background(), "u1", "admin", "w1", "app_extra"); err != nil {
		t.Fatalf("DropDatabase(app_extra) error: %v", err)
	}
	if len(aud.events) != 1 {
		t.Fatalf("expected 1 audit event, got %d", len(aud.events))
	}
}

func TestRedisGetInfoAndFlush(t *testing.T) {
	targets := &fakeTargetResolver{
		target: &workload.ExecTarget{
			WorkloadID:  "w2",
			SpecID:      "redis",
			ContainerID: "c2",
			Env:         map[string]string{"REDIS_PASSWORD": "pw"},
		},
	}
	exec := &fakeExecutor{
		fn: func(cmd []string) (string, error) {
			last := cmd[len(cmd)-1]
			switch last {
			case "INFO":
				return "# Server\nredis_version:8.0.0\nuptime_in_seconds:120\nrole:master\nconnected_clients:3\nused_memory:1048576\nused_memory_human:1.00M\nkeyspace_hits:75\nkeyspace_misses:25\naof_enabled:1\n", nil
			case "DBSIZE":
				return "42\n", nil
			case "FLUSHALL":
				return "OK\n", nil
			}
			return "", nil
		},
	}
	aud := &fakeAuditor{}
	svc := NewRedisService(targets, exec, aud, slog.New(slog.NewTextHandler(io.Discard, nil)))

	info, err := svc.GetInfo(context.Background(), "w2")
	if err != nil {
		t.Fatalf("GetInfo error: %v", err)
	}
	if info.Version != "8.0.0" || info.TotalKeys != 42 || info.HitRatePercent != 75.0 || !info.AOFEnabled {
		t.Fatalf("unexpected info: %+v", info)
	}

	if err := svc.Flush(context.Background(), "u1", "admin", "w2"); err != nil {
		t.Fatalf("Flush error: %v", err)
	}
	if len(aud.events) != 1 || !strings.Contains(strings.Join(exec.calls[len(exec.calls)-1], " "), "FLUSHALL") {
		t.Fatalf("expected FLUSHALL exec and audit event")
	}
}
