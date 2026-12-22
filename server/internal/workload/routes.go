package workload

import (
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/go-chi/chi/v5"
)

// ProjectRoutes mounts project endpoints under /api/projects.
func ProjectRoutes(svc *Service) chi.Router {
	h := NewHandler(svc)
	r := chi.NewRouter()

	r.Get("/", h.ListProjects)
	r.Get("/{id}", h.GetProject)

	r.Group(func(dev chi.Router) {
		dev.Use(auth.RequireRole(auth.RoleDeveloper, auth.RoleAdmin))
		dev.Post("/", h.CreateProject)
		dev.Patch("/{id}", h.UpdateProject)
		dev.Delete("/{id}", h.DeleteProject)
		dev.Post("/{id}/infra", h.SetProjectInfra)
	})

	return r
}

// WorkloadRoutes mounts workload endpoints under /api/workloads.
func WorkloadRoutes(svc *Service) chi.Router {
	h := NewHandler(svc)
	r := chi.NewRouter()

	r.Get("/", h.ListWorkloads)
	r.Get("/{id}", h.GetWorkload)
	r.Get("/{id}/instances", h.ListInstances)
	r.Get("/{id}/logs", h.GetLogs)
	r.Get("/{id}/logs/stream", h.StreamLogs)
	r.Get("/{id}/databases", h.ListDatabases)
	r.Get("/{id}/pg-roles", h.ListRoles)
	r.Get("/{id}/redis/info", h.GetRedisInfo)
	r.Get("/{id}/graph", h.GetGraph)

	r.Group(func(dev chi.Router) {
		dev.Use(auth.RequireRole(auth.RoleDeveloper, auth.RoleAdmin))
		dev.Post("/", h.CreateWorkload)
		dev.Patch("/{id}", h.UpdateWorkload)
		dev.Delete("/{id}", h.DeleteWorkload)
		dev.Post("/{id}/scale", h.ScaleWorkload)
		dev.Post("/{id}/recreate", h.RecreateWorkload)
		dev.Post("/{id}/databases", h.CreateDatabase)
		dev.Delete("/{id}/databases/{db}", h.DropDatabase)
		dev.Post("/{id}/pg-roles", h.CreateRole)
		dev.Patch("/{id}/pg-roles/{role}/password", h.UpdateRolePassword)
		dev.Delete("/{id}/pg-roles/{role}", h.DropRole)
		dev.Post("/{id}/redis/flush", h.FlushRedis)
		dev.Put("/{id}/env", h.SetEnv)
		dev.Delete("/{id}/env/{key}", h.DeleteEnv)
		dev.Post("/{id}/env/{key}/reveal", h.RevealEnv)
		dev.Put("/{id}/dependencies", h.SetDependencies)
	})

	return r
}
