package scheduler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/devclub-nstru/athena/internal/infraspec"
	"github.com/devclub-nstru/athena/internal/runtime"
	"github.com/devclub-nstru/athena/internal/workload"
)

// WorkloadStore is the narrow persistence seam scheduler needs from workload.
type WorkloadStore interface {
	ListWorkloads(ctx context.Context, projectID string, kind workload.Kind) ([]workload.Workload, error)
	ListDependencyEdges(ctx context.Context) (map[string][]string, error)
	ListPorts(ctx context.Context, workloadID string) ([]workload.Port, error)
	ReplaceInstances(ctx context.Context, workloadID string, instances []workload.Instance) error
	UpdateWorkloadStatus(ctx context.Context, workloadID string, status workload.Status, lastError string) error
}

// EnvDecryptor decrypts a workload's environment variables for container launch.
type EnvDecryptor interface {
	DecryptAllEnv(ctx context.Context, workloadID string) ([]string, error)
}

// ContainerRuntime is the narrow orchestration seam scheduler needs from Docker.
type ContainerRuntime interface {
	IsHealthy() bool
	EnsureNetwork(ctx context.Context, name string) error
	PullImage(ctx context.Context, image string) error
	CreateAndStartContainer(ctx context.Context, spec runtime.ContainerSpec) (string, error)
	StopContainer(ctx context.Context, containerID string, timeoutSeconds int) error
	RemoveContainer(ctx context.Context, containerID string, force bool) error
	RemoveVolume(ctx context.Context, name string, force bool) error
	ListManagedContainers(ctx context.Context) ([]runtime.ContainerInfo, error)
}

// Controller reconciles desired workload state in PostgreSQL against actual
// containers in the Runtime, respecting dependency health order. It is the sole
// owner of Docker container and volume lifecycle mutations.
type Controller struct {
	repo      WorkloadStore
	svc       EnvDecryptor
	rt        ContainerRuntime
	network   string
	interval  time.Duration
	logger    *slog.Logger
	triggerCh chan struct{}
	mu        sync.Mutex // serializes ReconcileOnce with DeleteWorkload & RecreateWorkload
}

// NewController constructs a dependency-aware scheduler/reconciler Controller.
func NewController(
	repo WorkloadStore,
	svc EnvDecryptor,
	rt ContainerRuntime,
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

// DeleteWorkload serializes DB deletion and live Docker container/volume cleanup
// under c.mu so a concurrent reconcile pass can never resurrect a deleted workload
// or leak its recreated volumes. DB deletion runs first so a DB failure never
// destroys persistent volumes.
func (c *Controller) DeleteWorkload(ctx context.Context, w *workload.Workload, deleteDB func(ctx context.Context) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := deleteDB(ctx); err != nil {
		return err
	}

	c.removeLiveContainers(ctx, w.ID)
	c.removeNamedVolumes(ctx, w)
	return nil
}

// RecreateWorkload serializes container (and optional volume) teardown with
// reconciliation, clears observed instances, resets status to pending, and
// schedules an immediate reconcile pass.
func (c *Controller) RecreateWorkload(ctx context.Context, w *workload.Workload, resetVolumes bool) error {
	c.mu.Lock()
	c.removeLiveContainers(ctx, w.ID)
	if resetVolumes {
		c.removeNamedVolumes(ctx, w)
	}
	if err := c.repo.ReplaceInstances(ctx, w.ID, nil); err != nil {
		c.logger.Warn("scheduler failed to clear instances on recreate", "workload_id", w.ID, "error", err)
	}
	if err := c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusPending, ""); err != nil {
		c.logger.Warn("scheduler failed to reset status on recreate", "workload_id", w.ID, "error", err)
	}
	c.mu.Unlock()

	c.Trigger()
	return nil
}

func (c *Controller) removeLiveContainers(ctx context.Context, workloadID string) {
	if c.rt == nil || !c.rt.IsHealthy() {
		return
	}
	containers, err := c.rt.ListManagedContainers(ctx)
	if err != nil {
		c.logger.Warn("scheduler failed to list managed containers for removal", "workload_id", workloadID, "error", err)
		return
	}
	for _, ct := range containers {
		if ct.WorkloadID != workloadID {
			continue
		}
		if err := c.rt.StopContainer(ctx, ct.ID, 10); err != nil {
			c.logger.Warn("stop container failed", "container_id", ct.ID, "error", err)
		}
		if err := c.rt.RemoveContainer(ctx, ct.ID, true); err != nil {
			c.logger.Warn("remove container failed", "container_id", ct.ID, "error", err)
		}
	}
}

