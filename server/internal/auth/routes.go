package auth

import "github.com/go-chi/chi/v5"

// Routes builds the chi router for /api/auth endpoints.
func Routes(svc *Service) chi.Router {
	h := NewHandler(svc)
	r := chi.NewRouter()

	// Public auth flows
	r.Post("/key/login", h.BackupKeyLogin)
	r.Get("/kael/login", h.KaelLogin)
	r.Get("/callback", h.KaelCallback)
	r.Post("/kael/backchannel-logout", h.BackchannelLogout)
	r.Post("/refresh", h.Refresh)
	r.Post("/logout", h.Logout)

	// Authenticated endpoints
	r.Group(func(authed chi.Router) {
		authed.Use(RequireAuth(svc))
		authed.Get("/me", h.Me)
		authed.Get("/keys", h.ListKeys)
		authed.Post("/keys", h.CreateKey)
		authed.Delete("/keys/{id}", h.RevokeKey)

		// Admin-only user & role management
		authed.Route("/admin", func(admin chi.Router) {
			admin.Use(RequireRole(RoleAdmin))
			admin.Get("/users", h.ListUsers)
			admin.Patch("/users/{id}/role", h.UpdateUserRole)
			admin.Patch("/users/{id}/status", h.UpdateUserStatus)
		})
	})

	return r
}
