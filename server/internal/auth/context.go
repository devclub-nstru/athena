package auth

import (
	"context"
	"net/http"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/response"
)

type authContextKey struct{}

// WithAuthContext stores the authenticated user/session on ctx.
func WithAuthContext(ctx context.Context, ac *AuthContext) context.Context {
	return context.WithValue(ctx, authContextKey{}, ac)
}

// FromContext extracts the authenticated user/session from ctx.
func FromContext(ctx context.Context) (*AuthContext, bool) {
	ac, ok := ctx.Value(authContextKey{}).(*AuthContext)
	return ac, ok && ac != nil
}

// RequireAuth verifies the athena_session cookie and attaches AuthContext to
// the request context.
func RequireAuth(svc *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(sessionCookieName)
			if err != nil || cookie.Value == "" {
				response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
				return
			}
			ac, err := svc.AuthenticateSession(r.Context(), cookie.Value)
			if err != nil {
				response.Error(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithAuthContext(r.Context(), ac)))
		})
	}
}
