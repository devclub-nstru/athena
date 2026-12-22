package workload

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/crypto"
	"github.com/devclub-nstru/athena/internal/infraspec"
)

// LogRuntime is the narrow runtime seam workload needs for health checks and log streaming.
type LogRuntime interface {
	IsHealthy() bool
	GetContainerLogs(ctx context.Context, containerID string, tail int) (string, error)
	StreamContainerLogs(ctx context.Context, containerID string, tail int) (io.ReadCloser, error)
}

// LifecycleCoordinator serializes destructive container/volume mutations with
// the background reconciler so scheduler remains the sole Docker mutator.
type LifecycleCoordinator interface {
	Trigger()
	DeleteWorkload(ctx context.Context, w *Workload, deleteDB func(ctx context.Context) error) error
	RecreateWorkload(ctx context.Context, w *Workload, resetVolumes bool) error
}

// Service manages projects, services, shared infra, encrypted env vars, and
// dependency graphs.
type Service struct {
	repo        Repository
	cipher      *crypto.Cipher
	audit       *audit.Service
	rt          LogRuntime
	logger      *slog.Logger
	coordinator LifecycleCoordinator
}

// NewService constructs a workload Service.
func NewService(repo Repository, cipher *crypto.Cipher, auditSvc *audit.Service, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		repo:   repo,
		cipher: cipher,
		audit:  auditSvc,
		logger: logger,
	}
}

// SetRuntime attaches the container runtime for live log streaming and exec checks.
func (s *Service) SetRuntime(rt LogRuntime) {
	s.rt = rt
}

// SetCoordinator attaches the scheduler LifecycleCoordinator.
func (s *Service) SetCoordinator(c LifecycleCoordinator) {
	s.coordinator = c
}

func (s *Service) notifyScheduler() {
	if s.coordinator != nil {
		s.coordinator.Trigger()
	}
}

func (s *Service) recordAudit(ctx context.Context, e audit.Event) {
	if s.audit != nil {
		s.audit.Record(ctx, e)
	}
}

// --- Projects ---

func (s *Service) CreateProject(ctx context.Context, actorID, actorRole string, req CreateProjectRequest) (*Project, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperror.BadRequest("invalid_name", "project name is required")
	}
	slug := Slugify(req.Slug)
	if slug == "" {
		slug = Slugify(name)
	}
	if slug == "" {
		return nil, apperror.BadRequest("invalid_slug", "could not derive a valid slug")
	}

	var createdBy *string
	if actorID != "" {
		createdBy = &actorID
	}
	p, err := s.repo.CreateProject(ctx, &Project{
		Name:        name,
		Slug:        slug,
		Description: strings.TrimSpace(req.Description),
		CreatedBy:   createdBy,
	})
	if errors.Is(err, ErrConflict) {
		return nil, apperror.Conflict("slug_exists", "a project with this slug already exists")
	}
	if err != nil {
		s.logger.Error("create project failed", "error", err)
		return nil, apperror.Internal("failed to create project")
	}

	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionProjectCreated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetProject,
		TargetID:   p.ID,
		Metadata:   map[string]any{"slug": p.Slug, "name": p.Name},
	})
	return p, nil
}

func (s *Service) ListProjects(ctx context.Context) ([]Project, error) {
	projects, err := s.repo.ListProjects(ctx)
	if err != nil {
		s.logger.Error("list projects failed", "error", err)
		return nil, apperror.Internal("failed to list projects")
	}
	return projects, nil
}

func (s *Service) GetProjectDetail(ctx context.Context, id string) (*ProjectDetailResponse, error) {
	p, err := s.repo.FindProjectByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("project_not_found", "project not found")
	}
	if err != nil {
		return nil, apperror.Internal("failed to load project")
	}
	workloads, err := s.repo.ListWorkloads(ctx, id, "")
	if err != nil {
		return nil, apperror.Internal("failed to list project workloads")
	}
	shared, err := s.repo.ListProjectSharedInfra(ctx, id)
	if err != nil {
		return nil, apperror.Internal("failed to list shared infra")
	}
	allEdges, err := s.repo.ListDependencyEdges(ctx)
	if err != nil {
		return nil, apperror.Internal("failed to load dependency edges")
	}
	inProject := make(map[string]bool, len(workloads)+len(shared))
	for _, w := range workloads {
		inProject[w.ID] = true
	}
	for _, w := range shared {
		inProject[w.ID] = true
	}
	edges := make([]DependencyEdge, 0)
	for wID, deps := range allEdges {
		if !inProject[wID] {
			continue
		}
		for _, depID := range deps {
			if inProject[depID] {
				edges = append(edges, DependencyEdge{WorkloadID: wID, DependsOnID: depID})
			}
		}
	}
	return &ProjectDetailResponse{Project: *p, Workloads: workloads, SharedInfra: shared, Edges: edges}, nil
}

