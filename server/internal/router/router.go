package router

import (
	"net/http"

	"github.com/devclub-nstru/athena/internal/application"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/health"
	appmiddleware "github.com/devclub-nstru/athena/internal/middleware"
	"github.com/devclub-nstru/athena/internal/ratelimit"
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
	r.Use(middleware.Timeout(app.Config.HTTP.RequestTimeout))

	// Always expose /health so the frontend and probes can inspect DB and auth state.
	r.With(ratelimit.Unauthenticated(app.UnauthLimiter)).Get("/health", health.Handler(app))

	// Gate all application routes behind auth configuration.
	r.Group(func(protected chi.Router) {
		protected.Use(appmiddleware.RequireAuthConfigured(app))
		if app.Auth != nil {
			protected.Mount("/api/auth", auth.Routes(app.Auth, app.UnauthLimiter, app.AuthLimiter))

			if app.Audit != nil {
				auditHandler := audit.NewHandler(app.Audit)
				protected.Group(func(admin chi.Router) {
					admin.Use(auth.RequireAuth(app.Auth))
					admin.Use(ratelimit.Authenticated(app.AuthLimiter, auth.UserIDFromRequest))
					admin.Use(auth.RequireRole(auth.RoleAdmin))
					admin.Get("/api/audit/logs", auditHandler.List)
				})
			}
		} else {
			// When auth is disabled, match /api/auth/* and /api/audit/* so the middleware rejects with 503.
			protected.With(ratelimit.Unauthenticated(app.UnauthLimiter)).
				HandleFunc("/api/auth/*", func(_ http.ResponseWriter, _ *http.Request) {})
			protected.With(ratelimit.Unauthenticated(app.UnauthLimiter)).
				HandleFunc("/api/audit/*", func(_ http.ResponseWriter, _ *http.Request) {})
		}
	})

	return r
}
