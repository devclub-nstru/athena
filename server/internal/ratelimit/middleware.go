package ratelimit

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/response"
)

// Unauthenticated enforces a per-IP token bucket limit.
func Unauthenticated(limiter *Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if limiter == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := "ip:" + clientIP(r)
			enforce(w, r, next, limiter, key)
		})
	}
}

// Authenticated enforces a composite ip + userID token bucket limit.
// Falls back to IP-only if userIDFn returns an empty string.
func Authenticated(limiter *Limiter, userIDFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if limiter == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r)
			var uid string
			if userIDFn != nil {
				uid = strings.TrimSpace(userIDFn(r))
			}
			key := "ip:" + ip
			if uid != "" {
				key = "auth:" + ip + "|" + uid
			}
			enforce(w, r, next, limiter, key)
		})
	}
}

func enforce(w http.ResponseWriter, r *http.Request, next http.Handler, limiter *Limiter, key string) {
	allowed, retryAfter, remaining := limiter.Allow(key)
	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limiter.Limit()))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))

	if !allowed {
		secs := int(math.Ceil(retryAfter.Seconds()))
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		response.Error(w, apperror.TooManyRequests("rate_limited", "rate limit exceeded; please retry shortly"))
		return
	}

	next.ServeHTTP(w, r)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