func (s *Service) UpdateProject(ctx context.Context, id string, req UpdateProjectRequest) (*Project, error) {
	p, err := s.repo.UpdateProject(ctx, id, req.Name, req.Description)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("project_not_found", "project not found")
	}
	if err != nil {
		return nil, apperror.Internal("failed to update project")
	}
	return p, nil
}

func (s *Service) DeleteProject(ctx context.Context, actorID, actorRole, id string) error {
	err := s.repo.DeleteProject(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return apperror.NotFound("project_not_found", "project not found")
	}
	if err != nil {
		return apperror.Internal("failed to delete project")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionProjectDeleted,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetProject,
		TargetID:   id,
	})
	return nil
}

func (s *Service) SetProjectInfra(ctx context.Context, projectID string, req AttachInfraRequest) error {
	if _, err := s.repo.FindProjectByID(ctx, projectID); errors.Is(err, ErrNotFound) {
		return apperror.NotFound("project_not_found", "project not found")
	} else if err != nil {
		s.logger.Error("load project failed", "project_id", projectID, "error", err)
		return apperror.Internal("failed to load project")
	}
	w, err := s.repo.FindWorkloadByID(ctx, req.WorkloadID)
	if errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "infra workload not found")
	}
	if err != nil {
		return apperror.Internal("failed to load infra workload")
	}
	if w.Kind != KindInfra {
		return apperror.BadRequest("not_infra_workload", "only infra workloads can be attached as shared infra")
	}
	if req.Detach {
		if err := s.repo.DetachSharedInfra(ctx, projectID, req.WorkloadID); err != nil {
			s.logger.Error("detach shared infra failed", "project_id", projectID, "workload_id", req.WorkloadID, "error", err)
			return apperror.Internal("failed to detach shared infra")
		}
		return nil
	}
	if err := s.repo.AttachSharedInfra(ctx, projectID, req.WorkloadID); errors.Is(err, ErrForeignKey) {
		return apperror.BadRequest("invalid_reference", "project or infra workload does not exist")
	} else if err != nil {
		s.logger.Error("attach shared infra failed", "project_id", projectID, "workload_id", req.WorkloadID, "error", err)
		return apperror.Internal("failed to attach shared infra")
	}
	return nil
}

// --- Workloads ---

