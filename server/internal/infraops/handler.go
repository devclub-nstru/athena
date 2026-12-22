package infraops

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/response"
	"github.com/go-chi/chi/v5"
)

// Bundle groups all curated engine-specific administration services.
type Bundle struct {
	Postgres *PostgresService
	Redis    *RedisService
}

// NewBundle constructs the curated engine operations services sharing the same narrow seams.
func NewBundle(targets TargetResolver, exec ContainerExecutor, auditor Auditor, logger *slog.Logger) *Bundle {
	return &Bundle{
		Postgres: NewPostgresService(targets, exec, auditor, logger),
		Redis:    NewRedisService(targets, exec, auditor, logger),
	}
}

// Handler serves HTTP endpoints for curated infra engine operations.
type Handler struct {
	bundle *Bundle
}

// NewHandler creates an infraops HTTP handler.
func NewHandler(bundle *Bundle) *Handler {
	return &Handler{bundle: bundle}
}

func actorFromRequest(r *http.Request) (string, string) {
	ac, ok := auth.FromContext(r.Context())
	if !ok {
		return "", ""
	}
	return ac.User.ID, string(ac.User.Role)
}

func (h *Handler) ListDatabases(w http.ResponseWriter, r *http.Request) {
	res, err := h.bundle.Postgres.ListDatabases(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, res)
}

func (h *Handler) CreateDatabase(w http.ResponseWriter, r *http.Request) {
	var req CreateDatabaseRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	if err := h.bundle.Postgres.CreateDatabase(r.Context(), uid, role, chi.URLParam(r, "id"), req.Name); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, map[string]string{"message": "database created", "name": strings.TrimSpace(req.Name)})
}

func (h *Handler) DropDatabase(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.bundle.Postgres.DropDatabase(r.Context(), uid, role, chi.URLParam(r, "id"), chi.URLParam(r, "db")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "database dropped"})
}

func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.bundle.Postgres.ListRoles(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, PostgresRolesResponse{Roles: roles})
}

func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	var req CreatePostgresRoleRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	if err := h.bundle.Postgres.CreateRole(r.Context(), uid, role, chi.URLParam(r, "id"), req); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, map[string]string{"message": "role created", "name": strings.TrimSpace(req.Name)})
}

func (h *Handler) UpdateRolePassword(w http.ResponseWriter, r *http.Request) {
	var req UpdatePostgresRolePasswordRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	if err := h.bundle.Postgres.UpdateRolePassword(r.Context(), uid, role, chi.URLParam(r, "id"), chi.URLParam(r, "role"), req.Password); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "role password updated"})
}

func (h *Handler) DropRole(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.bundle.Postgres.DropRole(r.Context(), uid, role, chi.URLParam(r, "id"), chi.URLParam(r, "role")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "role dropped"})
}

func (h *Handler) GetRedisInfo(w http.ResponseWriter, r *http.Request) {
	info, err := h.bundle.Redis.GetInfo(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, info)
}

func (h *Handler) FlushRedis(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.bundle.Redis.Flush(r.Context(), uid, role, chi.URLParam(r, "id")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "redis flushed"})
}

// MountRoutes attaches engine-specific workload routes onto the /api/workloads router.
func MountRoutes(r chi.Router, bundle *Bundle) {
	if bundle == nil {
		return
	}
	h := NewHandler(bundle)

	r.Get("/{id}/databases", h.ListDatabases)
	r.Get("/{id}/pg-roles", h.ListRoles)
	r.Get("/{id}/redis/info", h.GetRedisInfo)

	r.Group(func(dev chi.Router) {
		dev.Use(auth.RequireRole(auth.RoleDeveloper, auth.RoleAdmin))
		dev.Post("/{id}/databases", h.CreateDatabase)
		dev.Delete("/{id}/databases/{db}", h.DropDatabase)
		dev.Post("/{id}/pg-roles", h.CreateRole)
		dev.Patch("/{id}/pg-roles/{role}/password", h.UpdateRolePassword)
		dev.Delete("/{id}/pg-roles/{role}", h.DropRole)
		dev.Post("/{id}/redis/flush", h.FlushRedis)
	})
}
