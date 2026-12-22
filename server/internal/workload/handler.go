package workload

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/response"
	"github.com/go-chi/chi/v5"
)

// Handler exposes HTTP endpoints for projects, workloads, ports, env vars, and dependencies.
type Handler struct {
	svc *Service
}

// NewHandler constructs a workload HTTP Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func actorFromRequest(r *http.Request) (id, role string) {
	if ac, ok := auth.FromContext(r.Context()); ok {
		return ac.User.ID, string(ac.User.Role)
	}
	return "", ""
}

// --- Projects ---

func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var req CreateProjectRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	p, err := h.svc.CreateProject(r.Context(), uid, role, req)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, p)
}

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.svc.ListProjects(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, ProjectListResponse{Projects: projects})
}

func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
	detail, err := h.svc.GetProjectDetail(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, detail)
}

func (h *Handler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	var req UpdateProjectRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	p, err := h.svc.UpdateProject(r.Context(), chi.URLParam(r, "id"), req)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, p)
}

func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.svc.DeleteProject(r.Context(), uid, role, chi.URLParam(r, "id")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "project deleted"})
}

func (h *Handler) SetProjectInfra(w http.ResponseWriter, r *http.Request) {
	var req AttachInfraRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	if err := h.svc.SetProjectInfra(r.Context(), chi.URLParam(r, "id"), req); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "project infra updated"})
}

// --- Workloads ---

func (h *Handler) CreateWorkload(w http.ResponseWriter, r *http.Request) {
	var req CreateWorkloadRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	detail, err := h.svc.CreateWorkload(r.Context(), uid, role, req)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, detail)
}

func (h *Handler) ListWorkloads(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.svc.ListWorkloads(r.Context(), strings.TrimSpace(q.Get("project_id")), Kind(strings.TrimSpace(q.Get("kind"))))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, WorkloadListResponse{Workloads: list})
}

func (h *Handler) GetWorkload(w http.ResponseWriter, r *http.Request) {
	detail, err := h.svc.GetWorkloadDetail(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, detail)
}

func (h *Handler) UpdateWorkload(w http.ResponseWriter, r *http.Request) {
	var req UpdateWorkloadRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	detail, err := h.svc.UpdateWorkload(r.Context(), uid, role, chi.URLParam(r, "id"), req)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, detail)
}

func (h *Handler) ScaleWorkload(w http.ResponseWriter, r *http.Request) {
	var req ScaleWorkloadRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	wl, err := h.svc.ScaleWorkload(r.Context(), uid, role, chi.URLParam(r, "id"), req.DesiredReplicas)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, wl)
}

func (h *Handler) DeleteWorkload(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.svc.DeleteWorkload(r.Context(), uid, role, chi.URLParam(r, "id")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "workload deleted"})
}

func (h *Handler) SetEnv(w http.ResponseWriter, r *http.Request) {
	var req SetEnvRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	if err := h.svc.SetEnvVars(r.Context(), uid, role, chi.URLParam(r, "id"), req.Vars); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "environment variables updated"})
}

func (h *Handler) DeleteEnv(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.svc.DeleteEnvVar(r.Context(), uid, role, chi.URLParam(r, "id"), chi.URLParam(r, "key")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "environment variable deleted"})
}

func (h *Handler) RevealEnv(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	resp, err := h.svc.RevealEnvVar(r.Context(), uid, role, chi.URLParam(r, "id"), chi.URLParam(r, "key"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, resp)
}

func (h *Handler) SetDependencies(w http.ResponseWriter, r *http.Request) {
	var req SetDependenciesRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	if err := h.svc.SetDependencies(r.Context(), uid, role, chi.URLParam(r, "id"), req.DependsOn); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "dependencies updated"})
}

func (h *Handler) RecreateWorkload(w http.ResponseWriter, r *http.Request) {
	resetVolumes := r.URL.Query().Get("reset_volumes") == "true"
	uid, role := actorFromRequest(r)
	if err := h.svc.RecreateWorkload(r.Context(), uid, role, chi.URLParam(r, "id"), resetVolumes); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "workload recreate scheduled"})
}

