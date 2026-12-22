package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/config"
)

const (
	backupKeySessionTTL        = 24 * time.Hour
	kaelSessionTTL             = 30 * 24 * time.Hour
	MaxActiveBackupKeysPerUser = 2
)

// Service orchestrates Kael OIDC authentication, backup PEM key authentication,
// session lifecycle, and backup key management.
type Service struct {
	cfg    *config.Config
	repo   Repository
	signer *KeySigner
	kael   *KaelClient
	audit  *audit.Service
	cache  *sessionCache
	logger *slog.Logger
}

// NewService constructs an auth Service. Returns nil-safe Kael client only when
// Kael is fully configured.
func NewService(cfg *config.Config, repo Repository, signer *KeySigner, logger *slog.Logger) *Service {
	var kael *KaelClient
	if cfg.AllowsKaelAuth() {
		kael = NewKaelClient(cfg.Kael)
	}
	return &Service{
		cfg:    cfg,
		repo:   repo,
		signer: signer,
		kael:   kael,
		cache:  newSessionCache(),
		logger: logger,
	}
}

// SetAuditor attaches the audit service used to record typed security events.
func (s *Service) SetAuditor(a *audit.Service) {
	s.audit = a
}

// FrontendURL returns the configured frontend origin URL (or "" if unset).
func (s *Service) FrontendURL() string {
	return s.cfg.FrontendURL
}

func (s *Service) recordAudit(ctx context.Context, e audit.Event) {
	if s.audit == nil {
		return
	}
	s.audit.Record(ctx, e)
}

// IsProduction reports whether the server runs in production mode.
func (s *Service) IsProduction() bool {
	return s.cfg.Env == "production"
}

// StartKaelLogin generates PKCE S256 parameters and the Kael authorization URL.
func (s *Service) StartKaelLogin() (*PKCEParams, string, error) {
	if s.kael == nil {
		return nil, "", apperror.ServiceUnavailable("kael_not_configured", "Kael OIDC authentication is not configured")
	}
	pkce, err := GeneratePKCE()
	if err != nil {
		return nil, "", apperror.Internal("failed to generate PKCE parameters")
	}
	return pkce, s.kael.AuthorizeURL(pkce), nil
}

// CompleteKaelCallback validates the OIDC callback, upserts the user keyed by
// Kael sub, and creates an authenticated Athena session.
func (s *Service) CompleteKaelCallback(
	ctx context.Context,
	code, state, expectedState, verifier, expectedNonce string,
	meta RequestMetadata,
) (*AuthResult, error) {
	if s.kael == nil {
		return nil, apperror.ServiceUnavailable("kael_not_configured", "Kael OIDC authentication is not configured")
	}
	if code == "" || state == "" || expectedState == "" || subtle.ConstantTimeCompare([]byte(state), []byte(expectedState)) != 1 {
		return nil, apperror.BadRequest("invalid_state", "invalid or missing OAuth state")
	}
	if verifier == "" || expectedNonce == "" {
		return nil, apperror.BadRequest("missing_pkce_state", "missing PKCE verifier or nonce cookie")
	}

	tokens, err := s.kael.ExchangeCode(ctx, code, verifier)
	if err != nil {
		s.logger.Warn("kael code exchange failed", "error", err)
		return nil, apperror.Unauthorized("kael_exchange_failed", "failed to exchange authorization code with Kael")
	}

	claims, err := s.kael.VerifyIDToken(ctx, tokens.IDToken, expectedNonce)
	if err != nil {
		s.logger.Warn("kael id_token verification failed", "error", err)
		return nil, apperror.Unauthorized("invalid_id_token", "invalid Kael ID token")
	}

	user, err := s.upsertKaelUser(ctx, claims)
	if err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, apperror.Forbidden("user_disabled", "this user account has been disabled")
	}

	var kaelSID *string
	if claims.SessionID != "" {
		sid := claims.SessionID
		kaelSID = &sid
	}
	var refreshHash *string
	if tokens.RefreshToken != "" {
		h := hashToken(tokens.RefreshToken)
		refreshHash = &h
	}

	result, err := s.createSession(ctx, user, MethodKael, kaelSID, refreshHash, kaelSessionTTL, meta)
	if err != nil {
		return nil, err
	}
	result.RefreshToken = tokens.RefreshToken
	result.IDToken = tokens.IDToken
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionLoginKael,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    user.ID,
		ActorRole:  string(user.Role),
		TargetType: audit.TargetSession,
		TargetID:   result.SessionID,
		SessionID:  result.SessionID,
		DeviceID:   result.DeviceID,
		IPAddress:  meta.IPAddress,
		UserAgent:  meta.UserAgent,
	})
	return result, nil
}