func (s *Service) CreateWorkload(ctx context.Context, actorID, actorRole string, req CreateWorkloadRequest) (*WorkloadDetailResponse, error) {
	name := strings.TrimSpace(req.Name)
	image := strings.TrimSpace(req.Image)
	if name == "" {
		return nil, apperror.BadRequest("invalid_name", "workload name is required")
	}
	if image == "" {
		return nil, apperror.BadRequest("invalid_image", "docker image is required")
	}
	if req.Kind == "" {
		req.Kind = KindService
	}
	if !req.Kind.IsValid() {
		return nil, apperror.BadRequest("invalid_kind", "kind must be service or infra")
	}
	if req.DesiredReplicas < 0 {
		return nil, apperror.BadRequest("invalid_replicas", "desired_replicas must be >= 0")
	}
	slug := Slugify(req.Slug)
	if slug == "" {
		slug = Slugify(name)
	}
	if slug == "" {
		return nil, apperror.BadRequest("invalid_slug", "could not derive a valid slug")
	}

	ports, err := normalizePorts(req.Ports)
	if err != nil {
		return nil, err
	}
	var createdBy *string
	if actorID != "" {
		createdBy = &actorID
	}

	volumes := req.Volumes
	// If created from a backend infra spec, enforce image, replica rules, and volumes via infraspec.
	if req.SpecID != nil && strings.TrimSpace(*req.SpecID) != "" {
		spec := infraspec.FindByID(strings.TrimSpace(*req.SpecID))
		if spec == nil {
			return nil, apperror.BadRequest("invalid_spec", "unsupported infra spec")
		}
		image = spec.Image
		req.Kind = KindInfra
		if !spec.SupportsReplicas {
			req.DesiredReplicas = 1
		}
		envMap := make(map[string]string, len(req.Env))
		for _, ev := range req.Env {
			envMap[ev.Key] = ev.Value
		}
		resolved := spec.ResolveVolumes(envMap)
		volumes = make([]VolumeMount, 0, len(resolved))
		for _, v := range resolved {
			volumes = append(volumes, VolumeMount{Name: v.Name, ContainerPath: v.ContainerPath})
		}
	}

	// Validate and encrypt env vars upfront before opening a DB transaction.
	envRecords, err := s.prepareEnvRecords(req.Env)
	if err != nil {
		return nil, err
	}

	var w *Workload
	if err := s.repo.WithTx(ctx, func(tx Repository) error {
		created, err := tx.CreateWorkload(ctx, &Workload{
			ProjectID:       req.ProjectID,
			SpecID:          req.SpecID,
			Kind:            req.Kind,
			Name:            name,
			Slug:            slug,
			Image:           image,
			DesiredReplicas: req.DesiredReplicas,
			Status:          StatusPending,
			Volumes:         volumes,
			CreatedBy:       createdBy,
		})
		if errors.Is(err, ErrConflict) {
			return apperror.Conflict("workload_conflict", "a workload with this slug already exists")
		}
		if errors.Is(err, ErrForeignKey) {
			return apperror.BadRequest("invalid_project", "referenced project_id does not exist")
		}
		if err != nil {
			s.logger.Error("create workload failed", "error", err)
			return apperror.Internal("failed to create workload")
		}
		w = created

		if len(ports) > 0 {
			if err := tx.ReplacePorts(ctx, w.ID, ports); err != nil {
				return apperror.Internal("failed to save workload ports")
			}
		}
		if len(envRecords) > 0 {
			for i := range envRecords {
				envRecords[i].WorkloadID = w.ID
			}
			if err := tx.UpsertEnvVars(ctx, w.ID, envRecords); err != nil {
				return apperror.Internal("failed to save environment variables")
			}
		}
		if len(req.DependsOn) > 0 {
			if err := setDependenciesWithRepo(ctx, tx, w.ID, req.DependsOn); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadCreated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   w.ID,
		Metadata:   map[string]any{"slug": w.Slug, "image": w.Image, "kind": string(w.Kind), "replicas": w.DesiredReplicas},
	})
	s.notifyScheduler()
	return s.GetWorkloadDetail(ctx, w.ID)
}

func (s *Service) ListWorkloads(ctx context.Context, projectID string, kind Kind) ([]Workload, error) {
	if kind != "" && !kind.IsValid() {
		return nil, apperror.BadRequest("invalid_kind", "kind must be service or infra")
	}
	out, err := s.repo.ListWorkloads(ctx, projectID, kind)
	if err != nil {
		s.logger.Error("list workloads failed", "error", err)
		return nil, apperror.Internal("failed to list workloads")
	}
	return out, nil
}

func (s *Service) GetWorkloadDetail(ctx context.Context, id string) (*WorkloadDetailResponse, error) {
	w, err := s.repo.FindWorkloadByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return nil, apperror.Internal("failed to load workload")
	}
	for i := range w.Volumes {
		if w.Volumes[i].Name != "" {
			w.Volumes[i].DockerVolumeName = infraspec.DockerVolumeName(w.Slug, w.Volumes[i].Name)
		}
	}
	ports, err := s.repo.ListPorts(ctx, id)
	if err != nil {
		return nil, apperror.Internal("failed to load ports")
	}
	envRecords, err := s.repo.ListEnvVars(ctx, id)
	if err != nil {
		return nil, apperror.Internal("failed to load env vars")
	}
	envViews := make([]EnvVarView, 0, len(envRecords))
	for _, rec := range envRecords {
		val := MaskedSecretValue
		if !rec.IsSecret {
			if dec, err := s.cipher.Decrypt(rec.ValueEncrypted); err == nil {
				val = dec
			}
		}
		envViews = append(envViews, EnvVarView{
			Key:       rec.Key,
			Value:     val,
			IsSecret:  rec.IsSecret,
			UpdatedAt: rec.UpdatedAt,
		})
	}
	deps, _ := s.repo.ListDependencies(ctx, id)
	dependents, _ := s.repo.ListDependents(ctx, id)
	instances, _ := s.repo.ListInstances(ctx, id)

	return &WorkloadDetailResponse{
		Workload:   *w,
		Ports:      ports,
		Env:        envViews,
		DependsOn:  deps,
		Dependents: dependents,
		Instances:  instances,
	}, nil
}

