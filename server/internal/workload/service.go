package workload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strconv"
	"strings"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/crypto"
	"github.com/devclub-nstru/athena/internal/infraspec"
	"github.com/devclub-nstru/athena/internal/runtime"
)

// TriggerFunc notifies the scheduler controller to reconcile immediately.
type TriggerFunc func()

// Service manages projects, services, shared infra, encrypted env vars, and
// dependency graphs.
type Service struct {
	repo    Repository
	cipher  *crypto.Cipher
	audit   *audit.Service
	rt      runtime.Runtime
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

// SetRuntime attaches the container runtime for live log streaming.
func (s *Service) SetRuntime(rt runtime.Runtime) {
	s.rt = rt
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

	volumes := req.Volumes
	// If created from a backend infra spec, enforce image, replica rules, and volumes server-side.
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
		includeVolumes := true
		if spec.ID == "redis" {
			for _, ev := range req.Env {
				if ev.Key == "REDIS_AOF_ENABLED" {
					v := strings.ToLower(strings.TrimSpace(ev.Value))
					if v == "no" || v == "false" || v == "0" {
						includeVolumes = false
					}
					break
				}
			}
		}
		volumes = make([]VolumeMount, 0, len(spec.Volumes))
		if includeVolumes {
			for _, v := range spec.Volumes {
				volumes = append(volumes, VolumeMount{Name: v.Name, ContainerPath: v.ContainerPath})
			}
		}
	}

	w, err := s.repo.CreateWorkload(ctx, &Workload{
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
		// Port changes require container recreation to take effect.
		s.stopAndRemoveWorkloadContainers(ctx, id)
		_ = s.repo.ReplaceInstances(ctx, id, nil)
	}
	if req.Volumes != nil {
		vols, err := normalizeVolumes(req.Volumes)
		if err != nil {
			return nil, err
		}
		if err := s.repo.UpdateWorkloadVolumes(ctx, id, vols); err != nil {
			return nil, apperror.Internal("failed to update volumes")
		}
		// Volume mount changes require container recreation to take effect.
		s.stopAndRemoveWorkloadContainers(ctx, id)
		_ = s.repo.ReplaceInstances(ctx, id, nil)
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
// and any named persistent volumes.
func (s *Service) DeleteWorkload(ctx context.Context, actorID, actorRole, id string) error {
	wl, err := s.repo.FindWorkloadByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return apperror.Internal("failed to load workload")
	}

	s.stopAndRemoveWorkloadContainers(ctx, id)
	s.removeWorkloadVolumes(ctx, wl)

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
		Metadata:   map[string]any{"slug": wl.Slug, "volumes_removed": len(wl.Volumes)},
	})
	s.notifyScheduler()
	return nil
}

// RecreateWorkload stops and removes a workload's containers (and optionally
// deletes its persistent volumes so init scripts like Postgres re-run).
func (s *Service) RecreateWorkload(ctx context.Context, actorID, actorRole, id string, resetVolumes bool) error {
	wl, err := s.repo.FindWorkloadByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return apperror.Internal("failed to load workload")
	}

	s.stopAndRemoveWorkloadContainers(ctx, id)
	if resetVolumes {
		s.removeWorkloadVolumes(ctx, wl)
	}
	_ = s.repo.ReplaceInstances(ctx, id, nil)
	_ = s.repo.UpdateWorkloadStatus(ctx, id, StatusPending, "")

	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   id,
		Metadata:   map[string]any{"recreated": true, "reset_volumes": resetVolumes},
	})
	s.notifyScheduler()
	return nil
}

func (s *Service) stopAndRemoveWorkloadContainers(ctx context.Context, workloadID string) {
	if s.rt == nil || !s.rt.IsHealthy() {
		return
	}
	instances, err := s.repo.ListInstances(ctx, workloadID)
	if err != nil {
		return
	}
	for _, inst := range instances {
		_ = s.rt.StopContainer(ctx, inst.ContainerID, 10)
		_ = s.rt.RemoveContainer(ctx, inst.ContainerID, true)
	}
}

