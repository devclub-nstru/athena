package workload

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("record not found")
	ErrConflict   = errors.New("record conflict")
	ErrForeignKey = errors.New("foreign key violation")
)

type dbtx interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository defines persistence operations for projects, workloads, ports,
// encrypted env vars, dependencies, and observed container instances.
type Repository interface {
	// Transactions
	WithTx(ctx context.Context, fn func(tx Repository) error) error

	// Projects
	CreateProject(ctx context.Context, p *Project) (*Project, error)
	FindProjectByID(ctx context.Context, id string) (*Project, error)
	ListProjects(ctx context.Context) ([]Project, error)
	UpdateProject(ctx context.Context, id string, name, desc *string) (*Project, error)
	DeleteProject(ctx context.Context, id string) error
	AttachSharedInfra(ctx context.Context, projectID, workloadID string) error
	DetachSharedInfra(ctx context.Context, projectID, workloadID string) error
	ListProjectSharedInfra(ctx context.Context, projectID string) ([]Workload, error)

	// Workloads
	CreateWorkload(ctx context.Context, w *Workload) (*Workload, error)
	FindWorkloadByID(ctx context.Context, id string) (*Workload, error)
	ListWorkloads(ctx context.Context, projectID string, kind Kind) ([]Workload, error)
	UpdateWorkload(ctx context.Context, id string, name, image *string, desiredReplicas *int) (*Workload, error)
	UpdateWorkloadVolumes(ctx context.Context, id string, volumes []VolumeMount) error
	UpdateWorkloadStatus(ctx context.Context, id string, status Status, lastError string) error
	DeleteWorkload(ctx context.Context, id string) error

	// Ports
	ReplacePorts(ctx context.Context, workloadID string, ports []Port) error
	ListPorts(ctx context.Context, workloadID string) ([]Port, error)

	// Env Vars
	UpsertEnvVars(ctx context.Context, workloadID string, vars []EnvVarRecord) error
	ListEnvVars(ctx context.Context, workloadID string) ([]EnvVarRecord, error)
	FindEnvVar(ctx context.Context, workloadID, key string) (*EnvVarRecord, error)
	DeleteEnvVar(ctx context.Context, workloadID, key string) error

	// Dependencies
	ReplaceDependencies(ctx context.Context, workloadID string, dependsOnIDs []string) error
	ListDependencyEdges(ctx context.Context) (map[string][]string, error)
	ListDependencies(ctx context.Context, workloadID string) ([]string, error)
	ListDependents(ctx context.Context, workloadID string) ([]string, error)
	ListDependencyWorkloads(ctx context.Context, workloadID string) ([]Workload, error)
	ListDependentWorkloads(ctx context.Context, workloadID string) ([]Workload, error)

	// Instances
	ReplaceInstances(ctx context.Context, workloadID string, instances []Instance) error
	ListInstances(ctx context.Context, workloadID string) ([]Instance, error)
}

// PostgresRepository implements Repository using pgxpool.Pool (or an active pgx.Tx).
type PostgresRepository struct {
	pool *pgxpool.Pool
	q    dbtx
	inTx bool
}

// NewPostgresRepository constructs a PostgreSQL-backed workload repository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool, q: pool}
}

