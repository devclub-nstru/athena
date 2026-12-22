package scheduler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/devclub-nstru/athena/internal/crypto"
	"github.com/devclub-nstru/athena/internal/runtime"
	"github.com/devclub-nstru/athena/internal/workload"
)

type fakeRuntime struct {
	healthy        bool
	containers     map[string]runtime.ContainerInfo
	lastSpecs      []runtime.ContainerSpec
	removedVolumes []string
	seq            int
}

func (f *fakeRuntime) Ping(_ context.Context) error                    { return nil }
func (f *fakeRuntime) IsHealthy() bool                                 { return f.healthy }
func (f *fakeRuntime) StartMonitor(_ context.Context)                  {}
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
		SpecHash:     spec.SpecHash,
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
func (f *fakeRuntime) RemoveVolume(_ context.Context, name string, _ bool) error {
	f.removedVolumes = append(f.removedVolumes, name)
	return nil
}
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
	order     []string
	workloads map[string]*workload.Workload
	edges     map[string][]string
	ports     map[string][]workload.Port
	envVars   map[string][]workload.EnvVarRecord
	envErr    error
	statuses  map[string]workload.Status
	lastErrs  map[string]string
	instances map[string][]workload.Instance
}

func (s *fakeStore) ListWorkloads(_ context.Context, _ string, _ workload.Kind) ([]workload.Workload, error) {
	order := s.order
	if len(order) == 0 {
		for id := range s.workloads {
			order = append(order, id)
		}
	}
	out := make([]workload.Workload, 0, len(order))
	for _, id := range order {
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
func (s *fakeStore) ListEnvVars(_ context.Context, id string) ([]workload.EnvVarRecord, error) {
	if s.envErr != nil {
		return nil, s.envErr
	}
	return s.envVars[id], nil
}
func (s *fakeStore) ReplaceInstances(_ context.Context, id string, insts []workload.Instance) error {
	s.instances[id] = insts
	return nil
}
func (s *fakeStore) UpdateWorkloadStatus(_ context.Context, id string, st workload.Status, lastErr string) error {
	s.statuses[id] = st
	if s.lastErrs != nil {
		s.lastErrs[id] = lastErr
	}
	if w, ok := s.workloads[id]; ok {
		w.Status = st
	}
	return nil
}

func TestControllerReverseOrderTopologicalSortAndScaling(t *testing.T) {
	ctx := context.Background()
	hostPort := 8080
	store := &fakeStore{
		// Deliberately return dependent ("api") BEFORE its dependency ("db").
		order: []string{"api", "db"},
		workloads: map[string]*workload.Workload{
			"db":  {ID: "db", Slug: "postgres", Image: "postgres:18-alpine", Kind: workload.KindInfra, DesiredReplicas: 0, Status: workload.StatusPending},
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

	// 1. With db stopped, api must stay waiting_deps.
	ctrl.ReconcileOnce(ctx)
	if store.statuses["db"] != workload.StatusStopped {
		t.Fatalf("db status = %s, want stopped", store.statuses["db"])
	}
	if store.statuses["api"] != workload.StatusWaitingDeps {
		t.Fatalf("api status = %s, want waiting_deps", store.statuses["api"])
	}

	// 2. Scale db up to 1 -> topological sort must reconcile db BEFORE api in a SINGLE pass.
	store.workloads["db"].DesiredReplicas = 1
	ctrl.ReconcileOnce(ctx)
	if store.statuses["db"] != workload.StatusRunning || store.statuses["api"] != workload.StatusRunning {
		t.Fatalf("statuses = db:%s api:%s, want both running in one pass", store.statuses["db"], store.statuses["api"])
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

func TestControllerConvergesSpecDriftAndDeadContainers(t *testing.T) {
	ctx := context.Background()
	cipher, _ := crypto.NewCipherFromBytes([]byte("test-key"))
	encV1, _ := cipher.Encrypt("v1")
	encV2, _ := cipher.Encrypt("v2")

	store := &fakeStore{
		order: []string{"app"},
		workloads: map[string]*workload.Workload{
			"app": {ID: "app", Slug: "app", Image: "nginx:1.26", Kind: workload.KindService, DesiredReplicas: 1, Status: workload.StatusPending},
		},
		envVars: map[string][]workload.EnvVarRecord{
			"app": {{Key: "MODE", ValueEncrypted: encV1}},
		},
		statuses:  make(map[string]workload.Status),
		lastErrs:  make(map[string]string),
		instances: make(map[string][]workload.Instance),
	}
	rt := &fakeRuntime{healthy: true, containers: make(map[string]runtime.ContainerInfo)}
	svc := workload.NewService(store, cipher, nil, nil)
	ctrl := NewController(store, svc, rt, "athena-net", 0, nil)

	// Initial boot
	ctrl.ReconcileOnce(ctx)
	firstID := store.instances["app"][0].ContainerID

	// No drift -> container stays untouched
	ctrl.ReconcileOnce(ctx)
	if store.instances["app"][0].ContainerID != firstID {
		t.Fatalf("expected stable container %s, got %s", firstID, store.instances["app"][0].ContainerID)
	}

	// Env drift -> container is replaced automatically
	store.envVars["app"] = []workload.EnvVarRecord{{Key: "MODE", ValueEncrypted: encV2}}
	ctrl.ReconcileOnce(ctx)
	secondID := store.instances["app"][0].ContainerID
	if secondID == firstID {
		t.Fatal("expected container replacement on env drift")
	}

	// Image drift -> container is replaced automatically
	store.workloads["app"].Image = "nginx:1.27"
	ctrl.ReconcileOnce(ctx)
	thirdID := store.instances["app"][0].ContainerID
	if thirdID == secondID {
		t.Fatal("expected container replacement on image drift")
	}

	// Exited/dead container -> auto-recovered back to running
	c := rt.containers[thirdID]
	c.State = "exited"
	rt.containers[thirdID] = c
	ctrl.ReconcileOnce(ctx)
	fourthID := store.instances["app"][0].ContainerID
	if fourthID == thirdID || store.statuses["app"] != workload.StatusRunning {
		t.Fatalf("expected exited container to be auto-recovered; id=%s status=%s", fourthID, store.statuses["app"])
	}
}

func TestControllerPropagatesEnvDecryptErrors(t *testing.T) {
	ctx := context.Background()
	cipher, _ := crypto.NewCipherFromBytes([]byte("test-key"))
	store := &fakeStore{
		order: []string{"app"},
		workloads: map[string]*workload.Workload{
			"app": {ID: "app", Slug: "app", Image: "nginx:alpine", Kind: workload.KindService, DesiredReplicas: 1, Status: workload.StatusPending},
		},
		envErr:    errors.New("db timeout"),
		statuses:  make(map[string]workload.Status),
		lastErrs:  make(map[string]string),
		instances: make(map[string][]workload.Instance),
	}
	rt := &fakeRuntime{healthy: true, containers: make(map[string]runtime.ContainerInfo)}
	svc := workload.NewService(store, cipher, nil, nil)
	ctrl := NewController(store, svc, rt, "athena-net", 0, nil)

	ctrl.ReconcileOnce(ctx)
	if store.statuses["app"] != workload.StatusFailed {
		t.Fatalf("status = %s, want failed", store.statuses["app"])
	}
	if len(rt.containers) != 0 {
		t.Fatalf("expected 0 containers started when env decrypt fails, got %d", len(rt.containers))
	}
}

func TestControllerDeleteWorkloadSafety(t *testing.T) {
	ctx := context.Background()
	cipher, _ := crypto.NewCipherFromBytes([]byte("test-key"))
	wl := &workload.Workload{
		ID:              "pg1",
		Slug:            "shared-pg",
		Image:           "postgres:18-alpine",
		DesiredReplicas: 1,
		Volumes:         []workload.VolumeMount{{Name: "pgdata", ContainerPath: "/var/lib/postgresql"}},
	}
	store := &fakeStore{
		order:     []string{"pg1"},
		workloads: map[string]*workload.Workload{"pg1": wl},
		statuses:  make(map[string]workload.Status),
		instances: make(map[string][]workload.Instance),
	}
	rt := &fakeRuntime{healthy: true, containers: make(map[string]runtime.ContainerInfo)}
	svc := workload.NewService(store, cipher, nil, nil)
	ctrl := NewController(store, svc, rt, "athena-net", 0, nil)

	ctrl.ReconcileOnce(ctx)
	if len(rt.containers) != 1 {
		t.Fatalf("expected 1 running container, got %d", len(rt.containers))
	}

	// If DB delete fails, containers and volumes must NOT be touched.
	err := ctrl.DeleteWorkload(ctx, wl, func(_ context.Context) error {
		return errors.New("db unavailable")
	})
	if err == nil {
		t.Fatal("expected error from failed DB delete")
	}
	if len(rt.containers) != 1 || len(rt.removedVolumes) != 0 {
		t.Fatalf("containers/volumes were destroyed despite failed DB delete")
	}

	// When DB delete succeeds, live container and named volume are removed.
	if err := ctrl.DeleteWorkload(ctx, wl, func(_ context.Context) error {
		delete(store.workloads, "pg1")
		return nil
	}); err != nil {
		t.Fatalf("DeleteWorkload failed: %v", err)
	}
	if len(rt.containers) != 0 {
		t.Fatalf("expected 0 containers after delete, got %d", len(rt.containers))
	}
	if len(rt.removedVolumes) != 1 || rt.removedVolumes[0] != "athena-shared-pg-pgdata" {
		t.Fatalf("removedVolumes = %v, want [athena-shared-pg-pgdata]", rt.removedVolumes)
	}
}