func (s *Service) removeWorkloadVolumes(ctx context.Context, wl *Workload) {
	if s.rt == nil || !s.rt.IsHealthy() || wl == nil {
		return
	}
	for _, v := range wl.Volumes {
		if v.Name == "" {
			continue
		}
		volName := fmt.Sprintf("athena-%s-%s", wl.Slug, v.Name)
		if err := s.rt.RemoveVolume(ctx, volName, true); err != nil {
			s.logger.Warn("remove volume failed", "volume", volName, "error", err)
		}
	}
}

var pgIdentRegex = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)

// ListPostgresDatabases lists non-template databases inside a running Postgres workload.
func (s *Service) ListPostgresDatabases(ctx context.Context, workloadID string) ([]string, error) {
	containerID, pgUser, pgDB, err := s.resolvePostgresExecTarget(ctx, workloadID)
	if err != nil {
		return nil, err
	}
	out, err := s.rt.ExecInContainer(ctx, containerID, []string{
		"psql", "-U", pgUser, "-d", pgDB, "-t", "-A",
		"-c", "SELECT datname FROM pg_database WHERE datistemplate = false ORDER BY datname;",
	})
	if err != nil {
		s.logger.Warn("list postgres databases failed", "workload_id", workloadID, "error", err)
		return nil, apperror.ServiceUnavailable("postgres_exec_failed", "failed to query databases from PostgreSQL container")
	}
	dbs := make([]string, 0)
	for _, line := range strings.Split(out, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			dbs = append(dbs, name)
		}
	}
	return dbs, nil
}

// CreatePostgresDatabase creates a new database inside a running Postgres workload.
func (s *Service) CreatePostgresDatabase(ctx context.Context, actorID, actorRole, workloadID, dbName string) error {
	dbName = strings.TrimSpace(dbName)
	if !pgIdentRegex.MatchString(dbName) {
		return apperror.BadRequest("invalid_database_name", "database name must match ^[a-zA-Z_][a-zA-Z0-9_]{0,62}$")
	}
	containerID, pgUser, pgDB, err := s.resolvePostgresExecTarget(ctx, workloadID)
	if err != nil {
		return err
	}
	_, err = s.rt.ExecInContainer(ctx, containerID, []string{
		"psql", "-U", pgUser, "-d", pgDB,
		"-c", fmt.Sprintf(`CREATE DATABASE "%s";`, dbName),
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "already exists") {
			return apperror.Conflict("database_exists", "a database with this name already exists")
		}
		s.logger.Warn("create postgres database failed", "workload_id", workloadID, "db", dbName, "error", err)
		return apperror.ServiceUnavailable("postgres_exec_failed", "failed to create database inside PostgreSQL container")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"created_database": dbName},
	})
	return nil
}

// DropPostgresDatabase terminates active connections and drops a database
// inside a running Postgres workload. Protects system and primary databases.
func (s *Service) DropPostgresDatabase(ctx context.Context, actorID, actorRole, workloadID, dbName string) error {
	dbName = strings.TrimSpace(dbName)
	if !pgIdentRegex.MatchString(dbName) {
		return apperror.BadRequest("invalid_database_name", "invalid database name")
	}
	containerID, pgUser, pgDB, err := s.resolvePostgresExecTarget(ctx, workloadID)
	if err != nil {
		return err
	}
	if dbName == "postgres" || dbName == pgDB {
		return apperror.Conflict("protected_database", "cannot drop the primary or system postgres database")
	}
	sql := fmt.Sprintf(
		`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '%s' AND pid <> pg_backend_pid(); DROP DATABASE "%s";`,
		dbName, dbName,
	)
	if _, err := s.rt.ExecInContainer(ctx, containerID, []string{
		"psql", "-v", "ON_ERROR_STOP=1", "-U", pgUser, "-d", pgDB, "-c", sql,
	}); err != nil {
		s.logger.Warn("drop postgres database failed", "workload_id", workloadID, "db", dbName, "error", err)
		return apperror.ServiceUnavailable("postgres_exec_failed", "failed to drop database")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"dropped_database": dbName},
	})
	return nil
}

