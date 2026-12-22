package auth

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/response"
	"github.com/go-chi/chi/v5"
)

// ListSessions lists active sessions for the currently authenticated user.
func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	ac, ok := FromContext(r.Context())
	if !ok {
		response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
		return
	}
	sessions, err := h.svc.ListUserSessions(r.Context(), ac.User.ID, ac.Session.ID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, SessionListResponse{Sessions: sessions})
}

// RevokeMySession revokes a single active session owned by the caller.
func (h *Handler) RevokeMySession(w http.ResponseWriter, r *http.Request) {
	ac, ok := FromContext(r.Context())
	if !ok {
		response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
		return
	}
	sessionID := chi.URLParam(r, "id")
	if err := h.svc.RevokeUserSession(r.Context(), sessionID, ac.User.ID); err != nil {
		response.Error(w, err)
		return
	}
	if sessionID == ac.Session.ID {
		h.clearCookie(w, sessionCookieName, "/")
		h.clearCookie(w, kaelRefreshCookieName, "/api/auth")
	}
	response.JSON(w, http.StatusOK, MessageResponse{Message: "session revoked"})
}

// RevokeAllMySessions logs out all of the caller's devices (or all other
// devices when keep_current=true is supplied).
func (h *Handler) RevokeAllMySessions(w http.ResponseWriter, r *http.Request) {
	ac, ok := FromContext(r.Context())
	if !ok {
		response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
		return
	}

	var req RevokeAllSessionsRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req); err != nil {
			response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
			return
		}
	}
	if r.URL.Query().Get("keep_current") == "true" {
		req.KeepCurrent = true
	}

	keepID := ""
	if req.KeepCurrent {
		keepID = ac.Session.ID
	}

	count, err := h.svc.RevokeAllUserSessions(r.Context(), ac.User.ID, keepID)
	if err != nil {
		response.Error(w, err)
		return
	}

	if !req.KeepCurrent {
		h.clearCookie(w, sessionCookieName, "/")
		h.clearCookie(w, kaelRefreshCookieName, "/api/auth")
	}
	response.JSON(w, http.StatusOK, RevokeSessionsResponse{RevokedCount: count})
}