// LoginWithBackupKey verifies a signed ATHENA BACKUP KEY PEM against Athena's
// private key and the backup_keys table, then starts an Athena session.
func (s *Service) LoginWithBackupKey(ctx context.Context, pemContent string, meta RequestMetadata) (*AuthResult, error) {
	if !s.cfg.AllowsBackupKeyAuth() {
		return nil, apperror.AuthDisabled(string(s.cfg.AuthMode()))
	}

	payload, fingerprint, err := s.signer.VerifyBackupKey(pemContent)
	if err != nil {
		s.recordAudit(ctx, audit.Event{
			Action:    audit.ActionLoginBackupKey,
			Outcome:   audit.OutcomeFailure,
			DeviceID:  meta.DeviceID,
			IPAddress: meta.IPAddress,
			UserAgent: meta.UserAgent,
			Reason:    err.Error(),
		})
		return nil, apperror.Unauthorized("invalid_backup_key", err.Error())
	}

	record, err := s.repo.FindActiveBackupKeyByKeyID(ctx, payload.KeyID)
	if errors.Is(err, ErrNotFound) {
		s.recordAudit(ctx, audit.Event{
			Action:     audit.ActionLoginBackupKey,
			Outcome:    audit.OutcomeDenied,
			TargetType: audit.TargetBackupKey,
			TargetID:   payload.KeyID,
			DeviceID:   meta.DeviceID,
			IPAddress:  meta.IPAddress,
			UserAgent:  meta.UserAgent,
			Reason:     "backup_key_revoked_or_expired",
		})
		return nil, apperror.Unauthorized("backup_key_revoked", "backup key is invalid, expired, or revoked")
	}
	if err != nil {
		s.logger.Error("lookup backup key failed", "error", err)
		return nil, apperror.Internal("failed to verify backup key")
	}

	if subtle.ConstantTimeCompare([]byte(record.Fingerprint), []byte(fingerprint)) != 1 || record.UserID != payload.UserID {
		return nil, apperror.Unauthorized("invalid_backup_key", "backup key fingerprint mismatch")
	}

	user, err := s.repo.FindUserByID(ctx, record.UserID)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.Unauthorized("user_not_found", "user associated with backup key not found")
	}
	if err != nil {
		s.logger.Error("lookup backup key user failed", "error", err)
		return nil, apperror.Internal("failed to load user")
	}
	if !user.IsActive {
		return nil, apperror.Forbidden("user_disabled", "this user account has been disabled")
	}

	_ = s.repo.TouchBackupKey(ctx, record.ID)
	result, err := s.createSession(ctx, user, MethodBackupKey, nil, nil, backupKeySessionTTL, meta)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionLoginBackupKey,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    user.ID,
		ActorRole:  string(user.Role),
		TargetType: audit.TargetSession,
		TargetID:   result.SessionID,
		SessionID:  result.SessionID,
		DeviceID:   result.DeviceID,
		IPAddress:  meta.IPAddress,
		UserAgent:  meta.UserAgent,
		Metadata:   map[string]any{"key_id": record.KeyID},
	})
	return result, nil
}

// AuthenticateSession verifies the signed session cookie token, confirms the
// session row is still active in PostgreSQL, and strictly enforces that the
// athena_device_id cookie matches both the JWT claim and the DB session row.
// On any device mismatch, the session is immediately revoked in PostgreSQL.
func (s *Service) AuthenticateSession(ctx context.Context, rawToken, cookieDeviceID string) (*AuthContext, error) {
	if rawToken == "" {
		return nil, apperror.Unauthorized("unauthenticated", "authentication required")
	}

	claims, err := s.signer.VerifySessionToken(rawToken)
	if err != nil {
		return nil, apperror.Unauthorized("invalid_session", "invalid or expired session")
	}

	// Fast path: check in-memory session cache (explicitly invalidated on revoke/logout/role change).
	if cached, ok := s.cache.get(claims.SessionID); ok {
		if err := s.validateSessionBinding(ctx, &cached.Session, claims, cookieDeviceID); err != nil {
			return nil, err
		}
		if !cached.User.IsActive {
			return nil, apperror.Forbidden("user_disabled", "this user account has been disabled")
		}
		s.touchSessionAsync(cached.Session.ID)
		return cached, nil
	}

	sess, err := s.repo.FindActiveSessionByID(ctx, claims.SessionID)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.Unauthorized("session_revoked", "session has expired or been revoked")
	}
	if err != nil {
		s.logger.Error("lookup active session failed", "error", err)
		return nil, apperror.Internal("failed to load session")
	}
	if err := s.validateSessionBinding(ctx, sess, claims, cookieDeviceID); err != nil {
		return nil, err
	}

	user, err := s.repo.FindUserByID(ctx, sess.UserID)
	if errors.Is(err, ErrNotFound) {
		return nil, apperror.Unauthorized("unauthenticated", "user not found")
	}
	if err != nil {
		s.logger.Error("lookup session user failed", "error", err)
		return nil, apperror.Internal("failed to load user")
	}
	if !user.IsActive {
		return nil, apperror.Forbidden("user_disabled", "this user account has been disabled")
	}

	ac := AuthContext{User: *user, Session: *sess}
	s.cache.set(sess.ID, ac)
	s.touchSessionAsync(sess.ID)
	return &ac, nil
}