// ListPostgresRoles lists non-internal roles inside a running Postgres workload.
func (s *Service) ListPostgresRoles(ctx context.Context, workloadID string) ([]PostgresRole, error) {
	containerID, pgUser, pgDB, err := s.resolvePostgresExecTarget(ctx, workloadID)
	if err != nil {
		return nil, err
	}
	out, err := s.rt.ExecInContainer(ctx, containerID, []string{
		"psql", "-U", pgUser, "-d", pgDB, "-t", "-A", "-F", "|",
		"-c", "SELECT rolname, rolsuper, rolcanlogin, rolcreatedb FROM pg_roles WHERE rolname NOT LIKE 'pg_%' ORDER BY rolname;",
	})
	if err != nil {
		s.logger.Warn("list postgres roles failed", "workload_id", workloadID, "error", err)
		return nil, apperror.ServiceUnavailable("postgres_exec_failed", "failed to list PostgreSQL roles")
	}
	roles := make([]PostgresRole, 0)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) != 4 {
			continue
		}
		roles = append(roles, PostgresRole{
			Name:      parts[0],
			Superuser: parts[1] == "t",
			CanLogin:  parts[2] == "t",
			CreateDB:  parts[3] == "t",
		})
	}
	return roles, nil
}

// CreatePostgresRole creates a new role/user inside a running Postgres workload.
func (s *Service) CreatePostgresRole(ctx context.Context, actorID, actorRole, workloadID string, req CreatePostgresRoleRequest) error {
	name := strings.TrimSpace(req.Name)
	if !pgIdentRegex.MatchString(name) {
		return apperror.BadRequest("invalid_role_name", "role name must match ^[a-zA-Z_][a-zA-Z0-9_]{0,62}$")
	}
	if req.CanLogin && req.Password == "" {
		return apperror.BadRequest("password_required", "password is required for login roles")
	}
	containerID, pgUser, pgDB, err := s.resolvePostgresExecTarget(ctx, workloadID)
	if err != nil {
		return err
	}

	opts := make([]string, 0, 3)
	if req.CanLogin {
		opts = append(opts, "LOGIN")
	} else {
		opts = append(opts, "NOLOGIN")
	}
	if req.CreateDB {
		opts = append(opts, "CREATEDB")
	}
	if req.Password != "" {
		opts = append(opts, fmt.Sprintf("PASSWORD '%s'", escapePGLiteral(req.Password)))
	}

	sql := fmt.Sprintf(`CREATE ROLE "%s" WITH %s;`, name, strings.Join(opts, " "))
	if grantDB := strings.TrimSpace(req.GrantDB); grantDB != "" {
		if !pgIdentRegex.MatchString(grantDB) {
			return apperror.BadRequest("invalid_database_name", "invalid grant_db name")
		}
		sql += fmt.Sprintf(` GRANT ALL PRIVILEGES ON DATABASE "%s" TO "%s";`, grantDB, name)
	}

	if _, err := s.rt.ExecInContainer(ctx, containerID, []string{
		"psql", "-v", "ON_ERROR_STOP=1", "-U", pgUser, "-d", pgDB, "-c", sql,
	}); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "already exists") {
			return apperror.Conflict("role_exists", "a role with this name already exists")
		}
		s.logger.Warn("create postgres role failed", "workload_id", workloadID, "role", name, "error", err)
		return apperror.ServiceUnavailable("postgres_exec_failed", "failed to create PostgreSQL role")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"created_pg_role": name, "grant_db": req.GrantDB},
	})
	return nil
}

// UpdatePostgresRolePassword updates a role's live password via ALTER ROLE.
func (s *Service) UpdatePostgresRolePassword(ctx context.Context, actorID, actorRole, workloadID, roleName, newPassword string) error {
	roleName = strings.TrimSpace(roleName)
	if !pgIdentRegex.MatchString(roleName) {
		return apperror.BadRequest("invalid_role_name", "invalid role name")
	}
	if newPassword == "" {
		return apperror.BadRequest("password_required", "password is required")
	}
	containerID, pgUser, pgDB, err := s.resolvePostgresExecTarget(ctx, workloadID)
	if err != nil {
		return err
	}
	sql := fmt.Sprintf(`ALTER ROLE "%s" WITH PASSWORD '%s';`, roleName, escapePGLiteral(newPassword))
	if _, err := s.rt.ExecInContainer(ctx, containerID, []string{
		"psql", "-v", "ON_ERROR_STOP=1", "-U", pgUser, "-d", pgDB, "-c", sql,
	}); err != nil {
		s.logger.Warn("alter postgres role password failed", "workload_id", workloadID, "role", roleName, "error", err)
		return apperror.ServiceUnavailable("postgres_exec_failed", "failed to update role password")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"rotated_pg_role_password": roleName},
	})
	return nil
}

