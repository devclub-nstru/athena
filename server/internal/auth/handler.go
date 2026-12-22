package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/response"
	"github.com/go-chi/chi/v5"
)

const (
	sessionCookieName      = "athena_session"
	deviceCookieName       = "athena_device_id"
	kaelRefreshCookieName  = "kael_refresh"
	kaelIDTokenCookieName  = "kael_id_token"
	kaelStateCookieName    = "kael_state"
	kaelNonceCookieName    = "kael_nonce"
	kaelVerifierCookieName = "kael_verifier"
	pkceCookieTTL          = 10 * time.Minute
	deviceCookieTTL        = 365 * 24 * time.Hour
	maxBackupKeyUploadSize = 64 << 10 // 64 KiB
)

// Handler exposes HTTP endpoints for authentication and backup key management.
type Handler struct {
	svc *Service
}

// NewHandler constructs an auth HTTP Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// KaelLogin starts the OIDC Authorization Code + PKCE S256 flow.
func (h *Handler) KaelLogin(w http.ResponseWriter, r *http.Request) {
	pkce, authorizeURL, err := h.svc.StartKaelLogin()
	if err != nil {
		response.Error(w, err)
		return
	}

	h.setCookie(w, kaelStateCookieName, pkce.State, "/", pkceCookieTTL)
	h.setCookie(w, kaelNonceCookieName, pkce.Nonce, "/", pkceCookieTTL)
	h.setCookie(w, kaelVerifierCookieName, pkce.Verifier, "/", pkceCookieTTL)

	http.Redirect(w, r, authorizeURL, http.StatusFound)
}

// KaelCallback completes the Kael OIDC login callback.
// When FRONTEND_URL is configured, redirects to the frontend on success or
// FRONTEND_URL/login?error=... on failure; otherwise returns JSON.
func (h *Handler) KaelCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	expectedState := readCookie(r, kaelStateCookieName)
	expectedNonce := readCookie(r, kaelNonceCookieName)
	verifier := readCookie(r, kaelVerifierCookieName)

	h.clearCookie(w, kaelStateCookieName, "/")
	h.clearCookie(w, kaelNonceCookieName, "/")
	h.clearCookie(w, kaelVerifierCookieName, "/")

	if errCode := q.Get("error"); errCode != "" {
		desc := q.Get("error_description")
		if desc == "" {
			desc = "Kael authorization failed"
		}
		if h.redirectError(w, r, errCode) {
			return
		}
		response.Error(w, apperror.Unauthorized(errCode, desc))
		return
	}

	result, err := h.svc.CompleteKaelCallback(
		r.Context(),
		q.Get("code"),
		q.Get("state"),
		expectedState,
		verifier,
		expectedNonce,
		requestMeta(r),
	)
	if err != nil {
		if h.redirectError(w, r, "auth_failed") {
			return
		}
		response.Error(w, err)
		return
	}

	h.setAuthCookies(w, result)
	if front := h.svc.FrontendURL(); front != "" {
		http.Redirect(w, r, front+"/", http.StatusFound)
		return
	}
	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) redirectError(w http.ResponseWriter, r *http.Request, code string) bool {
	front := h.svc.FrontendURL()
	if front == "" {
		return false
	}
	target := front + "/login?error=" + url.QueryEscape(code)
	http.Redirect(w, r, target, http.StatusFound)
	return true
}

// BackupKeyLogin authenticates using a signed ATHENA BACKUP KEY PEM provided
// either as JSON {"key": "..."} or as a multipart file upload named "key".
func (h *Handler) BackupKeyLogin(w http.ResponseWriter, r *http.Request) {
	pemContent, err := readBackupKeyInput(r)
	if err != nil {
		response.Error(w, err)
		return
	}

	result, err := h.svc.LoginWithBackupKey(r.Context(), pemContent, requestMeta(r))
	if err != nil {
		response.Error(w, err)
		return
	}

	h.setAuthCookies(w, result)
	response.JSON(w, http.StatusOK, result)
}

// Refresh rotates a Kael session's single-use refresh token.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	resp, newRefresh, err := h.svc.RefreshSession(
		r.Context(),
		readCookie(r, sessionCookieName),
		readCookie(r, deviceCookieName),
		readCookie(r, kaelRefreshCookieName),
	)
	if err != nil {
		clearAuthCookies(w, h.svc.IsProduction())
		response.Error(w, err)
		return
	}

	if newRefresh != "" {
		h.setCookie(w, kaelRefreshCookieName, newRefresh, "/api/auth", kaelSessionTTL)
	}
	response.JSON(w, http.StatusOK, resp)
}

// Logout revokes the active session and clears auth cookies.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.Logout(
		r.Context(),
		readCookie(r, sessionCookieName),
		readCookie(r, kaelIDTokenCookieName),
	)
	if err != nil {
		response.Error(w, err)
		return
	}

	h.clearCookie(w, sessionCookieName, "/")
	h.clearCookie(w, kaelRefreshCookieName, "/api/auth")
	h.clearCookie(w, kaelIDTokenCookieName, "/api/auth")
	response.JSON(w, http.StatusOK, resp)
}

