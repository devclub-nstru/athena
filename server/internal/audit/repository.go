package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository persists and queries typed audit log entries.
type Repository interface {
	Insert(ctx context.Context, e Event) error
	List(ctx context.Context, f Filter) ([]Entry, int, error)
}

// PostgresRepository implements Repository using pgxpool.Pool.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository constructs a PostgreSQL-backed audit repository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) Insert(ctx context.Context, e Event) error {
	metaBytes := []byte("{}")
	if len(e.Metadata) > 0 {
		var err error
		metaBytes, err = json.Marshal(e.Metadata)
		if err != nil {
			return fmt.Errorf("marshal audit metadata: %w", err)
		}
	}

	const q = `
		INSERT INTO audit_logs (
			action, outcome, actor_id, actor_role, target_type, target_id,
			session_id, device_id, ip_address, user_agent, reason, metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`
	_, err := r.pool.Exec(ctx, q,
		string(e.Action),
		string(e.Outcome),
		nullableString(e.ActorID),
		nullableString(e.ActorRole),
		nullableString(string(e.TargetType)),
		nullableString(e.TargetID),
		nullableString(e.SessionID),
		nullableString(e.DeviceID),
		nullableString(e.IPAddress),
		nullableString(e.UserAgent),
		nullableString(e.Reason),
		metaBytes,
	)
	return err
}

func (r *PostgresRepository) List(ctx context.Context, f Filter) ([]Entry, int, error) {
	conditions := make([]string, 0, 7)
	args := make([]any, 0, 9)
	idx := 1

	add := func(expr string, val any) {
		conditions = append(conditions, fmt.Sprintf(expr, idx))
		args = append(args, val)
		idx++
	}

	if f.Action != "" {
		add("action = $%d", string(f.Action))
	}
	if f.Outcome != "" {
		add("outcome = $%d", string(f.Outcome))
	}
	if f.ActorID != "" {
		add("actor_id = $%d", f.ActorID)
	}
	if f.TargetType != "" {
		add("target_type = $%d", string(f.TargetType))
	}
	if f.TargetID != "" {
		add("target_id = $%d", f.TargetID)
	}
	if f.Since != nil {
		add("created_at >= $%d", *f.Since)
	}
	if f.Until != nil {
		add("created_at <= $%d", *f.Until)
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM audit_logs %s`, where)
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := append(append([]any{}, args...), f.Limit, f.Offset)
	q := fmt.Sprintf(`
		SELECT id, action, outcome, actor_id, actor_role, target_type, target_id,
		       session_id, device_id, ip_address, user_agent, reason, metadata, created_at
		FROM audit_logs
		%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, idx, idx+1)

	rows, err := r.pool.Query(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	entries := make([]Entry, 0)
	for rows.Next() {
		var e Entry
		var action, outcome string
		var targetType *string
		var metaBytes []byte

		if err := rows.Scan(
			&e.ID,
			&action,
			&outcome,
			&e.ActorID,
			&e.ActorRole,
			&targetType,
			&e.TargetID,
			&e.SessionID,
			&e.DeviceID,
			&e.IPAddress,
			&e.UserAgent,
			&e.Reason,
			&metaBytes,
			&e.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		e.Action = Action(action)
		e.Outcome = Outcome(outcome)
		if targetType != nil {
			tt := TargetType(*targetType)
			e.TargetType = &tt
		}
		if len(metaBytes) > 0 {
			_ = json.Unmarshal(metaBytes, &e.Metadata)
		}
		entries = append(entries, e)
	}
	return entries, total, rows.Err()
}

func nullableString(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