func (c *Controller) removeNamedVolumes(ctx context.Context, w *workload.Workload) {
	if c.rt == nil || !c.rt.IsHealthy() || w == nil {
		return
	}
	for _, v := range w.Volumes {
		if v.Name == "" {
			continue
		}
		volName := infraspec.DockerVolumeName(w.Slug, v.Name)
		if err := c.rt.RemoveVolume(ctx, volName, true); err != nil {
			c.logger.Warn("remove volume failed", "volume", volName, "error", err)
		}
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

	ordered := topoSortWorkloads(workloads, edges)

	// Track live status during this pass so newly started dependencies unlock
	// downstream services on the same pass.
	liveStatus := make(map[string]workload.Status, len(ordered))
	for _, w := range ordered {
		liveStatus[w.ID] = w.Status
	}

	for _, w := range ordered {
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
		if err := c.repo.ReplaceInstances(ctx, w.ID, nil); err != nil {
			c.logger.Warn("scheduler failed to clear stopped instances", "workload_id", w.ID, "error", err)
		}
		if err := c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusStopped, ""); err != nil {
			c.logger.Warn("scheduler failed to set stopped status", "workload_id", w.ID, "error", err)
		}
		return workload.StatusStopped
	}

	// 2. Respect dependency health order.
	for _, depID := range depIDs {
		if liveStatus[depID] != workload.StatusRunning {
			if err := c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusWaitingDeps, "waiting for dependency "+depID); err != nil {
				c.logger.Warn("scheduler failed to set waiting_deps status", "workload_id", w.ID, "error", err)
			}
			return workload.StatusWaitingDeps
		}
	}

	// 3. Load desired runtime spec (ports, decrypted env, cmd, volumes) and compute spec hash.
	ports, err := c.repo.ListPorts(ctx, w.ID)
	if err != nil {
		msg := "failed to load ports: " + err.Error()
		c.logger.Error("scheduler failed to load workload ports", "workload", w.Slug, "error", err)
		if stErr := c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusFailed, msg); stErr != nil {
			c.logger.Warn("scheduler failed to set failed status", "workload_id", w.ID, "error", stErr)
		}
		return workload.StatusFailed
	}
	env, err := c.svc.DecryptAllEnv(ctx, w.ID)
	if err != nil {
		msg := "failed to decrypt env vars: " + err.Error()
		c.logger.Error("scheduler failed to decrypt workload env", "workload", w.Slug, "error", err)
		if stErr := c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusFailed, msg); stErr != nil {
			c.logger.Warn("scheduler failed to set failed status", "workload_id", w.ID, "error", stErr)
		}
		return workload.StatusFailed
	}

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
	cmd, finalVols := buildSpecCommandAndVolumes(w, env, volMounts)
	desiredHash := computeSpecHash(w.Image, cmd, env, bindings, finalVols)

	// Sort existing replicas by ReplicaIndex for deterministic scale-down.
	sort.Slice(existing, func(i, j int) bool {
		return existing[i].ReplicaIndex < existing[j].ReplicaIndex
	})

	usedIndices := make(map[int]runtime.ContainerInfo, len(existing))
	kept := make([]runtime.ContainerInfo, 0, len(existing))
	for _, ct := range existing {
		// Remove excess replicas, non-running (exited/dead/created) containers,
		// duplicate replica indices, or containers whose spec hash has drifted.
		_, dup := usedIndices[ct.ReplicaIndex]
		drifted := ct.SpecHash != desiredHash
		notRunning := ct.State != "running"
		if ct.ReplicaIndex >= w.DesiredReplicas || dup || notRunning || drifted {
			_ = c.rt.StopContainer(ctx, ct.ID, 10)
			_ = c.rt.RemoveContainer(ctx, ct.ID, true)
			continue
		}
		usedIndices[ct.ReplicaIndex] = ct
		kept = append(kept, ct)
	}

	// 4. Scale up / recreate any missing replicas.
	var lastErr string
	missing := w.DesiredReplicas - len(usedIndices)
	if missing > 0 {
		if err := c.repo.UpdateWorkloadStatus(ctx, w.ID, workload.StatusPulling, ""); err != nil {
			c.logger.Warn("scheduler failed to set pulling status", "workload_id", w.ID, "error", err)
		}
		if err := c.rt.PullImage(ctx, w.Image); err != nil {
			c.logger.Warn("pull image failed", "workload", w.Slug, "image", w.Image, "error", err)
			lastErr = err.Error()
		}

		for idx := 0; idx < w.DesiredReplicas; idx++ {
			if _, ok := usedIndices[idx]; ok {
				continue
			}
			name := fmt.Sprintf("athena-%s-%d", w.Slug, idx)
			spec := runtime.ContainerSpec{
				Name:         name,
				Image:        w.Image,
				Cmd:          cmd,
				WorkloadID:   w.ID,
				WorkloadName: w.Slug,
				ReplicaIndex: idx,
				SpecHash:     desiredHash,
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
				SpecHash:     desiredHash,
				State:        "running",
				HealthStatus: "none",
			})
		}
	}

	// 5. Sync observed instances and compute workload status.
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
	if err := c.repo.ReplaceInstances(ctx, w.ID, instances); err != nil {
		c.logger.Warn("scheduler failed to sync instances", "workload_id", w.ID, "error", err)
	}

	status := workload.StatusDegraded
	switch {
	case runningCount == w.DesiredReplicas:
		status = workload.StatusRunning
		lastErr = ""
	case runningCount == 0 && lastErr != "":
		status = workload.StatusFailed
	}
	if err := c.repo.UpdateWorkloadStatus(ctx, w.ID, status, lastErr); err != nil {
		c.logger.Warn("scheduler failed to update workload status", "workload_id", w.ID, "status", status, "error", err)
	}
	return status
}