// DropPostgresRole removes a non-primary role from a running Postgres workload.
func (s *Service) DropPostgresRole(ctx context.Context, actorID, actorRole, workloadID, roleName string) error {
	roleName = strings.TrimSpace(roleName)
	if !pgIdentRegex.MatchString(roleName) {
		return apperror.BadRequest("invalid_role_name", "invalid role name")
	}
	containerID, pgUser, pgDB, err := s.resolvePostgresExecTarget(ctx, workloadID)
	if err != nil {
		return err
	}
	if roleName == pgUser {
		return apperror.Conflict("protected_role", "cannot drop the primary PostgreSQL superuser role")
	}
	sql := fmt.Sprintf(`DROP ROLE "%s";`, roleName)
	if _, err := s.rt.ExecInContainer(ctx, containerID, []string{
		"psql", "-v", "ON_ERROR_STOP=1", "-U", pgUser, "-d", pgDB, "-c", sql,
	}); err != nil {
		s.logger.Warn("drop postgres role failed", "workload_id", workloadID, "role", roleName, "error", err)
		return apperror.ServiceUnavailable("postgres_exec_failed", "failed to drop role (it may still own objects or databases)")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"dropped_pg_role": roleName},
	})
	return nil
}

func escapePGLiteral(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// GetRedisInfo queries live metrics from a running Redis workload via redis-cli INFO + DBSIZE.
func (s *Service) GetRedisInfo(ctx context.Context, workloadID string) (*RedisInfoResponse, error) {
	containerID, password, err := s.resolveRedisExecTarget(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	args := []string{"redis-cli", "--no-auth-warning"}
	if password != "" {
		args = append(args, "-a", password)
	}
	infoOut, err := s.rt.ExecInContainer(ctx, containerID, append(append([]string{}, args...), "INFO"))
	if err != nil {
		s.logger.Warn("redis INFO failed", "workload_id", workloadID, "error", err)
		return nil, apperror.ServiceUnavailable("redis_exec_failed", "failed to fetch Redis INFO")
	}

	kv := make(map[string]string)
	for _, line := range strings.Split(infoOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			kv[k] = v
		}
	}

	var totalKeys int64
	if dbsizeOut, err := s.rt.ExecInContainer(ctx, containerID, append(append([]string{}, args...), "DBSIZE")); err == nil {
		totalKeys, _ = strconv.ParseInt(strings.TrimSpace(dbsizeOut), 10, 64)
	}

	uptime, _ := strconv.ParseInt(kv["uptime_in_seconds"], 10, 64)
	clients, _ := strconv.ParseInt(kv["connected_clients"], 10, 64)
	memBytes, _ := strconv.ParseInt(kv["used_memory"], 10, 64)
	hits, _ := strconv.ParseInt(kv["keyspace_hits"], 10, 64)
	misses, _ := strconv.ParseInt(kv["keyspace_misses"], 10, 64)

	hitRate := 0.0
	if hits+misses > 0 {
		hitRate = float64(hits) / float64(hits+misses) * 100.0
	}

	return &RedisInfoResponse{
		Version:          kv["redis_version"],
		Role:             kv["role"],
		UptimeSeconds:    uptime,
		ConnectedClients: clients,
		UsedMemoryBytes:  memBytes,
		UsedMemoryHuman:  kv["used_memory_human"],
		TotalKeys:        totalKeys,
		KeyspaceHits:     hits,
		KeyspaceMisses:   misses,
		HitRatePercent:   hitRate,
		AOFEnabled:       kv["aof_enabled"] == "1",
	}, nil
}

// FlushRedis executes FLUSHALL on a running Redis workload and records an audit event.
func (s *Service) FlushRedis(ctx context.Context, actorID, actorRole, workloadID string) error {
	containerID, password, err := s.resolveRedisExecTarget(ctx, workloadID)
	if err != nil {
		return err
	}
	args := []string{"redis-cli", "--no-auth-warning"}
	if password != "" {
		args = append(args, "-a", password)
	}
	args = append(args, "FLUSHALL")

	if _, err := s.rt.ExecInContainer(ctx, containerID, args); err != nil {
		s.logger.Warn("redis FLUSHALL failed", "workload_id", workloadID, "error", err)
		return apperror.ServiceUnavailable("redis_exec_failed", "failed to flush Redis")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionWorkloadUpdated,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    actorID,
		ActorRole:  actorRole,
		TargetType: audit.TargetWorkload,
		TargetID:   workloadID,
		Metadata:   map[string]any{"redis_action": "flushall"},
	})
	return nil
}

