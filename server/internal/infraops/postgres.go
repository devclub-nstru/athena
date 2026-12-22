package infraops

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/audit"
)

var pgIdentRegex = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,62}$`)

// CreateDatabaseRequest creates a new database inside a Postgres workload.
type CreateDatabaseRequest struct {
	Name string `json:"name"`
}

// DatabasesResponse lists databases inside a Postgres workload along with
// server-enforced protected database names that cannot be dropped.
type DatabasesResponse struct {
	Databases          []string `json:"databases"`
	ProtectedDatabases []string `json:"protected_databases"`
}

// PostgresRole describes a role/user inside a running Postgres instance.
type PostgresRole struct {
	Name      string `json:"name"`
	Superuser bool   `json:"superuser"`
	CanLogin  bool   `json:"can_login"`
	CreateDB  bool   `json:"create_db"`
}

// PostgresRolesResponse lists roles inside a Postgres workload.
type PostgresRolesResponse struct {
	Roles []PostgresRole `json:"roles"`
}

// CreatePostgresRoleRequest creates a new role/user inside a Postgres workload.
type CreatePostgresRoleRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	CanLogin bool   `json:"can_login"`
	CreateDB bool   `json:"create_db"`
	GrantDB  string `json:"grant_db,omitempty"`
}

// UpdatePostgresRolePasswordRequest changes a Postgres role's password.
type UpdatePostgresRolePasswordRequest struct {
	Password string `json:"password"`
}

// PostgresService performs runtime administration inside running PostgreSQL workloads.
type PostgresService struct {
	targets TargetResolver
	exec    ContainerExecutor
	auditor Auditor
	logger  *slog.Logger
}

// NewPostgresService creates a PostgresService behind narrow target and exec seams.
func NewPostgresService(targets TargetResolver, exec ContainerExecutor, auditor Auditor, logger *slog.Logger) *PostgresService {
	if logger == nil {
		logger = slog.Default()
	}
	return &PostgresService{
		targets: targets,
		exec:    exec,
		auditor: auditor,
		logger:  logger,
	}
}

func (s *PostgresService) resolve(ctx context.Context, workloadID string) (containerID, pgUser, pgDB string, err error) {
	target, err := s.targets.ResolveExecTarget(ctx, workloadID, "postgres")
	if err != nil {
		return "", "", "", err
	}
	pgUser = "postgres"
	if v := strings.TrimSpace(target.Env["POSTGRES_USER"]); v != "" {
		pgUser = v
	}
	pgDB = "postgres"
	if v := strings.TrimSpace(target.Env["POSTGRES_DB"]); v != "" {
		pgDB = v
	}
	return target.ContainerID, pgUser, pgDB, nil
}

func (s *PostgresService) recordAudit(ctx context.Context, ev audit.Event) {
	if s.auditor != nil {
		s.auditor.Record(ctx, ev)
	}
}

// ListDatabases lists non-template databases and returns the protected names.
func (s *PostgresService) ListDatabases(ctx context.Context, workloadID string) (*DatabasesResponse, error) {
	containerID, pgUser, pgDB, err := s.resolve(ctx, workloadID)
	if err != nil {
		return nil, err
	}
	out, err := s.exec.ExecInContainer(ctx, containerID, []string{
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
	protected := []string{"postgres"}
	if pgDB != "postgres" {
		protected = append(protected, pgDB)
	}
	return &DatabasesResponse{
		Databases:          dbs,
		ProtectedDatabases: protected,
	}, nil
}

// CreateDatabase creates a new database inside a running Postgres workload.
func (s *PostgresService) CreateDatabase(ctx context.Context, actorID, actorRole, workloadID, dbName string) error {
	dbName = strings.TrimSpace(dbName)
	if !pgIdentRegex.MatchString(dbName) {
		return apperror.BadRequest("invalid_database_name", "database name must match ^[a-zA-Z_][a-zA-Z0-9_]{0,62}$")
	}
	containerID, pgUser, pgDB, err := s.resolve(ctx, workloadID)
	if err != nil {
		return err
	}
	_, err = s.exec.ExecInContainer(ctx, containerID, []string{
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

// DropDatabase terminates active connections and drops a non-protected database.
func (s *PostgresService) DropDatabase(ctx context.Context, actorID, actorRole, workloadID, dbName string) error {
	dbName = strings.TrimSpace(dbName)
	if !pgIdentRegex.MatchString(dbName) {
		return apperror.BadRequest("invalid_database_name", "invalid database name")
	}
	containerID, pgUser, pgDB, err := s.resolve(ctx, workloadID)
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
	if _, err := s.exec.ExecInContainer(ctx, containerID, []string{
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

// ListRoles lists non-internal roles inside a running Postgres workload.
func (s *PostgresService) ListRoles(ctx context.Context, workloadID string) ([]PostgresRole, error) {
	containerID, pgUser, pgDB, err := s.resolve(ctx, workloadID)
	if err != nil {
		return nil, err
	}
	out, err := s.exec.ExecInContainer(ctx, containerID, []string{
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

// CreateRole creates a new role/user inside a running Postgres workload.
func (s *PostgresService) CreateRole(ctx context.Context, actorID, actorRole, workloadID string, req CreatePostgresRoleRequest) error {
	name := strings.TrimSpace(req.Name)
	if !pgIdentRegex.MatchString(name) {
		return apperror.BadRequest("invalid_role_name", "role name must match ^[a-zA-Z_][a-zA-Z0-9_]{0,62}$")
	}
	if req.CanLogin && req.Password == "" {
		return apperror.BadRequest("password_required", "password is required for login roles")
	}
	containerID, pgUser, pgDB, err := s.resolve(ctx, workloadID)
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

	if _, err := s.exec.ExecInContainer(ctx, containerID, []string{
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

// UpdateRolePassword updates a role's live password via ALTER ROLE.
func (s *PostgresService) UpdateRolePassword(ctx context.Context, actorID, actorRole, workloadID, roleName, newPassword string) error {
	roleName = strings.TrimSpace(roleName)
	if !pgIdentRegex.MatchString(roleName) {
		return apperror.BadRequest("invalid_role_name", "invalid role name")
	}
	if newPassword == "" {
		return apperror.BadRequest("password_required", "password is required")
	}
	containerID, pgUser, pgDB, err := s.resolve(ctx, workloadID)
	if err != nil {
		return err
	}
	sql := fmt.Sprintf(`ALTER ROLE "%s" WITH PASSWORD '%s';`, roleName, escapePGLiteral(newPassword))
	if _, err := s.exec.ExecInContainer(ctx, containerID, []string{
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

// DropRole removes a non-primary role from a running Postgres workload.
func (s *PostgresService) DropRole(ctx context.Context, actorID, actorRole, workloadID, roleName string) error {
	roleName = strings.TrimSpace(roleName)
	if !pgIdentRegex.MatchString(roleName) {
		return apperror.BadRequest("invalid_role_name", "invalid role name")
	}
	containerID, pgUser, pgDB, err := s.resolve(ctx, workloadID)
	if err != nil {
		return err
	}
	if roleName == pgUser {
		return apperror.Conflict("protected_role", "cannot drop the primary PostgreSQL superuser role")
	}
	sql := fmt.Sprintf(`DROP ROLE "%s";`, roleName)
	if _, err := s.exec.ExecInContainer(ctx, containerID, []string{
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
