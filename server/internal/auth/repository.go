package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a requested auth record does not exist.
var ErrNotFound = errors.New("record not found")

type dbtx interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository defines persistence operations for users, sessions, and backup keys.
type Repository interface {
	// Transactions
	WithTx(ctx context.Context, fn func(tx Repository) error) error

	// Users
	FindUserByID(ctx context.Context, id string) (*User, error)
	FindUserByKaelSub(ctx context.Context, sub string) (*User, error)
	FindUserByEmail(ctx context.Context, email string) (*User, error)
	CreateKaelUser(ctx context.Context, claims *KaelIDClaims) (*User, error)
	CreateAdminUser(ctx context.Context, email, name string) (*User, error)
	LinkAndUpdateKaelUser(ctx context.Context, userID string, claims *KaelIDClaims) (*User, error)
	UpdateKaelUserProfile(ctx context.Context, userID string, claims *KaelIDClaims) (*User, error)
	CountActiveAdmins(ctx context.Context) (int, error)
	ListUsers(ctx context.Context) ([]User, error)
	UpdateUserRole(ctx context.Context, id string, role Role) (*User, error)
	UpdateUserActive(ctx context.Context, id string, isActive bool) (*User, error)

	// Sessions
	CreateSession(ctx context.Context, s *Session) (*Session, error)
	FindActiveSessionByID(ctx context.Context, id string) (*Session, error)
	ListActiveSessionsByUser(ctx context.Context, userID string) ([]Session, error)
	RotateSessionRefreshToken(ctx context.Context, sessionID, newHash string, expiresAt time.Time) error
	RevokeSession(ctx context.Context, id string) error
	RevokeSessionByIDAndUser(ctx context.Context, sessionID, userID string) error
	RevokeAllSessionsByUser(ctx context.Context, userID, keepSessionID string) (int64, error)
	RevokeSessionsByUserID(ctx context.Context, userID string) error
	RevokeSessionsByKaelSID(ctx context.Context, kaelSID string) error
	RevokeSessionsByKaelSub(ctx context.Context, kaelSub string) error
	TouchSession(ctx context.Context, id string) error
	DeleteExpiredAndRevokedSessions(ctx context.Context, retention time.Duration) (int64, error)

	// Backup keys
	CreateBackupKey(ctx context.Context, k *BackupKey) (*BackupKey, error)
	CountActiveBackupKeysByUser(ctx context.Context, userID string) (int, error)
	FindActiveBackupKeyByKeyID(ctx context.Context, keyID string) (*BackupKey, error)
	ListBackupKeysByUser(ctx context.Context, userID string) ([]BackupKey, error)
	RevokeBackupKey(ctx context.Context, id, userID string) error
	TouchBackupKey(ctx context.Context, id string) error
}

// PostgresRepository implements Repository using pgxpool.Pool (or an active pgx.Tx).
type PostgresRepository struct {
	pool *pgxpool.Pool
	q    dbtx
	inTx bool
}

// NewPostgresRepository constructs a PostgreSQL-backed auth repository.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool, q: pool}
}

// WithTx executes fn inside a single PostgreSQL transaction.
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