func (s *Service) resolveRedisExecTarget(ctx context.Context, workloadID string) (containerID, password string, err error) {
	if s.rt == nil || !s.rt.IsHealthy() {
		return "", "", apperror.ServiceUnavailable("docker_unavailable", "Docker daemon is unreachable")
	}
	wl, err := s.repo.FindWorkloadByID(ctx, workloadID)
	if errors.Is(err, ErrNotFound) {
		return "", "", apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return "", "", apperror.Internal("failed to load workload")
	}
	if wl.SpecID == nil || *wl.SpecID != "redis" {
		return "", "", apperror.BadRequest("not_redis", "Redis controls are only available for Redis workloads")
	}
	instances, err := s.repo.ListInstances(ctx, workloadID)
	if err != nil || len(instances) == 0 {
		return "", "", apperror.Conflict("no_running_instance", "Redis container is not running yet")
	}
	containerID = instances[0].ContainerID

	if recs, err := s.repo.ListEnvVars(ctx, workloadID); err == nil {
		for _, rec := range recs {
			if rec.Key == "REDIS_PASSWORD" {
				if v, decErr := s.cipher.Decrypt(rec.ValueEncrypted); decErr == nil {
					password = v
				}
				break
			}
		}
	}
	return containerID, password, nil
}

func (s *Service) resolvePostgresExecTarget(ctx context.Context, workloadID string) (containerID, pgUser, pgDB string, err error) {
	if s.rt == nil || !s.rt.IsHealthy() {
		return "", "", "", apperror.ServiceUnavailable("docker_unavailable", "Docker daemon is unreachable")
	}
	wl, err := s.repo.FindWorkloadByID(ctx, workloadID)
	if errors.Is(err, ErrNotFound) {
		return "", "", "", apperror.NotFound("workload_not_found", "workload not found")
	}
	if err != nil {
		return "", "", "", apperror.Internal("failed to load workload")
	}
	if wl.SpecID == nil || *wl.SpecID != "postgres" {
		return "", "", "", apperror.BadRequest("not_postgres", "database management is only available for PostgreSQL workloads")
	}

	instances, err := s.repo.ListInstances(ctx, workloadID)
	if err != nil || len(instances) == 0 {
		return "", "", "", apperror.Conflict("no_running_instance", "PostgreSQL container is not running yet")
	}
	containerID = instances[0].ContainerID

	pgUser = "postgres"
	pgDB = "postgres"
	if recs, err := s.repo.ListEnvVars(ctx, workloadID); err == nil {
		for _, rec := range recs {
			if rec.Key == "POSTGRES_USER" {
				if v, decErr := s.cipher.Decrypt(rec.ValueEncrypted); decErr == nil && v != "" {
					pgUser = v
				}
			}
			if rec.Key == "POSTGRES_DB" {
				if v, decErr := s.cipher.Decrypt(rec.ValueEncrypted); decErr == nil && v != "" {
					pgDB = v
				}
			}
		}
	}
	return containerID, pgUser, pgDB, nil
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