func (s *Service) UpdateWorkload(ctx context.Context, actorID, actorRole, id string, req UpdateWorkloadRequest) (*WorkloadDetailResponse, error) {
	if req.DesiredReplicas != nil && *req.DesiredReplicas < 0 {
		return nil, apperror.BadRequest("invalid_replicas", "desired_replicas must be >= 0")
	}
	var ports []Port
	if req.Ports != nil {
		var err error
		ports, err = normalizePorts(req.Ports)
		if err != nil {
			return nil, err
		}
	}
	var vols []VolumeMount
	if req.Volumes != nil {
		var err error
		vols, err = normalizeVolumes(req.Volumes)
		if err != nil {
			return nil, err
		}
	}

	if err := s.repo.WithTx(ctx, func(tx Repository) error {
		if _, err := tx.UpdateWorkload(ctx, id, req.Name, req.Image, req.DesiredReplicas); errors.Is(err, ErrNotFound) {
			return apperror.NotFound("workload_not_found", "workload not found")
		} else if err != nil {
			return apperror.Internal("failed to update workload")
		}
		if req.Ports != nil {
			if err := tx.ReplacePorts(ctx, id, ports); err != nil {
				return apperror.Internal("failed to update ports")
			}
		}
		if req.Volumes != nil {
			if err := tx.UpdateWorkloadVolumes(ctx, id, vols); err != nil {
				return apperror.Internal("failed to update volumes")
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   id,
	})
	s.notifyScheduler()
	return s.GetWorkloadDetail(ctx, id)
}

func (s *Service) ScaleWorkload(ctx context.Context, actorID, actorRole, id string, desiredReplicas int) (*Workload, error) {
	if desiredReplicas < 0 {
		return nil, apperror.BadRequest("invalid_replicas", "desired_replicas must be >= 0")
	}
	w, err := s.repo.UpdateWorkload(ctx, id, nil, nil, &desiredReplicas)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return nil, apperror.Internal("failed to scale workload")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadScaled,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   id,
		Metadata:   map[string]any{"desired_replicas": desiredReplicas},
	})
	s.notifyScheduler()
	return w, nil
}

// DeleteWorkload removes the workload record along with its Docker containers
// and any named persistent volumes via the serialized scheduler coordinator.
func (s *Service) DeleteWorkload(ctx context.Context, actorID, actorRole, id string) error {
	wl, err := s.repo.FindWorkloadByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return apperror.Internal("failed to load workload")
	}

	deleteDB := func(ctx context.Context) error {
		if err := s.repo.DeleteWorkload(ctx, id); errors.Is(err, ErrNotFound) {
			return apperror.NotFound("workload_not_found", "workload not found")
		} else if err != nil {
			return apperror.Internal("failed to delete workload")
		}
		return nil
	}

	if s.coordinator != nil {
		if err := s.coordinator.DeleteWorkload(ctx, wl, deleteDB); err != nil {
			return err
		}
	} else {
		if err := deleteDB(ctx); err != nil {
			return err
		}
	}

	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadDeleted,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   id,
		Metadata:   map[string]any{"slug": wl.Slug, "volumes_removed": len(wl.Volumes)},
	})
	return nil
}

// RecreateWorkload stops and removes a workload's containers (and optionally
// deletes its persistent volumes so init scripts like Postgres re-run) via
// the serialized scheduler coordinator.
func (s *Service) RecreateWorkload(ctx context.Context, actorID, actorRole, id string, resetVolumes bool) error {
	wl, err := s.repo.FindWorkloadByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return apperror.Internal("failed to load workload")
	}

	if s.coordinator != nil {
		if err := s.coordinator.RecreateWorkload(ctx, wl, resetVolumes); err != nil {
			return err
		}
	} else {
		_ = s.repo.ReplaceInstances(ctx, id, nil)
		_ = s.repo.UpdateWorkloadStatus(ctx, id, StatusPending, "")
	}

	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   id,
		Metadata:   map[string]any{"recreated": true, "reset_volumes": resetVolumes},
	})
	return nil
}