func (r *PostgresRepository) FindUserByID(ctx context.Context, id string) (*User, error) {
	const q = `
		SELECT id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	return scanUser(r.q.QueryRow(ctx, q, id))
}

func (r *PostgresRepository) FindUserByKaelSub(ctx context.Context, sub string) (*User, error) {
	const q = `
		SELECT id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
		FROM users
		WHERE kael_sub = $1
	`
	return scanUser(r.q.QueryRow(ctx, q, sub))
}

func (r *PostgresRepository) FindUserByEmail(ctx context.Context, email string) (*User, error) {
	const q = `
		SELECT id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
	`
	return scanUser(r.q.QueryRow(ctx, q, strings.TrimSpace(email)))
}

func (r *PostgresRepository) CreateKaelUser(ctx context.Context, claims *KaelIDClaims) (*User, error) {
	const q = `
		INSERT INTO users (kael_sub, email, email_verified, name, picture_url)
		VALUES ($1, LOWER($2), $3, $4, $5)
		RETURNING id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
	`
	return scanUser(r.q.QueryRow(ctx, q,
		claims.Subject,
		strings.TrimSpace(claims.Email),
		claims.EmailVerified,
		claims.Name,
		claims.Picture,
	))
}

func (r *PostgresRepository) CreateAdminUser(ctx context.Context, email, name string) (*User, error) {
	const q = `
		INSERT INTO users (email, email_verified, name, role, is_active)
		VALUES (LOWER($1), FALSE, $2, 'admin', TRUE)
		RETURNING id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
	`
	return scanUser(r.q.QueryRow(ctx, q, strings.TrimSpace(email), strings.TrimSpace(name)))
}

func (r *PostgresRepository) CountActiveAdmins(ctx context.Context) (int, error) {
	const q = `SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = TRUE`
	var count int
	if err := r.q.QueryRow(ctx, q).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (r *PostgresRepository) ListUsers(ctx context.Context) ([]User, error) {
	const q = `
		SELECT id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
		FROM users
		ORDER BY created_at ASC
	`
	rows, err := r.q.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	return users, rows.Err()
}

func (r *PostgresRepository) UpdateUserRole(ctx context.Context, id string, role Role) (*User, error) {
	const q = `
		UPDATE users
		SET role = $2
		WHERE id = $1
		RETURNING id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
	`
	return scanUser(r.q.QueryRow(ctx, q, id, string(role)))
}

func (r *PostgresRepository) UpdateUserActive(ctx context.Context, id string, isActive bool) (*User, error) {
	const q = `
		UPDATE users
		SET is_active = $2
		WHERE id = $1
		RETURNING id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
	`
	return scanUser(r.q.QueryRow(ctx, q, id, isActive))
}

func (r *PostgresRepository) LinkAndUpdateKaelUser(ctx context.Context, userID string, claims *KaelIDClaims) (*User, error) {
	const q = `
		UPDATE users
		SET kael_sub = $2,
		    email = LOWER($3),
		    email_verified = $4,
		    name = CASE WHEN $5 <> '' THEN $5 ELSE name END,
		    picture_url = CASE WHEN $6 <> '' THEN $6 ELSE picture_url END
		WHERE id = $1
		RETURNING id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
	`
	return scanUser(r.q.QueryRow(ctx, q,
		userID,
		claims.Subject,
		strings.TrimSpace(claims.Email),
		claims.EmailVerified,
		claims.Name,
		claims.Picture,
	))
}

func (r *PostgresRepository) UpdateKaelUserProfile(ctx context.Context, userID string, claims *KaelIDClaims) (*User, error) {
	const q = `
		UPDATE users
		SET email = CASE WHEN $2 <> '' THEN LOWER($2) ELSE email END,
		    email_verified = $3,
		    name = CASE WHEN $4 <> '' THEN $4 ELSE name END,
		    picture_url = CASE WHEN $5 <> '' THEN $5 ELSE picture_url END
		WHERE id = $1
		RETURNING id, kael_sub, email, email_verified, name, picture_url, role, is_active, created_at, updated_at
	`
	return scanUser(r.q.QueryRow(ctx, q,
		userID,
		strings.TrimSpace(claims.Email),
		claims.EmailVerified,
		claims.Name,
		claims.Picture,
	))
}

func (r *PostgresRepository) CreateSession(ctx context.Context, s *Session) (*Session, error) {
	const q = `
		INSERT INTO sessions (
			user_id, kael_sid, refresh_token_hash, auth_method,
			device_id, device_name, device_type, browser, os,
			ip_address, user_agent, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, user_id, kael_sid, refresh_token_hash, auth_method,
		          device_id, device_name, device_type, browser, os,
		          ip_address, user_agent, expires_at, revoked_at, created_at, last_used_at
	`
	return scanSession(r.q.QueryRow(ctx, q,
		s.UserID,
		s.KaelSID,
		s.RefreshTokenHash,
		string(s.AuthMethod),
		s.DeviceID,
		s.DeviceName,
		s.DeviceType,
		s.Browser,
		s.OS,
		s.IPAddress,
		s.UserAgent,
		s.ExpiresAt,
	))
}

func (r *PostgresRepository) FindActiveSessionByID(ctx context.Context, id string) (*Session, error) {
	const q = `
		SELECT id, user_id, kael_sid, refresh_token_hash, auth_method,
		       device_id, device_name, device_type, browser, os,
		       ip_address, user_agent, expires_at, revoked_at, created_at, last_used_at
		FROM sessions
		WHERE id = $1
		  AND revoked_at IS NULL
		  AND expires_at > NOW()
	`
	return scanSession(r.q.QueryRow(ctx, q, id))
}

func (r *PostgresRepository) ListActiveSessionsByUser(ctx context.Context, userID string) ([]Session, error) {
	const q = `
		SELECT id, user_id, kael_sid, refresh_token_hash, auth_method,
		       device_id, device_name, device_type, browser, os,
		       ip_address, user_agent, expires_at, revoked_at, created_at, last_used_at
		FROM sessions
		WHERE user_id = $1
		  AND revoked_at IS NULL
		  AND expires_at > NOW()
		ORDER BY last_used_at DESC
	`
	rows, err := r.q.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := make([]Session, 0)
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, *s)
	}
	return sessions, rows.Err()
}

func (r *PostgresRepository) RevokeSessionByIDAndUser(ctx context.Context, sessionID, userID string) error {
	const q = `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL
	`
	tag, err := r.q.Exec(ctx, q, sessionID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) RevokeAllSessionsByUser(ctx context.Context, userID, keepSessionID string) (int64, error) {
	if keepSessionID != "" {
		const q = `
			UPDATE sessions
			SET revoked_at = NOW()
			WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL AND expires_at > NOW()
		`
		tag, err := r.q.Exec(ctx, q, userID, keepSessionID)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), nil
	}
	const q = `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > NOW()
	`
	tag, err := r.q.Exec(ctx, q, userID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *PostgresRepository) DeleteExpiredAndRevokedSessions(ctx context.Context, retention time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-retention)
	const q = `
		DELETE FROM sessions
		WHERE (revoked_at IS NOT NULL AND revoked_at < $1)
		   OR expires_at < $1
	`
	tag, err := r.q.Exec(ctx, q, cutoff)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *PostgresRepository) RotateSessionRefreshToken(ctx context.Context, sessionID, newHash string, expiresAt time.Time) error {
	const q = `
		UPDATE sessions
		SET refresh_token_hash = $2,
		    expires_at = $3,
		    last_used_at = NOW()
		WHERE id = $1
		  AND revoked_at IS NULL
	`
	tag, err := r.q.Exec(ctx, q, sessionID, newHash, expiresAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) RevokeSession(ctx context.Context, id string) error {
	const q = `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE id = $1 AND revoked_at IS NULL
	`
	_, err := r.q.Exec(ctx, q, id)
	return err
}

func (r *PostgresRepository) RevokeSessionsByUserID(ctx context.Context, userID string) error {
	const q = `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE user_id = $1 AND revoked_at IS NULL
	`
	_, err := r.q.Exec(ctx, q, userID)
	return err
}

func (r *PostgresRepository) RevokeSessionsByKaelSID(ctx context.Context, kaelSID string) error {
	const q = `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE kael_sid = $1 AND revoked_at IS NULL
	`
	_, err := r.q.Exec(ctx, q, kaelSID)
	return err
}

func (r *PostgresRepository) RevokeSessionsByKaelSub(ctx context.Context, kaelSub string) error {
	const q = `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE revoked_at IS NULL
		  AND user_id = (SELECT id FROM users WHERE kael_sub = $1)
	`
	_, err := r.q.Exec(ctx, q, kaelSub)
	return err
}

func (r *PostgresRepository) TouchSession(ctx context.Context, id string) error {
	const q = `UPDATE sessions SET last_used_at = NOW() WHERE id = $1`
	_, err := r.q.Exec(ctx, q, id)
	return err
}

func (r *PostgresRepository) CreateBackupKey(ctx context.Context, k *BackupKey) (*BackupKey, error) {
	const q = `
		INSERT INTO backup_keys (user_id, name, key_id, fingerprint, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, user_id, name, key_id, fingerprint, expires_at, revoked_at, last_used_at, created_at
	`
	return scanBackupKey(r.q.QueryRow(ctx, q,
		k.UserID,
		k.Name,
		k.KeyID,
		k.Fingerprint,
		k.ExpiresAt,
	))
}

func (r *PostgresRepository) CountActiveBackupKeysByUser(ctx context.Context, userID string) (int, error) {
	const q = `
		SELECT COUNT(*)
		FROM backup_keys
		WHERE user_id = $1
		  AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > NOW())
	`
	var count int
	if err := r.q.QueryRow(ctx, q, userID).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (r *PostgresRepository) FindActiveBackupKeyByKeyID(ctx context.Context, keyID string) (*BackupKey, error) {
	const q = `
		SELECT id, user_id, name, key_id, fingerprint, expires_at, revoked_at, last_used_at, created_at
		FROM backup_keys
		WHERE key_id = $1
		  AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > NOW())
	`
	return scanBackupKey(r.q.QueryRow(ctx, q, keyID))
}

func (r *PostgresRepository) ListBackupKeysByUser(ctx context.Context, userID string) ([]BackupKey, error) {
	const q = `
		SELECT id, user_id, name, key_id, fingerprint, expires_at, revoked_at, last_used_at, created_at
		FROM backup_keys
		WHERE user_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.q.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	keys := make([]BackupKey, 0)
	for rows.Next() {
		k, err := scanBackupKey(rows)
		if err != nil {
			return nil, err
		}
		keys = append(keys, *k)
	}
	return keys, rows.Err()
}

