package scheduler

import (
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/devclub-nstru/athena/internal/crypto"
	"github.com/devclub-nstru/athena/internal/runtime"
	"github.com/devclub-nstru/athena/internal/workload"
)

type fakeRuntime struct {
	healthy    bool
	containers map[string]runtime.ContainerInfo
	lastSpecs  []runtime.ContainerSpec
	seq        int
}

func (f *fakeRuntime) Ping(_ context.Context) error          { return nil }
func (f *fakeRuntime) IsHealthy() bool                       { return f.healthy }
func (f *fakeRuntime) StartMonitor(_ context.Context)        {}
func (f *fakeRuntime) EnsureNetwork(_ context.Context, _ string) error { return nil }
func (f *fakeRuntime) PullImage(_ context.Context, _ string) error     { return nil }
func (f *fakeRuntime) CreateAndStartContainer(_ context.Context, spec runtime.ContainerSpec) (string, error) {
	f.seq++
	id := fmt.Sprintf("cid-%d", f.seq)
	f.lastSpecs = append(f.lastSpecs, spec)
	f.containers[id] = runtime.ContainerInfo{
		ID:           id,
		Name:         spec.Name,
		Image:        spec.Image,
		WorkloadID:   spec.WorkloadID,
		ReplicaIndex: spec.ReplicaIndex,
		State:        "running",
		HealthStatus: "none",
	}
	return id, nil
}
func (f *fakeRuntime) StopContainer(_ context.Context, _ string, _ int) error { return nil }
func (f *fakeRuntime) RemoveContainer(_ context.Context, id string, _ bool) error {
	delete(f.containers, id)
	return nil
}
func (f *fakeRuntime) RemoveVolume(_ context.Context, _ string, _ bool) error { return nil }
func (f *fakeRuntime) ExecInContainer(_ context.Context, _ string, _ []string) (string, error) {
	return "", nil
}
func (f *fakeRuntime) ListManagedContainers(_ context.Context) ([]runtime.ContainerInfo, error) {
	out := make([]runtime.ContainerInfo, 0, len(f.containers))
	for _, c := range f.containers {
		out = append(out, c)
	}
	return out, nil
}
func (f *fakeRuntime) ListAllContainers(ctx context.Context) ([]runtime.ContainerInfo, error) {
	return f.ListManagedContainers(ctx)
}
func (f *fakeRuntime) InspectDaemonInfo(_ context.Context) (*runtime.DaemonInfo, error) {
	return &runtime.DaemonInfo{}, nil
}
func (f *fakeRuntime) GetContainerStats(_ context.Context, _ string) (*runtime.ContainerStats, error) {
	return &runtime.ContainerStats{}, nil
}
func (f *fakeRuntime) GetContainerLogs(_ context.Context, _ string, _ int) (string, error) {
	return "", nil
}
func (f *fakeRuntime) StreamContainerLogs(_ context.Context, _ string, _ int) (io.ReadCloser, error) {
	return nil, nil
}

type fakeStore struct {
	workload.Repository
	workloads map[string]*workload.Workload
	edges     map[string][]string
	ports     map[string][]workload.Port
	statuses  map[string]workload.Status
	instances map[string][]workload.Instance
}

func (s *fakeStore) ListWorkloads(_ context.Context, _ string, _ workload.Kind) ([]workload.Workload, error) {
	// Return in deterministic order: infra first, then service.
	out := make([]workload.Workload, 0, len(s.workloads))
	for _, id := range []string{"db", "api"} {
		if w, ok := s.workloads[id]; ok {
			out = append(out, *w)
		}
	}
	return out, nil
}
func (s *fakeStore) ListDependencyEdges(_ context.Context) (map[string][]string, error) {
	return s.edges, nil
}
func (s *fakeStore) ListPorts(_ context.Context, id string) ([]workload.Port, error) {
	return s.ports[id], nil
}
func (s *fakeStore) ListEnvVars(_ context.Context, _ string) ([]workload.EnvVarRecord, error) {
	return nil, nil
}
func (s *fakeStore) ReplaceInstances(_ context.Context, id string, insts []workload.Instance) error {
	s.instances[id] = insts
	return nil
}
func (s *fakeStore) UpdateWorkloadStatus(_ context.Context, id string, st workload.Status, _ string) error {
	s.statuses[id] = st
	if w, ok := s.workloads[id]; ok {
		w.Status = st
	}
	return nil
}

func TestControllerDependencyOrderAndScaling(t *testing.T) {
	ctx := context.Background()
	hostPort := 8080
	store := &fakeStore{
		workloads: map[string]*workload.Workload{
			"db":  {ID: "db", Slug: "postgres", Image: "postgres:16", Kind: workload.KindInfra, DesiredReplicas: 0, Status: workload.StatusPending},
			"api": {ID: "api", Slug: "api", Image: "nginx:alpine", Kind: workload.KindService, DesiredReplicas: 2, Status: workload.StatusPending},
		},
		edges:     map[string][]string{"api": {"db"}},
		ports:     map[string][]workload.Port{"api": {{ContainerPort: 80, HostPort: &hostPort, Protocol: "tcp"}}},
		statuses:  make(map[string]workload.Status),
		instances: make(map[string][]workload.Instance),
	}
	rt := &fakeRuntime{healthy: true, containers: make(map[string]runtime.ContainerInfo)}
	cipher, _ := crypto.NewCipherFromBytes([]byte("test-key"))
	svc := workload.NewService(store, cipher, nil, nil)
	ctrl := NewController(store, svc, rt, "athena-net", 0, nil)

	// 1. With db stopped (0 replicas), api must stay waiting_deps.
	ctrl.ReconcileOnce(ctx)
	if store.statuses["db"] != workload.StatusStopped {
		t.Fatalf("db status = %s, want stopped", store.statuses["db"])
	}
	if store.statuses["api"] != workload.StatusWaitingDeps {
		t.Fatalf("api status = %s, want waiting_deps", store.statuses["api"])
	}

	// 2. Scale db up to 1 -> both db and api reconcile to running; api has 2 replicas with NO static host port binding.
	store.workloads["db"].DesiredReplicas = 1
	ctrl.ReconcileOnce(ctx)
	if store.statuses["db"] != workload.StatusRunning || store.statuses["api"] != workload.StatusRunning {
		t.Fatalf("statuses = db:%s api:%s, want both running", store.statuses["db"], store.statuses["api"])
	}
	if len(store.instances["api"]) != 2 {
		t.Fatalf("api instances = %d, want 2", len(store.instances["api"]))
	}
	for _, spec := range rt.lastSpecs {
		if spec.WorkloadID == "api" {
			for _, pb := range spec.Ports {
				if pb.BindHost {
					t.Fatal("expected static host port NOT to be bound when replicas > 1")
				}
			}
		}
	}

	// 3. Scale api down to 1 -> container count drops to 1.
	store.workloads["api"].DesiredReplicas = 1
	ctrl.ReconcileOnce(ctx)
	if len(store.instances["api"]) != 1 {
		t.Fatalf("api instances after scale down = %d, want 1", len(store.instances["api"]))
	}
}