func (s *Service) validateSessionBinding(ctx context.Context, sess *Session, claims *SessionClaims, cookieDeviceID string) error {
	if sess.UserID != claims.UserID {
		s.cache.delete(sess.ID)
		_ = s.repo.RevokeSession(ctx, sess.ID)
		return apperror.Unauthorized("invalid_session", "session owner mismatch")
	}

	// Strict device binding: cookie, signed JWT claim, and DB column must all match.
	cookieDeviceID = strings.TrimSpace(cookieDeviceID)
	dbDeviceID := ""
	if sess.DeviceID != nil {
		dbDeviceID = *sess.DeviceID
	}
	if cookieDeviceID == "" ||
		claims.DeviceID == "" ||
		subtle.ConstantTimeCompare([]byte(cookieDeviceID), []byte(claims.DeviceID)) != 1 ||
		(dbDeviceID != "" && subtle.ConstantTimeCompare([]byte(cookieDeviceID), []byte(dbDeviceID)) != 1) {
		s.logger.Warn("device id mismatch; revoking session",
			"session_id", sess.ID,
			"user_id", sess.UserID,
		)
		s.cache.delete(sess.ID)
		_ = s.repo.RevokeSession(ctx, sess.ID)
		s.recordAudit(ctx, audit.Event{
			Action:     audit.ActionSessionDeviceMismatch,
			Outcome:    audit.OutcomeDenied,
			ActorID:    sess.UserID,
			TargetType: audit.TargetSession,
			TargetID:   sess.ID,
			SessionID:  sess.ID,
			DeviceID:   cookieDeviceID,
			Reason:     "device_mismatch",
		})
		return apperror.Unauthorized("device_mismatch", "device verification failed; session revoked")
	}
	return nil
}

func (s *Service) touchSessionAsync(sessionID string) {
	if !s.cache.shouldTouch(sessionID) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.repo.TouchSession(ctx, sessionID)
	}()
}

// RefreshSession rotates a Kael session's single-use refresh token.
func (s *Service) RefreshSession(ctx context.Context, rawSessionToken, cookieDeviceID, currentRefreshToken string) (*RefreshResponse, string, error) {
	authCtx, err := s.AuthenticateSession(ctx, rawSessionToken, cookieDeviceID)
	if err != nil {
		return nil, "", err
	}
	if authCtx.Session.AuthMethod != MethodKael {
		return nil, "", apperror.BadRequest("refresh_not_supported", "refresh is only available for Kael sessions")
	}
	if s.kael == nil {
		return nil, "", apperror.ServiceUnavailable("kael_not_configured", "Kael OIDC authentication is not configured")
	}
	if currentRefreshToken == "" {
		return nil, "", apperror.BadRequest("missing_refresh_token", "refresh token is required")
	}
	if authCtx.Session.RefreshTokenHash == nil ||
		subtle.ConstantTimeCompare([]byte(*authCtx.Session.RefreshTokenHash), []byte(hashToken(currentRefreshToken))) != 1 {
		return nil, "", apperror.Unauthorized("invalid_refresh_token", "refresh token does not match active session")
	}

	tokens, err := s.kael.RefreshToken(ctx, currentRefreshToken)
	if err != nil {
		s.logger.Warn("kael refresh failed", "error", err)
		return nil, "", apperror.Unauthorized("refresh_failed", "failed to refresh session with Kael")
	}

	newExpiresAt := time.Now().UTC().Add(kaelSessionTTL)
	if err := s.repo.RotateSessionRefreshToken(ctx, authCtx.Session.ID, hashToken(tokens.RefreshToken), newExpiresAt); err != nil {
		s.logger.Error("rotate session refresh token failed", "error", err)
		return nil, "", apperror.Internal("failed to persist refreshed session")
	}
	s.cache.delete(authCtx.Session.ID)

	return &RefreshResponse{Refreshed: true, ExpiresAt: newExpiresAt}, tokens.RefreshToken, nil
}

