package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/devclub-nstru/athena/internal/infraspec"
	"github.com/devclub-nstru/athena/internal/runtime"
	"github.com/devclub-nstru/athena/internal/workload"
)

// Controller reconciles desired workload state in PostgreSQL against actual
// containers in the Runtime, respecting dependency health order.
type Controller struct {
	repo      workload.Repository
	svc       *workload.Service
	rt        runtime.Runtime
	network   string
	interval  time.Duration
	logger    *slog.Logger
	triggerCh chan struct{}
	mu        sync.Mutex // ensures only one reconcile pass runs at a time
}

// NewController constructs a dependency-aware scheduler/reconciler Controller.
func NewController(
	repo workload.Repository,
	svc *workload.Service,
	rt runtime.Runtime,
	network string,
	interval time.Duration,
	logger *slog.Logger,
) *Controller {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	if network == "" {
		network = "athena-net"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Controller{
		repo:      repo,
		svc:       svc,
		rt:        rt,
		network:   network,
		interval:  interval,
		logger:    logger,
		triggerCh: make(chan struct{}, 1),
	}
}

// Trigger requests an immediate non-blocking reconciliation pass.
func (c *Controller) Trigger() {
	select {
	case c.triggerCh <- struct{}{}:
	default:
	}
}

// Start runs the reconciliation loop until ctx is canceled.
func (c *Controller) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-c.triggerCh:
				c.ReconcileOnce(ctx)
			case <-ticker.C:
				c.ReconcileOnce(ctx)
			}
		}
	}()
}

// ReconcileOnce performs a single dependency-ordered reconciliation pass.
func (c *Controller) ReconcileOnce(ctx context.Context) {
	if c.rt == nil || !c.rt.IsHealthy() {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.rt.EnsureNetwork(ctx, c.network); err != nil {
		c.logger.Warn("scheduler failed to ensure docker network", "network", c.network, "error", err)
		return
	}

	workloads, err := c.repo.ListWorkloads(ctx, "", "")
	if err != nil {
		c.logger.Warn("scheduler failed to list workloads", "error", err)
		return
	}

	containers, err := c.rt.ListManagedContainers(ctx)
	if err != nil {
		c.logger.Warn("scheduler failed to list managed containers", "error", err)
		return
	}

	byWorkload := make(map[string][]runtime.ContainerInfo)
	knownWorkloads := make(map[string]workload.Workload, len(workloads))
	for _, w := range workloads {
		knownWorkloads[w.ID] = w
	}
	for _, ct := range containers {
		if _, ok := knownWorkloads[ct.WorkloadID]; !ok {
			// Workload was deleted in DB: clean up orphan container.
			_ = c.rt.StopContainer(ctx, ct.ID, 10)
			_ = c.rt.RemoveContainer(ctx, ct.ID, true)
			continue
		}
		byWorkload[ct.WorkloadID] = append(byWorkload[ct.WorkloadID], ct)
	}

	edges, err := c.repo.ListDependencyEdges(ctx)
	if err != nil {
		c.logger.Warn("scheduler failed to load dependency edges", "error", err)
		return
	}

	// Track live status during this pass so newly started dependencies unlock
	// downstream services on the same or next pass.
	liveStatus := make(map[string]workload.Status, len(workloads))
	for _, w := range workloads {
		liveStatus[w.ID] = w.Status
	}

	for _, w := range workloads {
		status := c.reconcileWorkload(ctx, w, byWorkload[w.ID], edges[w.ID], liveStatus)
		liveStatus[w.ID] = status
	}
}

func (c *Controller) reconcileWorkload(
	ctx context.Context,
	w workload.Workload,
	existing []runtime.ContainerInfo,
	depIDs []string,
	liveStatus map[string]workload.Status,
) workload.Status {
	// 1. Desired replicas == 0: stop & remove all containers.
	if w.DesiredReplicas == 0 {
		for _, ct := range existing {
			_ = c.rt.StopContainer(ctx, ct.ID, 10)
			_ = c.rt.RemoveContainer(ctx, ct.ID, true)
		}
		_ = c.repo.ReplaceInstances(ctx, w.ID, nil)
		_ = c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusStopped, "")
		return workload.StatusStopped
	}

	// 2. Respect dependency health order.
	for _, depID := range depIDs {
		if liveStatus[depID] != workload.StatusRunning {
			_ = c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusWaitingDeps, "waiting for dependency "+depID)
			return workload.StatusWaitingDeps
		}
	}

	// Sort existing replicas by ReplicaIndex for deterministic scale-down.
	sort.Slice(existing, func(i, j int) bool {
		return existing[i].ReplicaIndex < existing[j].ReplicaIndex
	})

	usedIndices := make(map[int]runtime.ContainerInfo, len(existing))
	kept := make([]runtime.ContainerInfo, 0, len(existing))
	for _, ct := range existing {
		if ct.ReplicaIndex >= w.DesiredReplicas {
			_ = c.rt.StopContainer(ctx, ct.ID, 10)
			_ = c.rt.RemoveContainer(ctx, ct.ID, true)
			continue
		}
		usedIndices[ct.ReplicaIndex] = ct
		kept = append(kept, ct)
	}

	// 3. Scale up any missing replicas.
	var lastErr string
	missing := w.DesiredReplicas - len(usedIndices)
	if missing > 0 {
		_ = c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusPulling, "")
		if err := c.rt.PullImage(ctx, w.Image); err != nil {
			c.logger.Warn("pull image failed", "workload", w.Slug, "image", w.Image, "error", err)
			lastErr = err.Error()
		}

		ports, _ := c.repo.ListPorts(ctx, w.ID)
		env, _ := c.svc.DecryptAllEnv(ctx, w.ID)
		bindings := buildPortBindings(ports, w.DesiredReplicas == 1)
		volMounts := make([]runtime.VolumeMount, 0, len(w.Volumes))
		for _, v := range w.Volumes {
			if v.Name != "" && v.ContainerPath != "" {
				volMounts = append(volMounts, runtime.VolumeMount{
					VolumeName:    infraspec.DockerVolumeName(w.Slug, v.Name),
					ContainerPath: v.ContainerPath,
				})
			}
		}

		for idx := 0; idx < w.DesiredReplicas; idx++ {
			if _, ok := usedIndices[idx]; ok {
				continue
			}
			name := fmt.Sprintf("athena-%s-%d", w.Slug, idx)
			cmd, finalVols := buildSpecCommandAndVolumes(w, env, volMounts)
			spec := runtime.ContainerSpec{
				Name:         name,
				Image:        w.Image,
				Cmd:          cmd,
				WorkloadID:   w.ID,
				WorkloadName: w.Slug,
				ReplicaIndex: idx,
				Network:      c.network,
				Env:          env,
				Ports:        bindings,
				Volumes:      finalVols,
				Aliases:      []string{w.Slug},
			}
			id, err := c.rt.CreateAndStartContainer(ctx, spec)
			if err != nil {
				c.logger.Error("create/start replica failed", "workload", w.Slug, "replica", idx, "error", err)
				lastErr = err.Error()
				continue
			}
			kept = append(kept, runtime.ContainerInfo{
				ID:           id,
				Name:         name,
				Image:        w.Image,
				WorkloadID:   w.ID,
				ReplicaIndex: idx,
				State:        "running",
				HealthStatus: "none",
			})
		}
	}

	// 4. Sync observed instances and compute workload status.
	instances := make([]workload.Instance, 0, len(kept))
	runningCount := 0
	for _, ct := range kept {
		if ct.State == "running" && ct.HealthStatus != "unhealthy" {
			runningCount++
		}
		instances = append(instances, workload.Instance{
			WorkloadID:    w.ID,
			ReplicaIndex:  ct.ReplicaIndex,
			ContainerID:   ct.ID,
			ContainerName: ct.Name,
			NodeName:      "local",
			State:         ct.State,
			HealthStatus:  ct.HealthStatus,
			HostPorts:     ct.HostPorts,
		})
	}
	_ = c.repo.ReplaceInstances(ctx, w.ID, instances)

	status := workload.StatusDegraded
	switch {
	case runningCount == w.DesiredReplicas:
		status = workload.StatusRunning
		lastErr = ""
	case runningCount == 0 && lastErr != "":
		status = workload.StatusFailed
	}
	_ = c.repo.UpdateWorkloadStatus(ctx, w.ID, status, lastErr)
	return status
}