// ResolveExecTarget resolves a running container and decrypted environment for
// a curated infra workload, forming the narrow seam consumed by internal/infraops.
func (s *Service) ResolveExecTarget(ctx context.Context, workloadID, expectedSpecID string) (*ExecTarget, error) {
	if s.rt == nil || !s.rt.IsHealthy() {
		return nil, apperror.ServiceUnavailable("docker_unavailable", "Docker daemon is unreachable")
	}
	wl, err := s.repo.FindWorkloadByID(ctx, workloadID)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return nil, apperror.Internal("failed to load workload")
	}
	if wl.SpecID == nil || *wl.SpecID != expectedSpecID {
		return nil, apperror.BadRequest("spec_mismatch", "this operation is only available for "+expectedSpecID+" workloads")
	}
	instances, err := s.repo.ListInstances(ctx, workloadID)
	if err != nil || len(instances) == 0 {
		return nil, apperror.Conflict("no_running_instance", "workload container is not running yet")
	}

	envMap := make(map[string]string)
	if recs, err := s.repo.ListEnvVars(ctx, workloadID); err == nil {
		for _, rec := range recs {
			if v, decErr := s.cipher.Decrypt(rec.ValueEncrypted); decErr == nil {
				envMap[rec.Key] = v
			}
		}
	}

	return &ExecTarget{
		WorkloadID:   wl.ID,
		WorkloadSlug: wl.Slug,
		SpecID:       *wl.SpecID,
		ContainerID:  instances[0].ContainerID,
		Env:          envMap,
	}, nil
}

func (s *Service) SetEnvVars(ctx context.Context, actorID, actorRole, workloadID string, vars []EnvVarInput) error {
	if _, err := s.repo.FindWorkloadByID(ctx, workloadID); errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "workload not found")
	} else if err != nil {
		s.logger.Error("load workload failed", "workload_id", workloadID, "error", err)
		return apperror.Internal("failed to load workload")
	}
	if err := s.upsertEnv(ctx, workloadID, vars); err != nil {
		return err
	}
	keys := make([]string, 0, len(vars))
	for _, v := range vars {
		keys = append(keys, strings.TrimSpace(v.Key))
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadEnvUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"keys": keys},
	})
	s.notifyScheduler()
	return nil
}

func (s *Service) DeleteEnvVar(ctx context.Context, actorID, actorRole, workloadID, key string) error {
	if err := s.repo.DeleteEnvVar(ctx, workloadID, key); errors.Is(err, ErrNotFound) {
		return apperror.NotFound("env_var_not_found", "environment variable not found")
	} else if err != nil {
		return apperror.Internal("failed to delete environment variable")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadEnvDeleted,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"key": key},
	})
	s.notifyScheduler()
	return nil
}

// RevealEnvVar decrypts a single env var value and always records an audit event.
func (s *Service) RevealEnvVar(ctx context.Context, actorID, actorRole, workloadID, key string) (*RevealEnvResponse, error) {
	rec, err := s.repo.FindEnvVar(ctx, workloadID, key)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("env_var_not_found", "environment variable not found")
	}
	if err != nil {
		return nil, apperror.Internal("failed to load environment variable")
	}
	plain, err := s.cipher.Decrypt(rec.ValueEncrypted)
	if err != nil {
		s.logger.Error("decrypt env var failed", "workload_id", workloadID, "key", key, "error", err)
		return nil, apperror.Internal("failed to decrypt environment variable")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadEnvRevealed,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"key": key, "is_secret": rec.IsSecret},
	})
	return &RevealEnvResponse{Key: key, Value: plain}, nil
}

// DecryptAllEnv returns KEY=VALUE entries for the scheduler to inject into containers.
func (s *Service) DecryptAllEnv(ctx context.Context, workloadID string) ([]string, error) {
	recs, err := s.repo.ListEnvVars(ctx, workloadID)
	if err != nil {
		return nil, err
	}
	env := make([]string, 0, len(recs))
	for _, rec := range recs {
		val, err := s.cipher.Decrypt(rec.ValueEncrypted)
		if err != nil {
			return nil, err
		}
		env = append(env, rec.Key+"="+val)
	}
	return env, nil
}

