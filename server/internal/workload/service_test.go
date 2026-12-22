package workload

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/crypto"
)

type fakeWorkloadRepo struct {
	Repository
	workloads      map[string]Workload
	ports          map[string][]Port
	envVars        map[string][]EnvVarRecord
	edges          map[string][]string
	findErr        error
	replaceDepErr  error
	txCount        int
	rolledBack     int
	committed      int
}

func newFakeWorkloadRepo() *fakeWorkloadRepo {
	return &fakeWorkloadRepo{
		workloads: make(map[string]Workload),
		ports:     make(map[string][]Port),
		envVars:   make(map[string][]EnvVarRecord),
		edges:     make(map[string][]string),
	}
}

func (r *fakeWorkloadRepo) WithTx(_ context.Context, fn func(tx Repository) error) error {
	r.txCount++
	// Snapshot maps so we can prove rollback discards partial writes.
	snapW := make(map[string]Workload, len(r.workloads))
	for k, v := range r.workloads {
		snapW[k] = v
	}
	if err := fn(r); err != nil {
		r.workloads = snapW
		r.rolledBack++
		return err
	}
	r.committed++
	return nil
}

func (r *fakeWorkloadRepo) CreateWorkload(_ context.Context, w *Workload) (*Workload, error) {
	cp := *w
	cp.ID = "wl-" + w.Slug
	r.workloads[cp.ID] = cp
	return &cp, nil
}

func (r *fakeWorkloadRepo) FindWorkloadByID(_ context.Context, id string) (*Workload, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	w, ok := r.workloads[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &w, nil
}

func (r *fakeWorkloadRepo) ReplacePorts(_ context.Context, workloadID string, ports []Port) error {
	r.ports[workloadID] = ports
	return nil
}

func (r *fakeWorkloadRepo) UpsertEnvVars(_ context.Context, workloadID string, vars []EnvVarRecord) error {
	r.envVars[workloadID] = vars
	return nil
}

func (r *fakeWorkloadRepo) ListDependencyEdges(_ context.Context) (map[string][]string, error) {
	return r.edges, nil
}

func (r *fakeWorkloadRepo) ReplaceDependencies(_ context.Context, workloadID string, depIDs []string) error {
	if r.replaceDepErr != nil {
		return r.replaceDepErr
	}
	r.edges[workloadID] = depIDs
	return nil
}

func TestCreateWorkloadAtomicRollbackAndUpfrontValidation(t *testing.T) {
	ctx := context.Background()
	cipher, _ := crypto.NewCipherFromBytes([]byte("test-key"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// 1. Invalid env key must fail BEFORE opening a transaction or persisting workload.
	repo := newFakeWorkloadRepo()
	svc := NewService(repo, cipher, nil, logger)
	_, err := svc.CreateWorkload(ctx, "u1", "admin", CreateWorkloadRequest{
		Name:            "API",
		Image:           "nginx:alpine",
		DesiredReplicas: 1,
		Env:             []EnvVarInput{{Key: "   ", Value: "bad"}},
	})
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Code != "invalid_env_key" {
		t.Fatalf("expected invalid_env_key, got %v", err)
	}
	if repo.txCount != 0 || len(repo.workloads) != 0 {
		t.Fatalf("expected 0 tx and 0 workloads on upfront env error; tx=%d workloads=%d", repo.txCount, len(repo.workloads))
	}

	// 2. Invalid dependency FK inside WithTx must roll back the created workload row.
	repo.replaceDepErr = ErrForeignKey
	_, err = svc.CreateWorkload(ctx, "u1", "admin", CreateWorkloadRequest{
		Name:            "API",
		Image:           "nginx:alpine",
		DesiredReplicas: 1,
		DependsOn:       []string{"missing-dep"},
	})
	if !errors.As(err, &appErr) || appErr.Code != "invalid_dependency" {
		t.Fatalf("expected invalid_dependency, got %v", err)
	}
	if repo.rolledBack != 1 || len(repo.workloads) != 0 {
		t.Fatalf("expected rollback with 0 orphan workloads; rolledBack=%d workloads=%d", repo.rolledBack, len(repo.workloads))
	}
}

func TestServicePropagatesNonNotFoundDBErrors(t *testing.T) {
	ctx := context.Background()
	cipher, _ := crypto.NewCipherFromBytes([]byte("test-key"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := newFakeWorkloadRepo()
	repo.findErr = errors.New("connection timeout")
	svc := NewService(repo, cipher, nil, logger)

	if err := svc.SetEnvVars(ctx, "u1", "admin", "w1", []EnvVarInput{{Key: "A", Value: "1"}}); err == nil {
		t.Fatal("SetEnvVars swallowed DB timeout")
	}
	if err := svc.SetDependencies(ctx, "u1", "admin", "w1", nil); err == nil {
		t.Fatal("SetDependencies swallowed DB timeout")
	}
	if _, err := svc.GetDependencyGraph(ctx, "w1"); err == nil {
		t.Fatal("GetDependencyGraph swallowed DB timeout")
	}
	if _, err := svc.ListInstances(ctx, "w1"); err == nil {
		t.Fatal("ListInstances swallowed DB timeout")
	}
}