func (h *Handler) ListDatabases(w http.ResponseWriter, r *http.Request) {
	dbs, err := h.svc.ListPostgresDatabases(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, DatabasesResponse{Databases: dbs})
}

func (h *Handler) CreateDatabase(w http.ResponseWriter, r *http.Request) {
	var req CreateDatabaseRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}
	uid, role := actorFromRequest(r)
	if err := h.svc.CreatePostgresDatabase(r.Context(), uid, role, chi.URLParam(r, "id"), req.Name); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, map[string]string{"message": "database created", "name": strings.TrimSpace(req.Name)})
}

func (h *Handler) DropDatabase(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.svc.DropPostgresDatabase(r.Context(), uid, role, chi.URLParam(r, "id"), chi.URLParam(r, "db")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "database dropped"})
}

func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.svc.ListPostgresRoles(r.Context(), chi.URLParam(r, "id"))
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
	if err := h.svc.CreatePostgresRole(r.Context(), uid, role, chi.URLParam(r, "id"), req); err != nil {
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
	if err := h.svc.UpdatePostgresRolePassword(r.Context(), uid, role, chi.URLParam(r, "id"), chi.URLParam(r, "role"), req.Password); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "role password updated"})
}

func (h *Handler) DropRole(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.svc.DropPostgresRole(r.Context(), uid, role, chi.URLParam(r, "id"), chi.URLParam(r, "role")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "role dropped"})
}

func (h *Handler) GetRedisInfo(w http.ResponseWriter, r *http.Request) {
	info, err := h.svc.GetRedisInfo(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, info)
}

func (h *Handler) FlushRedis(w http.ResponseWriter, r *http.Request) {
	uid, role := actorFromRequest(r)
	if err := h.svc.FlushRedis(r.Context(), uid, role, chi.URLParam(r, "id")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "redis flushed"})
}

func (h *Handler) GetGraph(w http.ResponseWriter, r *http.Request) {
	graph, err := h.svc.GetDependencyGraph(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, graph)
}

func (h *Handler) ListInstances(w http.ResponseWriter, r *http.Request) {
	instances, err := h.svc.ListInstances(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, InstanceListResponse{Instances: instances})
}

func (h *Handler) GetLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	replica := 0
	if raw := strings.TrimSpace(q.Get("replica")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			replica = n
		}
	}
	tail := 200
	if raw := strings.TrimSpace(q.Get("tail")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			tail = n
		}
	}
	resp, err := h.svc.GetLogs(r.Context(), chi.URLParam(r, "id"), replica, tail)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, resp)
}

// StreamLogs serves GET /api/workloads/{id}/logs/stream as Server-Sent Events (SSE).
func (h *Handler) StreamLogs(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		response.Error(w, apperror.Internal("streaming not supported"))
		return
	}

	q := r.URL.Query()
	replica := 0
	if raw := strings.TrimSpace(q.Get("replica")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			replica = n
		}
	}
	tail := 200
	if raw := strings.TrimSpace(q.Get("tail")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			tail = n
		}
	}

	stream, _, err := h.svc.OpenLogStream(r.Context(), chi.URLParam(r, "id"), replica, tail)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer stream.Close()

	// Disable the server write deadline for long-lived SSE connections.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	lineCh := make(chan string, 64)
	errCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stream)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			select {
			case lineCh <- scanner.Text():
			case <-r.Context().Done():
				return
			}
		}
		if err := scanner.Err(); err != nil {
			errCh <- err
		} else {
			errCh <- io.EOF
		}
	}()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case line := <-lineCh:
			_, _ = fmt.Fprintf(w, "data: %s\n\n", line)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-errCh:
			_, _ = fmt.Fprint(w, "event: end\ndata: eof\n\n")
			flusher.Flush()
			return
		}
	}
}