func (s *Service) SetDependencies(ctx context.Context, actorID, actorRole, workloadID string, dependsOn []string) error {
	if _, err := s.repo.FindWorkloadByID(ctx, workloadID); errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "workload not found")
	} else if err != nil {
		s.logger.Error("load workload failed", "workload_id", workloadID, "error", err)
		return apperror.Internal("failed to load workload")
	}
	if err := s.setDependencies(ctx, workloadID, dependsOn); err != nil {
		return err
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadDepsUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"depends_on": dependsOn},
	})
	s.notifyScheduler()
	return nil
}

func (s *Service) GetDependencyGraph(ctx context.Context, workloadID string) (*DependencyGraphResponse, error) {
	if _, err := s.repo.FindWorkloadByID(ctx, workloadID); errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("workload_not_found", "workload not found")
	} else if err != nil {
		s.logger.Error("load workload failed", "workload_id", workloadID, "error", err)
		return nil, apperror.Internal("failed to load workload")
	}
	deps, err := s.repo.ListDependencyWorkloads(ctx, workloadID)
	if err != nil {
		return nil, apperror.Internal("failed to load dependencies")
	}
	dependents, err := s.repo.ListDependentWorkloads(ctx, workloadID)
	if err != nil {
		return nil, apperror.Internal("failed to load dependents")
	}
	return &DependencyGraphResponse{
		WorkloadID: workloadID,
		DependsOn:  deps,
		Dependents: dependents,
	}, nil
}

func (s *Service) ListInstances(ctx context.Context, workloadID string) ([]Instance, error) {
	if _, err := s.repo.FindWorkloadByID(ctx, workloadID); errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("workload_not_found", "workload not found")
	} else if err != nil {
		s.logger.Error("load workload failed", "workload_id", workloadID, "error", err)
		return nil, apperror.Internal("failed to load workload")
	}
	out, err := s.repo.ListInstances(ctx, workloadID)
	if err != nil {
		s.logger.Error("list instances failed", "workload_id", workloadID, "error", err)
		return nil, apperror.Internal("failed to load workload instances")
	}
	return out, nil
}

// GetLogs fetches recent Docker container stdout/stderr for a workload replica.
func (s *Service) GetLogs(ctx context.Context, workloadID string, replicaIndex, tail int) (*LogsResponse, error) {
	if s.rt == nil || !s.rt.IsHealthy() {
		return nil, apperror.ServiceUnavailable("docker_unavailable", "Docker daemon is unreachable")
	}
	instances, err := s.repo.ListInstances(ctx, workloadID)
	if err != nil {
		return nil, apperror.Internal("failed to load workload instances")
	}
	if len(instances) == 0 {
		return &LogsResponse{WorkloadID: workloadID, ReplicaIndex: replicaIndex, Logs: ""}, nil
	}

	target := instances[0]
	for _, inst := range instances {
		if inst.ReplicaIndex == replicaIndex {
			target = inst
			break
		}
	}

	logs, err := s.rt.GetContainerLogs(ctx, target.ContainerID, tail)
	if err != nil {
		s.logger.Warn("fetch container logs failed", "workload_id", workloadID, "container_id", target.ContainerID, "error", err)
		return nil, apperror.ServiceUnavailable("logs_unavailable", "failed to fetch container logs")
	}
	return &LogsResponse{
		WorkloadID:   workloadID,
		ReplicaIndex: target.ReplicaIndex,
		ContainerID:  target.ContainerID,
		Logs:         logs,
	}, nil
}

// OpenLogStream opens a live follow=true container log stream for SSE.
func (s *Service) OpenLogStream(ctx context.Context, workloadID string, replicaIndex, tail int) (io.ReadCloser, string, error) {
	if s.rt == nil || !s.rt.IsHealthy() {
		return nil, "", apperror.ServiceUnavailable("docker_unavailable", "Docker daemon is unreachable")
	}
	instances, err := s.repo.ListInstances(ctx, workloadID)
	if err != nil {
		return nil, "", apperror.Internal("failed to load workload instances")
	}
	if len(instances) == 0 {
		return nil, "", apperror.NotFound("no_instances", "no running container instances for this workload")
	}

	target := instances[0]
	for _, inst := range instances {
		if inst.ReplicaIndex == replicaIndex {
			target = inst
			break
		}
	}

	stream, err := s.rt.StreamContainerLogs(ctx, target.ContainerID, tail)
	if err != nil {
		s.logger.Warn("open container log stream failed", "workload_id", workloadID, "container_id", target.ContainerID, "error", err)
		return nil, "", apperror.ServiceUnavailable("logs_unavailable", "failed to open container log stream")
	}
	return stream, target.ContainerID, nil
}

