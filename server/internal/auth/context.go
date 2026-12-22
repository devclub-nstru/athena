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

// UserIDFromRequest extracts the authenticated user's ID, or "" if absent.
func UserIDFromRequest(r *http.Request) string {
	ac, ok := FromContext(r.Context())
	if !ok {
		return ""
	}
	return ac.User.ID
}

// RequireAuth verifies the athena_session and athena_device_id cookies,
// enforces device binding (revoking the session and clearing cookies on
// mismatch), and attaches AuthContext to the request context.
func RequireAuth(svc *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sessCookie, err := r.Cookie(sessionCookieName)
			if err != nil || sessCookie.Value == "" {
				response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
				return
			}
			deviceID := readCookie(r, deviceCookieName)
			ac, err := svc.AuthenticateSession(r.Context(), sessCookie.Value, deviceID)
			if err != nil {
				clearAuthCookies(w, svc.IsProduction())
				response.Error(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithAuthContext(r.Context(), ac)))
		})
	}
}

// RequireRole ensures the authenticated user holds one of the allowed roles.
func RequireRole(allowed ...Role) func(http.Handler) http.Handler {
	roleSet := make(map[Role]struct{}, len(allowed))
	for _, r := range allowed {
		roleSet[r] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ac, ok := FromContext(r.Context())
			if !ok {
				response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
				return
			}
			if _, ok := roleSet[ac.User.Role]; !ok {
				response.Error(w, apperror.Forbidden("insufficient_role", "you do not have permission to perform this action"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