// BackchannelLogout handles Kael's back-channel logout webhook.
func (h *Handler) BackchannelLogout(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		response.Error(w, apperror.BadRequest("invalid_form", "failed to parse form body"))
		return
	}
	if err := h.svc.HandleBackchannelLogout(r.Context(), r.PostForm.Get("logout_token")); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, MessageResponse{Message: "ok"})
}

// Me returns the currently authenticated user and session metadata.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	ac, ok := FromContext(r.Context())
	if !ok {
		response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
		return
	}
	response.JSON(w, http.StatusOK, MeResponse{
		User:      ac.User,
		SessionID: ac.Session.ID,
		Method:    ac.Session.AuthMethod,
		ExpiresAt: ac.Session.ExpiresAt,
	})
}

// ListKeys lists all backup keys owned by the authenticated user.
func (h *Handler) ListKeys(w http.ResponseWriter, r *http.Request) {
	ac, ok := FromContext(r.Context())
	if !ok {
		response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
		return
	}
	keys, err := h.svc.ListBackupKeys(r.Context(), ac.User.ID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, BackupKeyListResponse{Keys: keys})
}

// CreateKey issues a new signed backup PEM key for the authenticated user.
func (h *Handler) CreateKey(w http.ResponseWriter, r *http.Request) {
	ac, ok := FromContext(r.Context())
	if !ok {
		response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
		return
	}

	var req CreateBackupKeyRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, apperror.BadRequest("invalid_json", "invalid request body"))
		return
	}

	resp, err := h.svc.IssueBackupKey(r.Context(), ac.User.ID, req)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, resp)
}

// RevokeKey revokes one of the authenticated user's backup keys by ID.
func (h *Handler) RevokeKey(w http.ResponseWriter, r *http.Request) {
	ac, ok := FromContext(r.Context())
	if !ok {
		response.Error(w, apperror.Unauthorized("unauthenticated", "authentication required"))
		return
	}
	if err := h.svc.RevokeBackupKey(r.Context(), chi.URLParam(r, "id"), ac.User.ID); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, MessageResponse{Message: "backup key revoked"})
}

func (h *Handler) setAuthCookies(w http.ResponseWriter, result *AuthResult) {
	ttl := time.Until(result.ExpiresAt)
	if ttl < 0 {
		ttl = 0
	}
	h.setCookie(w, sessionCookieName, result.SessionToken, "/", ttl)
	if result.DeviceID != "" {
		h.setCookie(w, deviceCookieName, result.DeviceID, "/", deviceCookieTTL)
	}
	if result.RefreshToken != "" {
		h.setCookie(w, kaelRefreshCookieName, result.RefreshToken, "/api/auth", ttl)
	}
	if result.IDToken != "" {
		h.setCookie(w, kaelIDTokenCookieName, result.IDToken, "/api/auth", ttl)
	}
}

func clearAuthCookies(w http.ResponseWriter, secure bool) {
	for _, c := range []struct{ name, path string }{
		{sessionCookieName, "/"},
		{deviceCookieName, "/"},
		{kaelRefreshCookieName, "/api/auth"},
		{kaelIDTokenCookieName, "/api/auth"},
	} {
		http.SetCookie(w, &http.Cookie{
			Name:     c.name,
			Value:    "",
			Path:     c.path,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   -1,
		})
	}
}

func (h *Handler) setCookie(w http.ResponseWriter, name, value, path string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		HttpOnly: true,
		Secure:   h.svc.IsProduction(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(maxAge.Seconds()),
	})
}

func (h *Handler) clearCookie(w http.ResponseWriter, name, path string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     path,
		HttpOnly: true,
		Secure:   h.svc.IsProduction(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func readCookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func requestMeta(r *http.Request) RequestMetadata {
	return RequestMetadata{
		IPAddress: r.RemoteAddr,
		UserAgent: r.UserAgent(),
		DeviceID:  readCookie(r, deviceCookieName),
	}
}

func readBackupKeyInput(r *http.Request) (string, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxBackupKeyUploadSize); err != nil {
			return "", apperror.BadRequest("invalid_multipart", "failed to parse multipart upload")
		}
		file, _, err := r.FormFile("key")
		if err != nil {
			return "", apperror.BadRequest("missing_key_file", "multipart field 'key' is required")
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxBackupKeyUploadSize))
		if err != nil {
			return "", apperror.BadRequest("unreadable_key_file", "failed to read uploaded key file")
		}
		return string(data), nil
	}

	var req BackupKeyLoginRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBackupKeyUploadSize)).Decode(&req); err != nil {
		return "", apperror.BadRequest("invalid_json", "invalid request body")
	}
	if strings.TrimSpace(req.Key) == "" {
		return "", apperror.BadRequest("missing_key", "key PEM content is required")
	}
	return req.Key, nil
}