// Logout revokes the current session and returns an optional Kael logout URL
// when an id_token_hint is available.
func (s *Service) Logout(ctx context.Context, rawSessionToken, idTokenHint string) (*LogoutResponse, error) {
	resp := &LogoutResponse{LoggedOut: true}
	if rawSessionToken == "" {
		return resp, nil
	}

	claims, err := s.signer.VerifySessionToken(rawSessionToken)
	if err != nil {
		return resp, nil
	}

	sess, err := s.repo.FindActiveSessionByID(ctx, claims.SessionID)
	if err == nil && sess.AuthMethod == MethodKael && s.kael != nil {
		resp.LogoutURL = s.kael.LogoutURL(idTokenHint)
	}

	s.cache.delete(claims.SessionID)
	if err := s.repo.RevokeSession(ctx, claims.SessionID); err != nil {
		s.logger.Error("revoke session failed", "error", err)
		return nil, apperror.Internal("failed to revoke session")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionLogout,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    claims.UserID,
		TargetType: audit.TargetSession,
		TargetID:   claims.SessionID,
		SessionID:  claims.SessionID,
	})
	return resp, nil
}

// HandleBackchannelLogout verifies Kael's logout+jwt and revokes matching sessions.
func (s *Service) HandleBackchannelLogout(ctx context.Context, logoutToken string) error {
	if s.kael == nil {
		return apperror.ServiceUnavailable("kael_not_configured", "Kael OIDC authentication is not configured")
	}
	if logoutToken == "" {
		return apperror.BadRequest("missing_logout_token", "logout_token is required")
	}

	claims, err := s.kael.VerifyLogoutToken(ctx, logoutToken)
	if err != nil {
		s.logger.Warn("invalid backchannel logout token", "error", err)
		return apperror.Unauthorized("invalid_logout_token", "invalid back-channel logout token")
	}

	if claims.SessionID != "" {
		s.cache.deleteByKaelSID(claims.SessionID)
		if err := s.repo.RevokeSessionsByKaelSID(ctx, claims.SessionID); err != nil {
			s.logger.Error("revoke sessions by kael sid failed", "error", err)
			return apperror.Internal("failed to revoke sessions")
		}
		s.recordAudit(ctx, audit.Event{
			Action:     audit.ActionBackchannelLogout,
			Outcome:    audit.OutcomeSuccess,
			TargetType: audit.TargetSession,
			TargetID:   claims.SessionID,
		})
		return nil
	}
	s.cache.deleteByKaelSub(claims.Subject)
	if err := s.repo.RevokeSessionsByKaelSub(ctx, claims.Subject); err != nil {
		s.logger.Error("revoke sessions by kael sub failed", "error", err)
		return apperror.Internal("failed to revoke sessions")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionBackchannelLogout,
		Outcome:    audit.OutcomeSuccess,
		TargetType: audit.TargetUser,
		TargetID:   claims.Subject,
	})
	return nil
}

// IssueBackupKey generates a new signed backup PEM key for the given user.
// Enforces a hard limit of MaxActiveBackupKeysPerUser active keys per user.
func (s *Service) IssueBackupKey(ctx context.Context, userID string, req CreateBackupKeyRequest) (*CreateBackupKeyResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperror.BadRequest("invalid_name", "key name is required")
	}

	activeCount, err := s.repo.CountActiveBackupKeysByUser(ctx, userID)
	if err != nil {
		s.logger.Error("count active backup keys failed", "error", err)
		return nil, apperror.Internal("failed to check backup key limit")
	}
	if activeCount >= MaxActiveBackupKeysPerUser {
		return nil, apperror.Conflict(
			"backup_key_limit_reached",
			"maximum of 2 active backup keys reached; revoke an existing key first",
		)
	}

	var expiresAt *time.Time
	if raw := strings.TrimSpace(req.ExpiresIn); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return nil, apperror.BadRequest("invalid_expires_in", "expires_in must be a positive duration like 720h")
		}
		t := time.Now().UTC().Add(d)
		expiresAt = &t
	}

	keyID, fingerprint, pemStr, err := s.signer.IssueBackupKey(userID, expiresAt)
	if err != nil {
		s.logger.Error("issue backup key failed", "error", err)
		return nil, apperror.Internal("failed to generate backup key")
	}

	record, err := s.repo.CreateBackupKey(ctx, &BackupKey{
		UserID:      userID,
		Name:        name,
		KeyID:       keyID,
		Fingerprint: fingerprint,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		s.logger.Error("persist backup key failed", "error", err)
		return nil, apperror.Internal("failed to save backup key")
	}

	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionBackupKeyIssued,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    userID,
		TargetType: audit.TargetBackupKey,
		TargetID:   record.ID,
		Metadata:   map[string]any{"name": record.Name, "key_id": record.KeyID},
	})
	return &CreateBackupKeyResponse{Key: *record, PEM: pemStr}, nil
}

