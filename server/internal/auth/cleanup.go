package auth

import (
	"context"
	"time"
)

const (
	// DefaultSessionCleanupInterval is how often the background pruner runs.
	DefaultSessionCleanupInterval = time.Hour
	// DefaultSessionRetention is how long expired/revoked sessions are kept
	// before being permanently deleted.
	DefaultSessionRetention = 24 * time.Hour
)

// StartSessionCleanup periodically deletes expired and revoked sessions until
// ctx is canceled.
func (s *Service) StartSessionCleanup(ctx context.Context, interval, retention time.Duration) {
	if interval <= 0 {
		interval = DefaultSessionCleanupInterval
	}
	if retention <= 0 {
		retention = DefaultSessionRetention
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pruneCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				deleted, err := s.CleanupSessions(pruneCtx, retention)
				cancel()
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					s.logger.Error("session cleanup failed", "error", err)
					continue
				}
				if deleted > 0 {
					s.logger.Info("pruned expired/revoked sessions", "count", deleted)
				}
			}
		}
	}()
}
