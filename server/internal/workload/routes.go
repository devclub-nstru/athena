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

// MountWorkloadRoutes attaches core workload endpoints onto a router mounted at /api/workloads.
func MountWorkloadRoutes(r chi.Router, svc *Service) {
	h := NewHandler(svc)

	r.Get("/", h.ListWorkloads)
	r.Get("/{id}", h.GetWorkload)
	r.Get("/{id}/instances", h.ListInstances)
	r.Get("/{id}/logs", h.GetLogs)
	r.Get("/{id}/logs/stream", h.StreamLogs)
	r.Get("/{id}/graph", h.GetGraph)

	r.Group(func(dev chi.Router) {
		dev.Use(auth.RequireRole(auth.RoleDeveloper, auth.RoleAdmin))
		dev.Post("/", h.CreateWorkload)
		dev.Patch("/{id}", h.UpdateWorkload)
		dev.Delete("/{id}", h.DeleteWorkload)
		dev.Post("/{id}/scale", h.ScaleWorkload)
		dev.Post("/{id}/recreate", h.RecreateWorkload)
		dev.Put("/{id}/env", h.SetEnv)
		dev.Delete("/{id}/env/{key}", h.DeleteEnv)
		dev.Post("/{id}/env/{key}/reveal", h.RevealEnv)
		dev.Put("/{id}/dependencies", h.SetDependencies)
	})
}

// WorkloadRoutes constructs a standalone chi router for core workload endpoints.
func WorkloadRoutes(svc *Service) chi.Router {
	r := chi.NewRouter()
	MountWorkloadRoutes(r, svc)
	return r
}
