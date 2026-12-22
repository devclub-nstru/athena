package audit

import (
	"context"
	"log/slog"
	"time"

	"github.com/devclub-nstru/athena/internal/apperror"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// Service records and queries strongly-typed audit events.
type Service struct {
	repo   Repository
	logger *slog.Logger
}

// NewService constructs an audit Service.
func NewService(repo Repository, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repo: repo, logger: logger}
}

// Record logs an audit event to slog and persists it to PostgreSQL best-effort
// so transient DB issues never break the caller's primary operation.
func (s *Service) Record(ctx context.Context, e Event) {
	if s == nil {
		return
	}
	if e.Outcome == "" {
		e.Outcome = OutcomeSuccess
	}

	s.logger.Info("audit event",
		"action", e.Action,
		"outcome", e.Outcome,
		"actor_id", e.ActorID,
		"target_type", e.TargetType,
		"target_id", e.TargetID,
		"reason", e.Reason,
	)

	if s.repo == nil {
		return
	}

	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.repo.Insert(writeCtx, e); err != nil {
		s.logger.Error("failed to persist audit log", "action", e.Action, "error", err)
	}
}

// List returns filtered, paginated audit log entries.
func (s *Service) List(ctx context.Context, f Filter) (*ListResponse, error) {
	if f.Outcome != "" && !f.Outcome.IsValid() {
		return nil, apperror.BadRequest("invalid_outcome", "outcome must be one of: success, failure, denied")
	}
	if f.Limit <= 0 {
		f.Limit = defaultLimit
	}
	if f.Limit > maxLimit {
		f.Limit = maxLimit
	}
	if f.Offset < 0 {
		f.Offset = 0
	}

	entries, total, err := s.repo.List(ctx, f)
	if err != nil {
		s.logger.Error("failed to query audit logs", "error", err)
		return nil, apperror.Internal("failed to list audit logs")
	}
	return &ListResponse{
		Logs:   entries,
		Total:  total,
		Limit:  f.Limit,
		Offset: f.Offset,
	}, nil
}