// ListBackupKeys lists backup keys owned by userID.
func (s *Service) ListBackupKeys(ctx context.Context, userID string) ([]BackupKey, error) {
	keys, err := s.repo.ListBackupKeysByUser(ctx, userID)
	if err != nil {
		s.logger.Error("list backup keys failed", "error", err)
		return nil, apperror.Internal("failed to list backup keys")
	}
	return keys, nil
}

// RevokeBackupKey revokes a backup key owned by userID.
func (s *Service) RevokeBackupKey(ctx context.Context, keyID, userID string) error {
	if strings.TrimSpace(keyID) == "" {
		return apperror.BadRequest("invalid_key_id", "key id is required")
	}
	err := s.repo.RevokeBackupKey(ctx, keyID, userID)
	if errors.Is(err, ErrNotFound) {
		return apperror.NotFound("backup_key_not_found", "backup key not found or already revoked")
	}
	if err != nil {
		s.logger.Error("revoke backup key failed", "error", err)
		return apperror.Internal("failed to revoke backup key")
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionBackupKeyRevoked,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    userID,
		TargetType: audit.TargetBackupKey,
		TargetID:   keyID,
	})
	return nil
}

// BootstrapAdmin creates the initial admin user and issues a signed backup PEM
// key. Refuses to run if an active admin already exists unless force is true.
func (s *Service) BootstrapAdmin(
	ctx context.Context,
	email, name, keyName string,
	expiresAt *time.Time,
	force bool,
) (*User, *CreateBackupKeyResponse, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return nil, nil, apperror.BadRequest("invalid_email", "admin email is required")
	}
	keyName = strings.TrimSpace(keyName)
	if keyName == "" {
		keyName = "bootstrap-admin"
	}

	var (
		user   *User
		record *BackupKey
		pemStr string
	)
	if err := s.repo.WithTx(ctx, func(tx Repository) error {
		adminCount, err := tx.CountActiveAdmins(ctx)
		if err != nil {
			s.logger.Error("count active admins failed", "error", err)
			return apperror.Internal("failed to check existing admins")
		}
		if adminCount > 0 && !force {
			return apperror.Conflict("admin_already_exists", "an active admin already exists; re-run with --force to override")
		}

		if _, err := tx.FindUserByEmail(ctx, email); err == nil {
			return apperror.Conflict("email_already_exists", "a user with this email already exists")
		} else if !errors.Is(err, ErrNotFound) {
			s.logger.Error("lookup bootstrap admin email failed", "error", err)
			return apperror.Internal("failed to check email availability")
		}

		u, err := tx.CreateAdminUser(ctx, email, name)
		if err != nil {
			s.logger.Error("create bootstrap admin failed", "error", err)
			return apperror.Internal("failed to create admin user")
		}

		keyID, fingerprint, pem, err := s.signer.IssueBackupKey(u.ID, expiresAt)
		if err != nil {
			s.logger.Error("issue bootstrap admin key failed", "error", err)
			return apperror.Internal("failed to issue backup key")
		}

		rec, err := tx.CreateBackupKey(ctx, &BackupKey{
			UserID:      u.ID,
			Name:        keyName,
			KeyID:       keyID,
			Fingerprint: fingerprint,
			ExpiresAt:   expiresAt,
		})
		if err != nil {
			s.logger.Error("persist bootstrap admin key failed", "error", err)
			return apperror.Internal("failed to save backup key")
		}

		user = u
		record = rec
		pemStr = pem
		return nil
	}); err != nil {
		return nil, nil, err
	}

	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionAdminBootstrapped,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    user.ID,
		ActorRole:  string(user.Role),
		TargetType: audit.TargetUser,
		TargetID:   user.ID,
		Metadata:   map[string]any{"email": user.Email, "key_id": record.KeyID, "force": force},
	})
	return user, &CreateBackupKeyResponse{Key: *record, PEM: pemStr}, nil
}