// topoSortWorkloads orders workloads so every dependency appears before the
// workloads that depend on it (Kahn's algorithm, preserving original input
// order as a deterministic tie-breaker).
func topoSortWorkloads(workloads []workload.Workload, edges map[string][]string) []workload.Workload {
	if len(workloads) <= 1 {
		return workloads
	}
	indexByID := make(map[string]int, len(workloads))
	for i, w := range workloads {
		indexByID[w.ID] = i
	}

	inDegree := make(map[string]int, len(workloads))
	dependents := make(map[string][]string, len(workloads))
	for _, w := range workloads {
		seen := make(map[string]struct{}, len(edges[w.ID]))
		for _, depID := range edges[w.ID] {
			if depID == w.ID {
				continue
			}
			if _, exists := indexByID[depID]; !exists {
				continue
			}
			if _, dup := seen[depID]; dup {
				continue
			}
			seen[depID] = struct{}{}
			inDegree[w.ID]++
			dependents[depID] = append(dependents[depID], w.ID)
		}
	}

	ready := make([]string, 0, len(workloads))
	for _, w := range workloads {
		if inDegree[w.ID] == 0 {
			ready = append(ready, w.ID)
		}
	}

	result := make([]workload.Workload, 0, len(workloads))
	placed := make(map[string]bool, len(workloads))
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		if placed[id] {
			continue
		}
		placed[id] = true
		result = append(result, workloads[indexByID[id]])

		nextReady := false
		for _, childID := range dependents[id] {
			inDegree[childID]--
			if inDegree[childID] == 0 {
				ready = append(ready, childID)
				nextReady = true
			}
		}
		if nextReady && len(ready) > 1 {
			sort.Slice(ready, func(i, j int) bool {
				return indexByID[ready[i]] < indexByID[ready[j]]
			})
		}
	}

	// Fallback: append any remaining workloads (e.g. if a cycle existed in DB).
	if len(result) < len(workloads) {
		for _, w := range workloads {
			if !placed[w.ID] {
				result = append(result, w)
			}
		}
	}
	return result
}

// computeSpecHash produces a deterministic digest of the desired container
// runtime specification so any image, cmd, env, port, or volume change triggers
// container replacement on the next reconcile pass.
func computeSpecHash(
	image string,
	cmd []string,
	env []string,
	ports []runtime.PortBinding,
	vols []runtime.VolumeMount,
) string {
	h := sha256.New()
	fmt.Fprintf(h, "image=%s\n", image)
	fmt.Fprintf(h, "cmd=%s\n", strings.Join(cmd, "\x00"))

	sortedEnv := append([]string(nil), env...)
	sort.Strings(sortedEnv)
	for _, e := range sortedEnv {
		fmt.Fprintf(h, "env=%s\n", e)
	}

	sortedPorts := append([]runtime.PortBinding(nil), ports...)
	sort.Slice(sortedPorts, func(i, j int) bool {
		if sortedPorts[i].ContainerPort != sortedPorts[j].ContainerPort {
			return sortedPorts[i].ContainerPort < sortedPorts[j].ContainerPort
		}
		if sortedPorts[i].Protocol != sortedPorts[j].Protocol {
			return sortedPorts[i].Protocol < sortedPorts[j].Protocol
		}
		return sortedPorts[i].HostPort < sortedPorts[j].HostPort
	})
	for _, p := range sortedPorts {
		fmt.Fprintf(h, "port=%d:%d:%s:%t\n", p.ContainerPort, p.HostPort, p.Protocol, p.BindHost)
	}

	sortedVols := append([]runtime.VolumeMount(nil), vols...)
	sort.Slice(sortedVols, func(i, j int) bool {
		if sortedVols[i].VolumeName != sortedVols[j].VolumeName {
			return sortedVols[i].VolumeName < sortedVols[j].VolumeName
		}
		return sortedVols[i].ContainerPath < sortedVols[j].ContainerPath
	})
	for _, v := range sortedVols {
		fmt.Fprintf(h, "vol=%s:%s\n", v.VolumeName, v.ContainerPath)
	}

	return hex.EncodeToString(h.Sum(nil))[:16]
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
