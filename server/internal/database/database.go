package database

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/devclub-nstru/athena/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultHealthyCheckInterval = 15 * time.Second
	defaultRetryInitialBackoff  = 2 * time.Second
	defaultRetryMaxBackoff      = 30 * time.Second
)

// DB wraps a pgxpool.Pool and tracks live connectivity with background retries
// so non-DB endpoints keep running in degraded mode when Postgres is unavailable.
type DB struct {
	Pool    *pgxpool.Pool
	timeout time.Duration
	logger  *slog.Logger
	healthy atomic.Bool
}

// New initializes a PostgreSQL connection pool. Only invalid configuration
// returns an error; transient connection/ping failures start the DB in degraded
// mode so the server can keep running and retry in the background.
func New(ctx context.Context, cfg config.DatabaseConfig, logger *slog.Logger) (*DB, error) {
	if logger == nil {
		logger = slog.Default()
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}

	db := &DB{
		Pool:    pool,
		timeout: cfg.ConnectTimeout,
		logger:  logger,
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		db.healthy.Store(false)
		logger.Warn("database unreachable at startup; starting in degraded mode and retrying in background", "error", err)
	} else {
		db.healthy.Store(true)
	}

	return db, nil
}

// Ping verifies that the database connection is alive and updates the cached
// health state.
func (d *DB) Ping(ctx context.Context) error {
	if d == nil || d.Pool == nil {
		return fmt.Errorf("database pool is not initialized")
	}
	err := d.Pool.Ping(ctx)
	d.healthy.Store(err == nil)
	return err
}

// IsHealthy reports the most recently observed database health state.
func (d *DB) IsHealthy() bool {
	if d == nil {
		return false
	}
	return d.healthy.Load()
}

// StartMonitor continuously checks database health in the background, backing
// off exponentially when Postgres is unreachable, until ctx is canceled.
func (d *DB) StartMonitor(ctx context.Context) {
	if d == nil || d.Pool == nil {
		return
	}
	go func() {
		backoff := defaultRetryInitialBackoff
		for {
			wait := defaultHealthyCheckInterval
			if !d.healthy.Load() {
				wait = backoff
			}

			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}

			wasHealthy := d.healthy.Load()
			pingCtx, cancel := context.WithTimeout(ctx, d.timeout)
			err := d.Pool.Ping(pingCtx)
			cancel()

			if err != nil {
				if ctx.Err() != nil {
					return
				}
				d.healthy.Store(false)
				if wasHealthy {
					d.logger.Warn("database connection lost; entering degraded mode", "error", err)
					backoff = defaultRetryInitialBackoff
				} else {
					d.logger.Warn("database still unreachable; will retry", "retry_in", backoff, "error", err)
					backoff *= 2
					if backoff > defaultRetryMaxBackoff {
						backoff = defaultRetryMaxBackoff
					}
				}
				continue
			}

			d.healthy.Store(true)
			backoff = defaultRetryInitialBackoff
			if !wasHealthy {
				d.logger.Info("database connection restored; exiting degraded mode")
			}
		}
	}()
}

// Close releases all pooled database connections.
func (d *DB) Close() {
	if d != nil && d.Pool != nil {
		d.Pool.Close()
	}
}