// PromoteExistingToAdmin promotes an already-registered user to active admin
// and issues a signed backup PEM key.
func (s *Service) PromoteExistingToAdmin(
	ctx context.Context,
	email, keyName string,
	expiresAt *time.Time,
	force bool,
) (*User, *CreateBackupKeyResponse, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return nil, nil, apperror.BadRequest("invalid_email", "admin email is required")
	}
	keyName = strings.TrimSpace(keyName)
	if keyName == "" {
		keyName = "bootstrap-admin"
	}

	var (
		user   *User
		record *BackupKey
		pemStr string
	)
	if err := s.repo.WithTx(ctx, func(tx Repository) error {
		u, err := tx.FindUserByEmail(ctx, email)
		if errors.Is(err, ErrNotFound) {
			return apperror.NotFound("user_not_found", "user not found")
		}
		if err != nil {
			s.logger.Error("lookup user to promote failed", "error", err)
			return apperror.Internal("failed to load user")
		}

		adminCount, err := tx.CountActiveAdmins(ctx)
		if err != nil {
			s.logger.Error("count active admins failed", "error", err)
			return apperror.Internal("failed to check existing admins")
		}
		if adminCount > 0 && !force {
			return apperror.Conflict("admin_already_exists", "an active admin already exists; re-run with --force to override")
		}

		if u.Role != RoleAdmin {
			u, err = tx.UpdateUserRole(ctx, u.ID, RoleAdmin)
			if err != nil {
				s.logger.Error("promote user to admin failed", "error", err)
				return apperror.Internal("failed to promote user to admin")
			}
		}
		if !u.IsActive {
			u, err = tx.UpdateUserActive(ctx, u.ID, true)
			if err != nil {
				s.logger.Error("activate promoted admin failed", "error", err)
				return apperror.Internal("failed to activate user")
			}
		}

		keyID, fingerprint, pem, err := s.signer.IssueBackupKey(u.ID, expiresAt)
		if err != nil {
			s.logger.Error("issue backup key for promoted admin failed", "error", err)
			return apperror.Internal("failed to issue backup key")
		}
		rec, err := tx.CreateBackupKey(ctx, &BackupKey{
			UserID:      u.ID,
			Name:        keyName,
			KeyID:       keyID,
			Fingerprint: fingerprint,
			ExpiresAt:   expiresAt,
		})
		if err != nil {
			s.logger.Error("persist backup key for promoted admin failed", "error", err)
			return apperror.Internal("failed to save backup key")
		}

		user = u
		record = rec
		pemStr = pem
		return nil
	}); err != nil {
		return nil, nil, err
	}

	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionAdminBootstrapped,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    user.ID,
		ActorRole:  string(user.Role),
		TargetType: audit.TargetUser,
		TargetID:   user.ID,
		Metadata:   map[string]any{"email": user.Email, "key_id": record.KeyID, "promoted_existing": true, "force": force},
	})
	return user, &CreateBackupKeyResponse{Key: *record, PEM: pemStr}, nil
}

// ListUsers returns all users ordered by creation time.
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	users, err := s.repo.ListUsers(ctx)
	if err != nil {
		s.logger.Error("list users failed", "error", err)
		return nil, apperror.Internal("failed to list users")
	}
	return users, nil
}

// UpdateUserRole promotes or demotes a user while protecting the last active admin.
func (s *Service) UpdateUserRole(ctx context.Context, targetUserID string, newRole Role) (*User, error) {
	if !newRole.IsValid() {
		return nil, apperror.BadRequest("invalid_role", "role must be one of: viewer, developer, admin")
	}

	var (
		prevRole Role
		updated  *User
	)
	if err := s.repo.WithTx(ctx, func(tx Repository) error {
		target, err := tx.FindUserByID(ctx, targetUserID)
		if errors.Is(err, ErrNotFound) {
			return apperror.NotFound("user_not_found", "user not found")
		}
		if err != nil {
			s.logger.Error("lookup user for role update failed", "error", err)
			return apperror.Internal("failed to load user")
		}
		prevRole = target.Role

		if target.Role == RoleAdmin && target.IsActive && newRole != RoleAdmin {
			if err := s.ensureNotLastAdmin(ctx, tx); err != nil {
				return err
			}
		}

		u, err := tx.UpdateUserRole(ctx, targetUserID, newRole)
		if err != nil {
			s.logger.Error("update user role failed", "error", err)
			return apperror.Internal("failed to update user role")
		}
		updated = u
		return nil
	}); err != nil {
		return nil, err
	}

	s.cache.deleteByUser(targetUserID)
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionUserRoleChanged,
		Outcome:    audit.OutcomeSuccess,
		TargetType: audit.TargetUser,
		TargetID:   targetUserID,
		Metadata:   map[string]any{"from": string(prevRole), "to": string(newRole)},
	})
	return updated, nil
}