func (r *PostgresRepository) RevokeBackupKey(ctx context.Context, id, userID string) error {
	const q = `
		UPDATE backup_keys
		SET revoked_at = NOW()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL
	`
	tag, err := r.q.Exec(ctx, q, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) TouchBackupKey(ctx context.Context, id string) error {
	const q = `UPDATE backup_keys SET last_used_at = NOW() WHERE id = $1`
	_, err := r.q.Exec(ctx, q, id)
	return err
}

func scanUser(row pgx.Row) (*User, error) {
	var u User
	var role string
	err := row.Scan(
		&u.ID,
		&u.KaelSub,
		&u.Email,
		&u.EmailVerified,
		&u.Name,
		&u.PictureURL,
		&role,
		&u.IsActive,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Role = Role(role)
	return &u, nil
}

func scanSession(row pgx.Row) (*Session, error) {
	var s Session
	var method string
	err := row.Scan(
		&s.ID,
		&s.UserID,
		&s.KaelSID,
		&s.RefreshTokenHash,
		&method,
		&s.DeviceID,
		&s.DeviceName,
		&s.DeviceType,
		&s.Browser,
		&s.OS,
		&s.IPAddress,
		&s.UserAgent,
		&s.ExpiresAt,
		&s.RevokedAt,
		&s.CreatedAt,
		&s.LastUsedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.AuthMethod = AuthMethod(method)
	return &s, nil
}

func scanBackupKey(row pgx.Row) (*BackupKey, error) {
	var k BackupKey
	err := row.Scan(
		&k.ID,
		&k.UserID,
		&k.Name,
		&k.KeyID,
		&k.Fingerprint,
		&k.ExpiresAt,
		&k.RevokedAt,
		&k.LastUsedAt,
		&k.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}