// buildPortBindings binds explicit host ports only when replicas == 1 so
// scaling above 1 replica never causes host port collisions.
func buildPortBindings(ports []workload.Port, bindExplicitHost bool) []runtime.PortBinding {
	out := make([]runtime.PortBinding, 0, len(ports))
	for _, p := range ports {
		pb := runtime.PortBinding{
			ContainerPort: p.ContainerPort,
			Protocol:      p.Protocol,
		}
		if bindExplicitHost && p.HostPort != nil && *p.HostPort > 0 {
			pb.HostPort = *p.HostPort
			pb.BindHost = true
		}
		out = append(out, pb)
	}
	return out
}

// buildSpecCommandAndVolumes delegates startup Cmd and conditional volume
// resolution to the infraspec module so scheduler stays spec-agnostic.
func buildSpecCommandAndVolumes(w workload.Workload, env []string, vols []runtime.VolumeMount) ([]string, []runtime.VolumeMount) {
	if w.SpecID == nil || *w.SpecID == "" {
		return nil, vols
	}
	spec := infraspec.FindByID(*w.SpecID)
	if spec == nil {
		return nil, vols
	}
	envMap := infraspec.EnvMap(env)
	cmd := spec.BuildCommand(envMap)
	allowed := spec.ResolveVolumes(envMap)
	if len(allowed) == len(spec.Volumes) {
		return cmd, vols
	}
	allowedNames := make(map[string]struct{}, len(allowed))
	for _, v := range allowed {
		allowedNames[infraspec.DockerVolumeName(w.Slug, v.Name)] = struct{}{}
	}
	filtered := make([]runtime.VolumeMount, 0, len(vols))
	for _, vm := range vols {
		if _, ok := allowedNames[vm.VolumeName]; ok {
			filtered = append(filtered, vm)
		}
	}
	return cmd, filtered
}