// UpdateUserStatus enables or disables a user while protecting the last active
// admin. Disabling a user revokes all of their active sessions.
func (s *Service) UpdateUserStatus(ctx context.Context, targetUserID string, isActive bool) (*User, error) {
	var (
		prevActive bool
		updated    *User
	)
	if err := s.repo.WithTx(ctx, func(tx Repository) error {
		target, err := tx.FindUserByID(ctx, targetUserID)
		if errors.Is(err, ErrNotFound) {
			return apperror.NotFound("user_not_found", "user not found")
		}
		if err != nil {
			s.logger.Error("lookup user for status update failed", "error", err)
			return apperror.Internal("failed to load user")
		}
		prevActive = target.IsActive

		if target.Role == RoleAdmin && target.IsActive && !isActive {
			if err := s.ensureNotLastAdmin(ctx, tx); err != nil {
				return err
			}
		}

		u, err := tx.UpdateUserActive(ctx, targetUserID, isActive)
		if err != nil {
			s.logger.Error("update user status failed", "error", err)
			return apperror.Internal("failed to update user status")
		}
		if !isActive {
			if err := tx.RevokeSessionsByUserID(ctx, targetUserID); err != nil {
				s.logger.Error("revoke disabled user sessions failed", "error", err)
				return apperror.Internal("failed to revoke user sessions")
			}
		}
		updated = u
		return nil
	}); err != nil {
		return nil, err
	}

	if !isActive {
		s.cache.deleteByUser(targetUserID)
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionUserStatusChanged,
		Outcome:    audit.OutcomeSuccess,
		TargetType: audit.TargetUser,
		TargetID:   targetUserID,
		Metadata:   map[string]any{"from": prevActive, "to": isActive},
	})
	return updated, nil
}

func (s *Service) ensureNotLastAdmin(ctx context.Context, repo Repository) error {
	count, err := repo.CountActiveAdmins(ctx)
	if err != nil {
		s.logger.Error("count active admins failed", "error", err)
		return apperror.Internal("failed to verify admin count")
	}
	if count <= 1 {
		return apperror.Conflict("last_admin_protected", "cannot demote or disable the last active admin")
	}
	return nil
}

// ListUserSessions returns all active sessions for userID, marking currentSessionID.
func (s *Service) ListUserSessions(ctx context.Context, userID, currentSessionID string) ([]SessionResponse, error) {
	sessions, err := s.repo.ListActiveSessionsByUser(ctx, userID)
	if err != nil {
		s.logger.Error("list active sessions failed", "error", err)
		return nil, apperror.Internal("failed to list sessions")
	}
	out := make([]SessionResponse, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, SessionResponse{
			ID:         sess.ID,
			AuthMethod: sess.AuthMethod,
			DeviceID:   sess.DeviceID,
			DeviceName: sess.DeviceName,
			DeviceType: sess.DeviceType,
			Browser:    sess.Browser,
			OS:         sess.OS,
			IPAddress:  sess.IPAddress,
			UserAgent:  sess.UserAgent,
			IsCurrent:  currentSessionID != "" && sess.ID == currentSessionID,
			CreatedAt:  sess.CreatedAt,
			LastUsedAt: sess.LastUsedAt,
			ExpiresAt:  sess.ExpiresAt,
		})
	}
	return out, nil
}

// RevokeUserSession revokes a single active session owned by userID.
func (s *Service) RevokeUserSession(ctx context.Context, sessionID, userID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return apperror.BadRequest("invalid_session_id", "session id is required")
	}
	err := s.repo.RevokeSessionByIDAndUser(ctx, sessionID, userID)
	if errors.Is(err, ErrNotFound) {
		return apperror.NotFound("session_not_found", "session not found or already revoked")
	}
	if err != nil {
		s.logger.Error("revoke user session failed", "error", err)
		return apperror.Internal("failed to revoke session")
	}
	s.cache.delete(sessionID)
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionSessionRevoked,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    userID,
		TargetType: audit.TargetSession,
		TargetID:   sessionID,
		SessionID:  sessionID,
	})
	return nil
}

// RevokeAllUserSessions revokes all active sessions for userID, optionally
// keeping keepSessionID active.
func (s *Service) RevokeAllUserSessions(ctx context.Context, userID, keepSessionID string) (int64, error) {
	count, err := s.repo.RevokeAllSessionsByUser(ctx, userID, keepSessionID)
	if err != nil {
		s.logger.Error("revoke all user sessions failed", "error", err)
		return 0, apperror.Internal("failed to revoke sessions")
	}
	if keepSessionID == "" {
		s.cache.deleteByUser(userID)
	} else {
		if ac, ok := s.cache.get(keepSessionID); ok {
			s.cache.deleteByUser(userID)
			s.cache.set(keepSessionID, *ac)
		} else {
			s.cache.deleteByUser(userID)
		}
	}
	s.recordAudit(ctx, audit.Event{
		Action:     audit.ActionSessionsRevokedAll,
		Outcome:    audit.OutcomeSuccess,
		ActorID:    userID,
		TargetType: audit.TargetUser,
		TargetID:   userID,
		Metadata:   map[string]any{"revoked_count": count, "kept_current": keepSessionID != ""},
	})
	return count, nil
}

