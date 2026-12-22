package router

import (
	"net/http"
	"strings"

	"github.com/devclub-nstru/athena/internal/application"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/health"
	"github.com/devclub-nstru/athena/internal/infraops"
	"github.com/devclub-nstru/athena/internal/infraspec"
	appmiddleware "github.com/devclub-nstru/athena/internal/middleware"
	"github.com/devclub-nstru/athena/internal/ratelimit"
	"github.com/devclub-nstru/athena/internal/telemetry"
	"github.com/devclub-nstru/athena/internal/workload"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// New constructs the root chi router and attaches middleware and routes.
func New(app *application.App) *chi.Mux {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Skip the global request timeout on SSE log streams so they stay open indefinitely.
	timeoutMW := middleware.Timeout(app.Config.HTTP.RequestTimeout)
	r.Use(func(next http.Handler) http.Handler {
		timed := timeoutMW(next)
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if strings.HasSuffix(req.URL.Path, "/logs/stream") {
				next.ServeHTTP(w, req)
				return
			}
			timed.ServeHTTP(w, req)
		})
	})

	// Always expose /health so the frontend and probes can inspect DB, Docker, and auth state.
	r.With(ratelimit.Unauthenticated(app.UnauthLimiter)).Get("/health", health.Handler(app))

	// Gate all application routes behind auth configuration.
	r.Group(func(protected chi.Router) {
		protected.Use(appmiddleware.RequireAuthConfigured(app))
		if app.Auth != nil {
			protected.Mount("/api/auth", auth.Routes(app.Auth, app.UnauthLimiter, app.AuthLimiter))

			// Authenticated API routes (composite ip|userID rate limit).
			protected.Group(func(authed chi.Router) {
				authed.Use(auth.RequireAuth(app.Auth))
				authed.Use(ratelimit.Authenticated(app.AuthLimiter, auth.UserIDFromRequest))

				if app.Telemetry != nil {
					telHandler := telemetry.NewHandler(app.Telemetry)
					authed.With(auth.RequireRole(auth.RoleDeveloper, auth.RoleAdmin)).
						Get("/api/telemetry/overview", telHandler.Overview)
				}

				if app.DockerHub != nil {
					authed.With(auth.RequireRole(auth.RoleDeveloper, auth.RoleAdmin)).
						Get("/api/dockerhub/search", app.DockerHub.SearchHandler)
					authed.With(auth.RequireRole(auth.RoleDeveloper, auth.RoleAdmin)).
						Get("/api/dockerhub/tags", app.DockerHub.TagsHandler)
				}

				if app.Workloads != nil {
					authed.Get("/api/infra/specs", infraspec.ListHandler)
					authed.Mount("/api/projects", workload.ProjectRoutes(app.Workloads))
					authed.Route("/api/workloads", func(wr chi.Router) {
						workload.MountWorkloadRoutes(wr, app.Workloads)
						infraops.MountRoutes(wr, app.InfraOps)
					})
				}

				if app.Audit != nil {
					auditHandler := audit.NewHandler(app.Audit)
					authed.Get("/api/audit/logs", auditHandler.List(func(r *http.Request) (string, bool) {
						ac, ok := auth.FromContext(r.Context())
						if !ok {
							return "", true
						}
						selfOnly := ac.User.Role != auth.RoleDeveloper && ac.User.Role != auth.RoleAdmin
						return ac.User.ID, selfOnly
					}))
				}
			})
		} else {
			// When auth is disabled, match API prefixes so the middleware rejects with 503.
			rl := ratelimit.Unauthenticated(app.UnauthLimiter)
			noop := func(_ http.ResponseWriter, _ *http.Request) {}
			protected.With(rl).HandleFunc("/api/auth/*", noop)
			protected.With(rl).HandleFunc("/api/audit/*", noop)
			protected.With(rl).HandleFunc("/api/telemetry/*", noop)
			protected.With(rl).HandleFunc("/api/dockerhub/*", noop)
			protected.With(rl).HandleFunc("/api/infra/*", noop)
			protected.With(rl).HandleFunc("/api/projects/*", noop)
			protected.With(rl).HandleFunc("/api/workloads/*", noop)
		}
	})

	return r
}
