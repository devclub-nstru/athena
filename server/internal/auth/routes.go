package auth

import (
	"github.com/devclub-nstru/athena/internal/ratelimit"
	"github.com/go-chi/chi/v5"
)

// Routes builds the chi router for /api/auth endpoints with strict token bucket
// rate limits on both public (per-IP) and authenticated (ip+userID) routes.
func Routes(svc *Service, unauthLimiter, authLimiter *ratelimit.Limiter) chi.Router {
	h := NewHandler(svc)
	r := chi.NewRouter()

	// Public auth flows (500/sec per IP by default)
	r.Group(func(pub chi.Router) {
		pub.Use(ratelimit.Unauthenticated(unauthLimiter))
		pub.Post("/key/login", h.BackupKeyLogin)
		pub.Get("/kael/login", h.KaelLogin)
		pub.Get("/callback", h.KaelCallback)
		pub.Post("/kael/backchannel-logout", h.BackchannelLogout)
		pub.Post("/refresh", h.Refresh)
		pub.Post("/logout", h.Logout)
	})

	// Authenticated endpoints (100/sec per composite ip|userID by default)
	r.Group(func(authed chi.Router) {
		authed.Use(RequireAuth(svc))
		authed.Use(ratelimit.Authenticated(authLimiter, UserIDFromRequest))
		authed.Get("/me", h.Me)

		// Active session / device management
		authed.Get("/sessions", h.ListSessions)
		authed.Delete("/sessions/{id}", h.RevokeMySession)
		authed.Post("/sessions/revoke-all", h.RevokeAllMySessions)

		// Backup key management
		authed.Get("/keys", h.ListKeys)
		authed.Post("/keys", h.CreateKey)
		authed.Delete("/keys/{id}", h.RevokeKey)

		// Admin-only user, role, and session management
		authed.Route("/admin", func(admin chi.Router) {
			admin.Use(RequireRole(RoleAdmin))
			admin.Get("/users", h.ListUsers)
			admin.Patch("/users/{id}/role", h.UpdateUserRole)
			admin.Patch("/users/{id}/status", h.UpdateUserStatus)
			admin.Get("/users/{id}/sessions", h.AdminListUserSessions)
			admin.Delete("/users/{id}/sessions/{sessionID}", h.AdminRevokeUserSession)
			admin.Post("/users/{id}/sessions/revoke-all", h.AdminRevokeAllUserSessions)
		})
	})

	return r
}