func (s *Service) prepareEnvRecords(vars []EnvVarInput) ([]EnvVarRecord, error) {
	records := make([]EnvVarRecord, 0, len(vars))
	for _, v := range vars {
		key := strings.TrimSpace(v.Key)
		if key == "" {
			return nil, apperror.BadRequest("invalid_env_key", "environment variable key must not be empty")
		}
		enc, err := s.cipher.Encrypt(v.Value)
		if err != nil {
			s.logger.Error("encrypt env var failed", "key", key, "error", err)
			return nil, apperror.Internal("failed to encrypt environment variable")
		}
		records = append(records, EnvVarRecord{
			Key:            key,
			ValueEncrypted: enc,
			IsSecret:       v.IsSecret,
		})
	}
	return records, nil
}

func (s *Service) upsertEnv(ctx context.Context, workloadID string, vars []EnvVarInput) error {
	records, err := s.prepareEnvRecords(vars)
	if err != nil {
		return err
	}
	for i := range records {
		records[i].WorkloadID = workloadID
	}
	if err := s.repo.UpsertEnvVars(ctx, workloadID, records); err != nil {
		return apperror.Internal("failed to save environment variables")
	}
	return nil
}

func (s *Service) setDependencies(ctx context.Context, workloadID string, dependsOn []string) error {
	return setDependenciesWithRepo(ctx, s.repo, workloadID, dependsOn)
}

func setDependenciesWithRepo(ctx context.Context, repo Repository, workloadID string, dependsOn []string) error {
	edges, err := repo.ListDependencyEdges(ctx)
	if err != nil {
		return apperror.Internal("failed to inspect dependency graph")
	}
	if WouldCreateCycle(edges, workloadID, dependsOn) {
		return apperror.Conflict("dependency_cycle", "adding these dependencies would create a cycle")
	}
	if err := repo.ReplaceDependencies(ctx, workloadID, dependsOn); errors.Is(err, ErrForeignKey) || errors.Is(err, ErrConflict) {
		return apperror.BadRequest("invalid_dependency", "one or more dependency workload IDs do not exist")
	} else if err != nil {
		return apperror.Internal("failed to update dependencies")
	}
	return nil
}

func normalizePorts(inputs []PortInput) ([]Port, error) {
	ports := make([]Port, 0, len(inputs))
	for _, p := range inputs {
		if p.ContainerPort < 1 || p.ContainerPort > 65535 {
			return nil, apperror.BadRequest("invalid_port", "container_port must be between 1 and 65535")
		}
		if p.HostPort != nil && (*p.HostPort < 1 || *p.HostPort > 65535) {
			return nil, apperror.BadRequest("invalid_port", "host_port must be between 1 and 65535")
		}
		proto := strings.ToLower(strings.TrimSpace(p.Protocol))
		if proto == "" {
			proto = "tcp"
		}
		if proto != "tcp" && proto != "udp" {
			return nil, apperror.BadRequest("invalid_protocol", "protocol must be tcp or udp")
		}
		ports = append(ports, Port{
			ContainerPort: p.ContainerPort,
			HostPort:      p.HostPort,
			Protocol:      proto,
		})
	}
	return ports, nil
}

func normalizeVolumes(inputs []VolumeMount) ([]VolumeMount, error) {
	vols := make([]VolumeMount, 0, len(inputs))
	seen := make(map[string]bool, len(inputs))
	for _, v := range inputs {
		name := Slugify(v.Name)
		path := strings.TrimSpace(v.ContainerPath)
		if name == "" {
			return nil, apperror.BadRequest("invalid_volume_name", "volume name is required")
		}
		if !strings.HasPrefix(path, "/") {
			return nil, apperror.BadRequest("invalid_volume_path", "container_path must be an absolute path starting with /")
		}
		if seen[name] {
			return nil, apperror.BadRequest("duplicate_volume", "volume names must be unique")
		}
		seen[name] = true
		vols = append(vols, VolumeMount{Name: name, ContainerPath: path})
	}
	return vols, nil
}
