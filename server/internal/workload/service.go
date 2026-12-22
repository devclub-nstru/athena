package workload

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/crypto"
)

// TriggerFunc notifies the scheduler controller to reconcile immediately.
type TriggerFunc func()

// Service manages projects, services, shared infra, encrypted env vars, and
// dependency graphs.
type Service struct {
	repo    Repository
	cipher  *crypto.Cipher
	audit   *audit.Service
	logger  *slog.Logger
	trigger TriggerFunc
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

// SetTrigger registers the scheduler nudge callback invoked after mutations.
func (s *Service) SetTrigger(fn TriggerFunc) {
	s.trigger = fn
}

func (s *Service) notifyScheduler() {
	if s.trigger != nil {
		s.trigger()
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
	return &ProjectDetailResponse{Project: *p, Workloads: workloads, SharedInfra: shared}, nil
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
		return s.repo.DetachSharedInfra(ctx, projectID, req.WorkloadID)
	}
	return s.repo.AttachSharedInfra(ctx, projectID, req.WorkloadID)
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

	w, err := s.repo.CreateWorkload(ctx, &Workload{
		ProjectID:       req.ProjectID,
		Kind:            req.Kind,
		Name:            name,
		Slug:            slug,
		Image:           image,
		DesiredReplicas: req.DesiredReplicas,
		Status:          StatusPending,
		CreatedBy:       createdBy,
	})
	if errors.Is(err, ErrConflict) {
		return nil, apperror.Conflict("workload_conflict", "a workload with this slug already exists or project_id is invalid")
	}
	if err != nil {
		s.logger.Error("create workload failed", "error", err)
		return nil, apperror.Internal("failed to create workload")
	}

	if len(ports) > 0 {
		if err := s.repo.ReplacePorts(ctx, w.ID, ports); err != nil {
			return nil, apperror.Internal("failed to save workload ports")
		}
	}
	if len(req.Env) > 0 {
		if err := s.upsertEnv(ctx, w.ID, req.Env); err != nil {
			return nil, err
		}
	}
	if len(req.DependsOn) > 0 {
		if err := s.setDependencies(ctx, w.ID, req.DependsOn); err != nil {
			return nil, err
		}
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
	return s.repo.ListWorkloads(ctx, projectID, kind)
}

func (s *Service) GetWorkloadDetail(ctx context.Context, id string) (*WorkloadDetailResponse, error) {
	w, err := s.repo.FindWorkloadByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return nil, apperror.Internal("failed to load workload")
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
	if _, err := s.repo.UpdateWorkload(ctx, id, req.Name, req.Image, req.DesiredReplicas); errors.Is(err, ErrNotFound) {
		return nil, apperror.NotFound("workload_not_found", "workload not found")
	} else if err != nil {
		return nil, apperror.Internal("failed to update workload")
	}
	if req.Ports != nil {
		ports, err := normalizePorts(req.Ports)
		if err != nil {
			return nil, err
		}
		if err := s.repo.ReplacePorts(ctx, id, ports); err != nil {
			return nil, apperror.Internal("failed to update ports")
		}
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

func (s *Service) DeleteWorkload(ctx context.Context, actorID, actorRole, id string) error {
	if err := s.repo.DeleteWorkload(ctx, id); errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "workload not found")
	} else if err != nil {
		return apperror.Internal("failed to delete workload")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadDeleted,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   id,
	})
	s.notifyScheduler()
	return nil
}

func (s *Service) SetEnvVars(ctx context.Context, actorID, actorRole, workloadID string, vars []EnvVarInput) error {
	if _, err := s.repo.FindWorkloadByID(ctx, workloadID); errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "workload not found")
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
	}
	return s.repo.ListInstances(ctx, workloadID)
}

func (s *Service) upsertEnv(ctx context.Context, workloadID string, vars []EnvVarInput) error {
	records := make([]EnvVarRecord, 0, len(vars))
	for _, v := range vars {
		key := strings.TrimSpace(v.Key)
		if key == "" {
			return apperror.BadRequest("invalid_env_key", "environment variable key must not be empty")
		}
		enc, err := s.cipher.Encrypt(v.Value)
		if err != nil {
			s.logger.Error("encrypt env var failed", "key", key, "error", err)
			return apperror.Internal("failed to encrypt environment variable")
		}
		records = append(records, EnvVarRecord{
			WorkloadID:     workloadID,
			Key:            key,
			ValueEncrypted: enc,
			IsSecret:       v.IsSecret,
		})
	}
	if err := s.repo.UpsertEnvVars(ctx, workloadID, records); err != nil {
		return apperror.Internal("failed to save environment variables")
	}
	return nil
}

func (s *Service) setDependencies(ctx context.Context, workloadID string, dependsOn []string) error {
	edges, err := s.repo.ListDependencyEdges(ctx)
	if err != nil {
		return apperror.Internal("failed to inspect dependency graph")
	}
	if WouldCreateCycle(edges, workloadID, dependsOn) {
		return apperror.Conflict("dependency_cycle", "adding these dependencies would create a cycle")
	}
	if err := s.repo.ReplaceDependencies(ctx, workloadID, dependsOn); errors.Is(err, ErrConflict) {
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
