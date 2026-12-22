package audit

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/response"
)

// Handler exposes HTTP endpoints for querying audit logs.
type Handler struct {
	svc *Service
}

// NewHandler constructs an audit HTTP Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// ScopeFromContextFunc extracts the caller's userID and whether they are
// restricted to viewing only their own audit logs.
type ScopeFromContextFunc func(r *http.Request) (actorID string, selfOnly bool)

// List serves GET /api/audit/logs with optional filters and pagination.
func (h *Handler) List(scopeFn ScopeFromContextFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		filter := Filter{
			Action:     Action(strings.TrimSpace(q.Get("action"))),
			Outcome:    Outcome(strings.TrimSpace(q.Get("outcome"))),
			ActorID:    strings.TrimSpace(q.Get("actor_id")),
			TargetType: TargetType(strings.TrimSpace(q.Get("target_type"))),
			TargetID:   strings.TrimSpace(q.Get("target_id")),
		}

		if scopeFn != nil {
			actorID, selfOnly := scopeFn(r)
			if selfOnly {
				filter.ActorID = actorID
			}
		}

	if raw := strings.TrimSpace(q.Get("since")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			response.Error(w, apperror.BadRequest("invalid_since", "since must be RFC3339 format"))
			return
		}
		filter.Since = &t
	}
	if raw := strings.TrimSpace(q.Get("until")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			response.Error(w, apperror.BadRequest("invalid_until", "until must be RFC3339 format"))
			return
		}
		filter.Until = &t
	}
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			response.Error(w, apperror.BadRequest("invalid_limit", "limit must be an integer"))
			return
		}
		filter.Limit = n
	}
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			response.Error(w, apperror.BadRequest("invalid_offset", "offset must be an integer"))
			return
		}
		filter.Offset = n
	}

	resp, err := h.svc.List(r.Context(), filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, resp)
	}
}