// CleanupSessions removes expired and revoked sessions older than retention.
func (s *Service) CleanupSessions(ctx context.Context, retention time.Duration) (int64, error) {
	return s.repo.DeleteExpiredAndRevokedSessions(ctx, retention)
}

func (s *Service) upsertKaelUser(ctx context.Context, claims *KaelIDClaims) (*User, error) {
	// 1. Always match on immutable Kael sub first.
	user, err := s.repo.FindUserByKaelSub(ctx, claims.Subject)
	if err == nil {
		updated, err := s.repo.UpdateKaelUserProfile(ctx, user.ID, claims)
		if err != nil {
			s.logger.Error("update kael user failed", "error", err)
			return nil, apperror.Internal("failed to update user profile")
		}
		return updated, nil
	}
	if !errors.Is(err, ErrNotFound) {
		s.logger.Error("find user by kael sub failed", "error", err)
		return nil, apperror.Internal("failed to lookup user")
	}

	// 2. Auto-link an existing local user ONLY when email_verified is true.
	if claims.Email != "" && claims.EmailVerified {
		existing, err := s.repo.FindUserByEmail(ctx, claims.Email)
		if err == nil {
			if existing.KaelSub != nil && *existing.KaelSub != claims.Subject {
				return nil, apperror.Forbidden("email_conflict", "email is already linked to another Kael account")
			}
			linked, err := s.repo.LinkAndUpdateKaelUser(ctx, existing.ID, claims)
			if err != nil {
				s.logger.Error("link kael user failed", "error", err)
				return nil, apperror.Internal("failed to link user account")
			}
			return linked, nil
		}
		if !errors.Is(err, ErrNotFound) {
			s.logger.Error("find user by email failed", "error", err)
			return nil, apperror.Internal("failed to lookup user by email")
		}
	}

	if claims.Email == "" {
		return nil, apperror.BadRequest("missing_email", "Kael ID token did not include an email claim")
	}

	created, err := s.repo.CreateKaelUser(ctx, claims)
	if err != nil {
		s.logger.Error("create kael user failed", "error", err)
		return nil, apperror.Internal("failed to create user")
	}
	return created, nil
}

func (s *Service) createSession(
	ctx context.Context,
	user *User,
	method AuthMethod,
	kaelSID *string,
	refreshHash *string,
	ttl time.Duration,
	meta RequestMetadata,
) (*AuthResult, error) {
	expiresAt := time.Now().UTC().Add(ttl)

	var ipPtr, uaPtr, deviceIDPtr *string
	if meta.IPAddress != "" {
		ip := meta.IPAddress
		ipPtr = &ip
	}
	if meta.UserAgent != "" {
		ua := meta.UserAgent
		uaPtr = &ua
	}

	deviceID := strings.TrimSpace(meta.DeviceID)
	if deviceID == "" {
		generated, err := newDeviceID()
		if err != nil {
			s.logger.Error("generate device id failed", "error", err)
			return nil, apperror.Internal("failed to generate device identifier")
		}
		deviceID = generated
	}
	deviceIDPtr = &deviceID

	device := ParseUserAgent(meta.UserAgent)

	sess, err := s.repo.CreateSession(ctx, &Session{
		UserID:           user.ID,
		KaelSID:          kaelSID,
		RefreshTokenHash: refreshHash,
		AuthMethod:       method,
		DeviceID:         deviceIDPtr,
		DeviceName:       device.Name,
		DeviceType:       device.Type,
		Browser:          device.Browser,
		OS:               device.OS,
		IPAddress:        ipPtr,
		UserAgent:        uaPtr,
		ExpiresAt:        expiresAt,
	})
	if err != nil {
		s.logger.Error("create session failed", "error", err)
		return nil, apperror.Internal("failed to create session")
	}

	token, err := s.signer.SignSessionToken(sess.ID, user.ID, deviceID, expiresAt)
	if err != nil {
		s.logger.Error("sign session token failed", "error", err)
		return nil, apperror.Internal("failed to sign session token")
	}

	return &AuthResult{
		User:         *user,
		SessionID:    sess.ID,
		AuthMethod:   string(method),
		ExpiresAt:    expiresAt,
		SessionToken: token,
		DeviceID:     deviceID,
	}, nil
}
