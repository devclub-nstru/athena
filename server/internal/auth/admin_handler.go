package auth

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/response"
	"github.com/go-chi/chi/v5"
)

// ListUsers returns all users (admin only).
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.svc.ListUsers(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, UserListResponse{Users: users})
}

// UpdateUserRole promotes or demotes a user's role (admin only).
func (h *Handler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
	var req UpdateUserRoleRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}

	user, err := h.svc.UpdateUserRole(r.Context(), chi.URLParam(r, "id"), req.Role)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, user)
}

// UpdateUserStatus enables or disables a user account (admin only).
func (h *Handler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	var req UpdateUserStatusRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}

	user, err := h.svc.UpdateUserStatus(r.Context(), chi.URLParam(r, "id"), req.IsActive)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, user)
}