// WithTx executes fn inside a single PostgreSQL transaction. If already inside
// a transaction, fn runs directly on the existing transaction.
func (r *PostgresRepository) WithTx(ctx context.Context, fn func(tx Repository) error) error {
	if r.inTx {
		return fn(r)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	txRepo := &PostgresRepository{pool: r.pool, q: tx, inTx: true}
	if err := fn(txRepo); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) execInTx(ctx context.Context, fn func(q dbtx) error) error {
	if r.inTx {
		return fn(r.q)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) CreateProject(ctx context.Context, p *Project) (*Project, error) {
	const q = `
		INSERT INTO projects (name, slug, description, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, slug, description, created_by, created_at, updated_at
	`
	return scanProject(r.q.QueryRow(ctx, q, p.Name, p.Slug, p.Description, p.CreatedBy))
}

func (r *PostgresRepository) FindProjectByID(ctx context.Context, id string) (*Project, error) {
	const q = `
		SELECT id, name, slug, description, created_by, created_at, updated_at
		FROM projects WHERE id = $1
	`
	return scanProject(r.q.QueryRow(ctx, q, id))
}

func (r *PostgresRepository) ListProjects(ctx context.Context) ([]Project, error) {
	const q = `
		SELECT id, name, slug, description, created_by, created_at, updated_at
		FROM projects ORDER BY created_at DESC
	`
	rows, err := r.q.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Project, 0)
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) UpdateProject(ctx context.Context, id string, name, desc *string) (*Project, error) {
	const q = `
		UPDATE projects
		SET name = COALESCE($2, name),
		    description = COALESCE($3, description)
		WHERE id = $1
		RETURNING id, name, slug, description, created_by, created_at, updated_at
	`
	return scanProject(r.q.QueryRow(ctx, q, id, name, desc))
}

func (r *PostgresRepository) DeleteProject(ctx context.Context, id string) error {
	tag, err := r.q.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) AttachSharedInfra(ctx context.Context, projectID, workloadID string) error {
	const q = `
		INSERT INTO project_infra (project_id, workload_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`
	_, err := r.q.Exec(ctx, q, projectID, workloadID)
	return mapPgErr(err)
}

func (r *PostgresRepository) DetachSharedInfra(ctx context.Context, projectID, workloadID string) error {
	_, err := r.q.Exec(ctx, `DELETE FROM project_infra WHERE project_id = $1 AND workload_id = $2`, projectID, workloadID)
	return err
}

func (r *PostgresRepository) ListProjectSharedInfra(ctx context.Context, projectID string) ([]Workload, error) {
	const q = `
		SELECT w.id, w.project_id, w.spec_id, w.kind, w.name, w.slug, w.image, w.desired_replicas, w.status, w.last_error, w.volumes, w.created_by, w.created_at, w.updated_at
		FROM workloads w
		INNER JOIN project_infra pi ON pi.workload_id = w.id
		WHERE pi.project_id = $1
		ORDER BY w.name ASC
	`
	return r.queryWorkloads(ctx, q, projectID)
}

func (r *PostgresRepository) CreateWorkload(ctx context.Context, w *Workload) (*Workload, error) {
	volsJSON, _ := json.Marshal(w.Volumes)
	if w.Volumes == nil {
		volsJSON = []byte("[]")
	}
	const q = `
		INSERT INTO workloads (project_id, spec_id, kind, name, slug, image, desired_replicas, status, volumes, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, project_id, spec_id, kind, name, slug, image, desired_replicas, status, last_error, volumes, created_by, created_at, updated_at
	`
	return scanWorkload(r.q.QueryRow(ctx, q,
		w.ProjectID, w.SpecID, string(w.Kind), w.Name, w.Slug, w.Image, w.DesiredReplicas, string(w.Status), volsJSON, w.CreatedBy,
	))
}

func (r *PostgresRepository) FindWorkloadByID(ctx context.Context, id string) (*Workload, error) {
	const q = `
		SELECT id, project_id, spec_id, kind, name, slug, image, desired_replicas, status, last_error, volumes, created_by, created_at, updated_at
		FROM workloads WHERE id = $1
	`
	return scanWorkload(r.q.QueryRow(ctx, q, id))
}

func (r *PostgresRepository) ListWorkloads(ctx context.Context, projectID string, kind Kind) ([]Workload, error) {
	conds := make([]string, 0, 2)
	args := make([]any, 0, 2)
	idx := 1
	if projectID != "" {
		conds = append(conds, fmt.Sprintf("project_id = $%d", idx))
		args = append(args, projectID)
		idx++
	}
	if kind != "" {
		conds = append(conds, fmt.Sprintf("kind = $%d", idx))
		args = append(args, string(kind))
		idx++
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	q := fmt.Sprintf(`
		SELECT id, project_id, spec_id, kind, name, slug, image, desired_replicas, status, last_error, volumes, created_by, created_at, updated_at
		FROM workloads %s ORDER BY created_at ASC
	`, where)
	return r.queryWorkloads(ctx, q, args...)
}

func (r *PostgresRepository) UpdateWorkload(ctx context.Context, id string, name, image *string, desiredReplicas *int) (*Workload, error) {
	const q = `
		UPDATE workloads
		SET name = COALESCE($2, name),
		    image = COALESCE($3, image),
		    desired_replicas = COALESCE($4, desired_replicas)
		WHERE id = $1
		RETURNING id, project_id, spec_id, kind, name, slug, image, desired_replicas, status, last_error, volumes, created_by, created_at, updated_at
	`
	return scanWorkload(r.q.QueryRow(ctx, q, id, name, image, desiredReplicas))
}

func (r *PostgresRepository) UpdateWorkloadVolumes(ctx context.Context, id string, volumes []VolumeMount) error {
	volsJSON, _ := json.Marshal(volumes)
	if volumes == nil {
		volsJSON = []byte("[]")
	}
	tag, err := r.q.Exec(ctx, `UPDATE workloads SET volumes = $2 WHERE id = $1`, id, volsJSON)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) UpdateWorkloadStatus(ctx context.Context, id string, status Status, lastError string) error {
	_, err := r.q.Exec(ctx,
		`UPDATE workloads SET status = $2, last_error = $3 WHERE id = $1`,
		id, string(status), lastError,
	)
	return err
}

func (r *PostgresRepository) DeleteWorkload(ctx context.Context, id string) error {
	tag, err := r.q.Exec(ctx, `DELETE FROM workloads WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) ReplacePorts(ctx context.Context, workloadID string, ports []Port) error {
	return r.execInTx(ctx, func(q dbtx) error {
		if _, err := q.Exec(ctx, `DELETE FROM workload_ports WHERE workload_id = $1`, workloadID); err != nil {
			return err
		}
		for _, p := range ports {
			proto := p.Protocol
			if proto == "" {
				proto = "tcp"
			}
			if _, err := q.Exec(ctx,
				`INSERT INTO workload_ports (workload_id, container_port, host_port, protocol) VALUES ($1, $2, $3, $4)`,
				workloadID, p.ContainerPort, p.HostPort, proto,
			); err != nil {
				return mapPgErr(err)
			}
		}
		return nil
	})
}

func (r *PostgresRepository) ListPorts(ctx context.Context, workloadID string) ([]Port, error) {
	rows, err := r.q.Query(ctx,
		`SELECT id, workload_id, container_port, host_port, protocol FROM workload_ports WHERE workload_id = $1 ORDER BY container_port ASC`,
		workloadID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Port, 0)
	for rows.Next() {
		var p Port
		if err := rows.Scan(&p.ID, &p.WorkloadID, &p.ContainerPort, &p.HostPort, &p.Protocol); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) UpsertEnvVars(ctx context.Context, workloadID string, vars []EnvVarRecord) error {
	return r.execInTx(ctx, func(q dbtx) error {
		const stmt = `
			INSERT INTO workload_env_vars (workload_id, key, value_encrypted, is_secret)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (workload_id, key)
			DO UPDATE SET value_encrypted = EXCLUDED.value_encrypted,
			              is_secret = EXCLUDED.is_secret
		`
		for _, v := range vars {
			if _, err := q.Exec(ctx, stmt, workloadID, v.Key, v.ValueEncrypted, v.IsSecret); err != nil {
				return mapPgErr(err)
			}
		}
		return nil
	})
}

func (r *PostgresRepository) ListEnvVars(ctx context.Context, workloadID string) ([]EnvVarRecord, error) {
	const q = `
		SELECT id, workload_id, key, value_encrypted, is_secret, created_at, updated_at
		FROM workload_env_vars WHERE workload_id = $1 ORDER BY key ASC
	`
	rows, err := r.q.Query(ctx, q, workloadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]EnvVarRecord, 0)
	for rows.Next() {
		var v EnvVarRecord
		if err := rows.Scan(&v.ID, &v.WorkloadID, &v.Key, &v.ValueEncrypted, &v.IsSecret, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) FindEnvVar(ctx context.Context, workloadID, key string) (*EnvVarRecord, error) {
	const q = `
		SELECT id, workload_id, key, value_encrypted, is_secret, created_at, updated_at
		FROM workload_env_vars WHERE workload_id = $1 AND key = $2
	`
	var v EnvVarRecord
	err := r.q.QueryRow(ctx, q, workloadID, key).
		Scan(&v.ID, &v.WorkloadID, &v.Key, &v.ValueEncrypted, &v.IsSecret, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *PostgresRepository) DeleteEnvVar(ctx context.Context, workloadID, key string) error {
	tag, err := r.q.Exec(ctx, `DELETE FROM workload_env_vars WHERE workload_id = $1 AND key = $2`, workloadID, key)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) ReplaceDependencies(ctx context.Context, workloadID string, dependsOnIDs []string) error {
	return r.execInTx(ctx, func(q dbtx) error {
		if _, err := q.Exec(ctx, `DELETE FROM workload_dependencies WHERE workload_id = $1`, workloadID); err != nil {
			return err
		}
		for _, depID := range dependsOnIDs {
			if _, err := q.Exec(ctx,
				`INSERT INTO workload_dependencies (workload_id, depends_on_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
				workloadID, depID,
			); err != nil {
				return mapPgErr(err)
			}
		}
		return nil
	})
}

