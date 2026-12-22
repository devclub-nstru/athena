package middleware

import (
	"net/http"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/application"
	"github.com/devclub-nstru/athena/internal/config"
	"github.com/devclub-nstru/athena/internal/response"
)

// RequireAuthConfigured rejects requests with 503 when AUTH_PRIVATE_KEY_PATH is
// not configured so the frontend can surface the disabled state clearly.
func RequireAuthConfigured(app *application.App) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if mode := app.Config.AuthMode(); mode == config.AuthModeDisabled {
				response.Error(w, apperror.AuthDisabled(string(mode)))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