func (r *PostgresRepository) ListDependencyEdges(ctx context.Context) (map[string][]string, error) {
	rows, err := r.q.Query(ctx, `SELECT workload_id, depends_on_id FROM workload_dependencies`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	edges := make(map[string][]string)
	for rows.Next() {
		var wID, dID string
		if err := rows.Scan(&wID, &dID); err != nil {
			return nil, err
		}
		edges[wID] = append(edges[wID], dID)
	}
	return edges, rows.Err()
}

func (r *PostgresRepository) ListDependencies(ctx context.Context, workloadID string) ([]string, error) {
	return r.queryIDs(ctx, `SELECT depends_on_id FROM workload_dependencies WHERE workload_id = $1`, workloadID)
}

func (r *PostgresRepository) ListDependents(ctx context.Context, workloadID string) ([]string, error) {
	return r.queryIDs(ctx, `SELECT workload_id FROM workload_dependencies WHERE depends_on_id = $1`, workloadID)
}

func (r *PostgresRepository) ListDependencyWorkloads(ctx context.Context, workloadID string) ([]Workload, error) {
	const q = `
		SELECT w.id, w.project_id, w.spec_id, w.kind, w.name, w.slug, w.image, w.desired_replicas, w.status, w.last_error, w.volumes, w.created_by, w.created_at, w.updated_at
		FROM workloads w
		INNER JOIN workload_dependencies d ON d.depends_on_id = w.id
		WHERE d.workload_id = $1
		ORDER BY w.name ASC
	`
	return r.queryWorkloads(ctx, q, workloadID)
}

func (r *PostgresRepository) ListDependentWorkloads(ctx context.Context, workloadID string) ([]Workload, error) {
	const q = `
		SELECT w.id, w.project_id, w.spec_id, w.kind, w.name, w.slug, w.image, w.desired_replicas, w.status, w.last_error, w.volumes, w.created_by, w.created_at, w.updated_at
		FROM workloads w
		INNER JOIN workload_dependencies d ON d.workload_id = w.id
		WHERE d.depends_on_id = $1
		ORDER BY w.name ASC
	`
	return r.queryWorkloads(ctx, q, workloadID)
}

func (r *PostgresRepository) ReplaceInstances(ctx context.Context, workloadID string, instances []Instance) error {
	return r.execInTx(ctx, func(q dbtx) error {
		if _, err := q.Exec(ctx, `DELETE FROM workload_instances WHERE workload_id = $1`, workloadID); err != nil {
			return err
		}
		const stmt = `
			INSERT INTO workload_instances (
				workload_id, replica_index, container_id, container_name, node_name, state, health_status, host_ports, last_checked_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		`
		for _, inst := range instances {
			portsJSON, _ := json.Marshal(inst.HostPorts)
			if inst.HostPorts == nil {
				portsJSON = []byte("[]")
			}
			node := inst.NodeName
			if node == "" {
				node = "local"
			}
			if _, err := q.Exec(ctx, stmt,
				workloadID, inst.ReplicaIndex, inst.ContainerID, inst.ContainerName, node, inst.State, inst.HealthStatus, portsJSON,
			); err != nil {
				return mapPgErr(err)
			}
		}
		return nil
	})
}

func (r *PostgresRepository) ListInstances(ctx context.Context, workloadID string) ([]Instance, error) {
	const q = `
		SELECT id, workload_id, replica_index, container_id, container_name, node_name, state, health_status, host_ports, last_checked_at, created_at, updated_at
		FROM workload_instances WHERE workload_id = $1 ORDER BY replica_index ASC
	`
	rows, err := r.q.Query(ctx, q, workloadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Instance, 0)
	for rows.Next() {
		var inst Instance
		var portsJSON []byte
		if err := rows.Scan(
			&inst.ID, &inst.WorkloadID, &inst.ReplicaIndex, &inst.ContainerID, &inst.ContainerName,
			&inst.NodeName, &inst.State, &inst.HealthStatus, &portsJSON, &inst.LastCheckedAt, &inst.CreatedAt, &inst.UpdatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(portsJSON, &inst.HostPorts)
		if inst.HostPorts == nil {
			inst.HostPorts = []int{}
		}
		out = append(out, inst)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) queryIDs(ctx context.Context, q, arg string) ([]string, error) {
	rows, err := r.q.Query(ctx, q, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) queryWorkloads(ctx context.Context, q string, args ...any) ([]Workload, error) {
	rows, err := r.q.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Workload, 0)
	for rows.Next() {
		w, err := scanWorkload(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

func scanProject(row pgx.Row) (*Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, mapPgErr(err)
	}
	return &p, nil
}

func scanWorkload(row pgx.Row) (*Workload, error) {
	var w Workload
	var kind, status string
	var volsJSON []byte
	err := row.Scan(
		&w.ID, &w.ProjectID, &w.SpecID, &kind, &w.Name, &w.Slug, &w.Image,
		&w.DesiredReplicas, &status, &w.LastError, &volsJSON, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgErr(err)
	}
	w.Kind = Kind(kind)
	w.Status = Status(status)
	_ = json.Unmarshal(volsJSON, &w.Volumes)
	if w.Volumes == nil {
		w.Volumes = []VolumeMount{}
	}
	return &w, nil
}

func mapPgErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrConflict
		case "23503":
			return ErrForeignKey
		}
	}
	return err
}
