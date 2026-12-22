package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/devclub-nstru/athena/internal/apperror"
	"github.com/devclub-nstru/athena/internal/config"
)

type fakeRepo struct {
	users      map[string]*User
	sessions   map[string]*Session
	backupKeys map[string]*BackupKey
	revokedFor []string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		users:      make(map[string]*User),
		sessions:   make(map[string]*Session),
		backupKeys: make(map[string]*BackupKey),
	}
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(tx Repository) error) error {
	return fn(f)
}

func (f *fakeRepo) FindUserByID(_ context.Context, id string) (*User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (f *fakeRepo) FindUserByKaelSub(_ context.Context, sub string) (*User, error) {
	for _, u := range f.users {
		if u.KaelSub != nil && *u.KaelSub == sub {
			cp := *u
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeRepo) FindUserByEmail(_ context.Context, email string) (*User, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Email, email) {
			cp := *u
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (f *fakeRepo) CreateKaelUser(_ context.Context, _ *KaelIDClaims) (*User, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeRepo) CreateAdminUser(_ context.Context, email, name string) (*User, error) {
	id := "user-" + email
	u := &User{ID: id, Email: email, Name: name, Role: RoleAdmin, IsActive: true}
	f.users[id] = u
	cp := *u
	return &cp, nil
}

func (f *fakeRepo) LinkAndUpdateKaelUser(_ context.Context, _ string, _ *KaelIDClaims) (*User, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeRepo) UpdateKaelUserProfile(_ context.Context, _ string, _ *KaelIDClaims) (*User, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeRepo) CountActiveAdmins(_ context.Context) (int, error) {
	n := 0
	for _, u := range f.users {
		if u.Role == RoleAdmin && u.IsActive {
			n++
		}
	}
	return n, nil
}

func (f *fakeRepo) ListUsers(_ context.Context) ([]User, error) {
	out := make([]User, 0, len(f.users))
	for _, u := range f.users {
		out = append(out, *u)
	}
	return out, nil
}

func (f *fakeRepo) UpdateUserRole(_ context.Context, id string, role Role) (*User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	u.Role = role
	cp := *u
	return &cp, nil
}

func (f *fakeRepo) UpdateUserActive(_ context.Context, id string, isActive bool) (*User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	u.IsActive = isActive
	cp := *u
	return &cp, nil
}

func (f *fakeRepo) CreateSession(_ context.Context, s *Session) (*Session, error) {
	cp := *s
	f.sessions[s.ID] = &cp
	return &cp, nil
}
func (f *fakeRepo) FindActiveSessionByID(_ context.Context, id string) (*Session, error) {
	s, ok := f.sessions[id]
	if !ok || s.RevokedAt != nil || time.Now().UTC().After(s.ExpiresAt) {
		return nil, ErrNotFound
	}
	cp := *s
	return &cp, nil
}
func (f *fakeRepo) ListActiveSessionsByUser(_ context.Context, userID string) ([]Session, error) {
	out := make([]Session, 0)
	now := time.Now().UTC()
	for _, s := range f.sessions {
		if s.UserID == userID && s.RevokedAt == nil && s.ExpiresAt.After(now) {
			out = append(out, *s)
		}
	}
	return out, nil
}
func (f *fakeRepo) RotateSessionRefreshToken(_ context.Context, _, _ string, _ time.Time) error {
	return nil
}
func (f *fakeRepo) RevokeSession(_ context.Context, id string) error {
	if s, ok := f.sessions[id]; ok {
		now := time.Now().UTC()
		s.RevokedAt = &now
	}
	return nil
}
func (f *fakeRepo) RevokeSessionByIDAndUser(_ context.Context, sessionID, userID string) error {
	s, ok := f.sessions[sessionID]
	if !ok || s.UserID != userID || s.RevokedAt != nil {
		return ErrNotFound
	}
	now := time.Now().UTC()
	s.RevokedAt = &now
	return nil
}
func (f *fakeRepo) RevokeAllSessionsByUser(_ context.Context, userID, keepSessionID string) (int64, error) {
	var count int64
	now := time.Now().UTC()
	for _, s := range f.sessions {
		if s.UserID == userID && s.RevokedAt == nil && s.ExpiresAt.After(now) && (keepSessionID == "" || s.ID != keepSessionID) {
			s.RevokedAt = &now
			count++
		}
	}
	return count, nil
}
func (f *fakeRepo) RevokeSessionsByUserID(_ context.Context, userID string) error {
	f.revokedFor = append(f.revokedFor, userID)
	return nil
}
func (f *fakeRepo) RevokeSessionsByKaelSID(_ context.Context, _ string) error { return nil }
func (f *fakeRepo) RevokeSessionsByKaelSub(_ context.Context, _ string) error { return nil }
func (f *fakeRepo) TouchSession(_ context.Context, _ string) error            { return nil }
func (f *fakeRepo) DeleteExpiredAndRevokedSessions(_ context.Context, retention time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-retention)
	var deleted int64
	for id, s := range f.sessions {
		if (s.RevokedAt != nil && s.RevokedAt.Before(cutoff)) || s.ExpiresAt.Before(cutoff) {
			delete(f.sessions, id)
			deleted++
		}
	}
	return deleted, nil
}

func (f *fakeRepo) CreateBackupKey(_ context.Context, k *BackupKey) (*BackupKey, error) {
	k.ID = "bk-" + k.KeyID
	cp := *k
	f.backupKeys[k.ID] = &cp
	return &cp, nil
}
func (f *fakeRepo) CountActiveBackupKeysByUser(_ context.Context, userID string) (int, error) {
	n := 0
	now := time.Now().UTC()
	for _, k := range f.backupKeys {
		if k.UserID == userID && k.RevokedAt == nil && (k.ExpiresAt == nil || k.ExpiresAt.After(now)) {
			n++
		}
	}
	return n, nil
}
func (f *fakeRepo) FindActiveBackupKeyByKeyID(_ context.Context, _ string) (*BackupKey, error) {
	return nil, ErrNotFound
}
func (f *fakeRepo) ListBackupKeysByUser(_ context.Context, _ string) ([]BackupKey, error) {
	return nil, nil
}
func (f *fakeRepo) RevokeBackupKey(_ context.Context, id, userID string) error {
	k, ok := f.backupKeys[id]
	if !ok || k.UserID != userID || k.RevokedAt != nil {
		return ErrNotFound
	}
	now := time.Now().UTC()
	k.RevokedAt = &now
	return nil
}
func (f *fakeRepo) TouchBackupKey(_ context.Context, _ string) error     { return nil }

func newTestService(t *testing.T) (*Service, *fakeRepo) {
	t.Helper()
	repo := newFakeRepo()
	signer := newTestSigner(t)
	cfg := &config.Config{Auth: config.AuthConfig{PrivateKeyPath: "test.pem"}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewService(cfg, repo, signer, logger), repo
}

func TestBootstrapAdminAndLastAdminGuards(t *testing.T) {
	ctx := context.Background()
	svc, repo := newTestService(t)

	// 1. First bootstrap succeeds and issues a valid signed PEM.
	admin1, keyResp, err := svc.BootstrapAdmin(ctx, "admin@example.com", "Admin One", "init", nil, false)
	if err != nil {
		t.Fatalf("BootstrapAdmin() error = %v", err)
	}
	if admin1.Role != RoleAdmin || !admin1.IsActive {
		t.Fatalf("expected active admin, got %+v", admin1)
	}
	if _, _, err := svc.signer.VerifyBackupKey(keyResp.PEM); err != nil {
		t.Fatalf("issued PEM failed verification: %v", err)
	}

	// 2. Second bootstrap without --force is refused with 409.
	if _, _, err := svc.BootstrapAdmin(ctx, "other@example.com", "Other", "init", nil, false); err == nil {
		t.Fatal("expected error when active admin already exists without force")
	} else {
		var appErr *apperror.Error
		if !errors.As(err, &appErr) || appErr.Status != http.StatusConflict {
			t.Fatalf("expected 409 Conflict, got %v", err)
		}
	}

	// 3. Cannot demote or disable the last active admin.
	if _, err := svc.UpdateUserRole(ctx, admin1.ID, RoleDeveloper); err == nil {
		t.Fatal("expected error demoting last active admin")
	}
	if _, err := svc.UpdateUserStatus(ctx, admin1.ID, false); err == nil {
		t.Fatal("expected error disabling last active admin")
	}

	// 4. With --force, a second admin can be created.
	admin2, _, err := svc.BootstrapAdmin(ctx, "admin2@example.com", "Admin Two", "init2", nil, true)
	if err != nil {
		t.Fatalf("BootstrapAdmin(force=true) error = %v", err)
	}

	// 5. Now demoting admin1 succeeds.
	demoted, err := svc.UpdateUserRole(ctx, admin1.ID, RoleDeveloper)
	if err != nil {
		t.Fatalf("UpdateUserRole() error = %v", err)
	}
	if demoted.Role != RoleDeveloper {
		t.Fatalf("expected role developer, got %s", demoted.Role)
	}

	// 6. Disabling admin1 (now developer) succeeds and revokes sessions.
	disabled, err := svc.UpdateUserStatus(ctx, admin1.ID, false)
	if err != nil {
		t.Fatalf("UpdateUserStatus(false) error = %v", err)
	}
	if disabled.IsActive {
		t.Fatal("expected user to be inactive")
	}
	if len(repo.revokedFor) != 1 || repo.revokedFor[0] != admin1.ID {
		t.Fatalf("expected sessions revoked for %s, got %v", admin1.ID, repo.revokedFor)
	}

	// 7. admin2 is now the last active admin and is protected.
	if _, err := svc.UpdateUserRole(ctx, admin2.ID, RoleViewer); err == nil {
		t.Fatal("expected error demoting remaining active admin")
	}
}

func TestSessionManagementAndCleanup(t *testing.T) {
	ctx := context.Background()
	svc, repo := newTestService(t)

	now := time.Now().UTC()
	future := now.Add(time.Hour)
	stale := now.Add(-48 * time.Hour)

	repo.sessions["s1"] = &Session{ID: "s1", UserID: "u1", AuthMethod: MethodBackupKey, ExpiresAt: future}
	repo.sessions["s2"] = &Session{ID: "s2", UserID: "u1", AuthMethod: MethodKael, ExpiresAt: future}
	repo.sessions["s3"] = &Session{ID: "s3", UserID: "u1", AuthMethod: MethodKael, ExpiresAt: stale}

	// List returns only active sessions and marks current.
	list, err := svc.ListUserSessions(ctx, "u1", "s1")
	if err != nil {
		t.Fatalf("ListUserSessions() error = %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 active sessions, got %d", len(list))
	}

	// Revoke all other devices keeps s1 active.
	count, err := svc.RevokeAllUserSessions(ctx, "u1", "s1")
	if err != nil {
		t.Fatalf("RevokeAllUserSessions() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 revoked session, got %d", count)
	}

	// Cleanup prunes the stale expired session s3.
	deleted, err := svc.CleanupSessions(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("CleanupSessions() error = %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 deleted session, got %d", deleted)
	}
}

func TestParseUserAgent(t *testing.T) {
	cases := []struct {
		ua       string
		wantName string
		wantType string
	}{
		{
			ua:       "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			wantName: "Chrome 131 on macOS",
			wantType: "desktop",
		},
		{
			ua:       "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
			wantName: "Safari 18 on iOS",
			wantType: "mobile",
		},
		{
			ua:       "curl/8.7.1",
			wantName: "curl 8",
			wantType: "cli",
		},
		{
			ua:       "",
			wantName: "Unknown Device",
			wantType: "unknown",
		},
	}
	for _, tc := range cases {
		got := ParseUserAgent(tc.ua)
		if got.Name != tc.wantName || got.Type != tc.wantType {
			t.Errorf("ParseUserAgent(%q) = (%q, %q), want (%q, %q)", tc.ua, got.Name, got.Type, tc.wantName, tc.wantType)
		}
	}
}

func TestDeviceMismatchRevokesSession(t *testing.T) {
	ctx := context.Background()
	svc, repo := newTestService(t)

	user, err := repo.CreateAdminUser(ctx, "devcheck@example.com", "Dev Check")
	if err != nil {
		t.Fatalf("CreateAdminUser() error = %v", err)
	}

	devID := "device-abc"
	expires := time.Now().UTC().Add(time.Hour)
	repo.sessions["sess-dev"] = &Session{
		ID:         "sess-dev",
		UserID:     user.ID,
		AuthMethod: MethodBackupKey,
		DeviceID:   &devID,
		ExpiresAt:  expires,
	}

	tok, err := svc.signer.SignSessionToken("sess-dev", user.ID, devID, expires)
	if err != nil {
		t.Fatalf("SignSessionToken() error = %v", err)
	}

	// Matching device cookie succeeds.
	if _, err := svc.AuthenticateSession(ctx, tok, devID); err != nil {
		t.Fatalf("AuthenticateSession(matching) error = %v", err)
	}

	// Mismatched device cookie fails AND revokes the session.
	if _, err := svc.AuthenticateSession(ctx, tok, "wrong-device"); err == nil {
		t.Fatal("expected error for mismatched device id")
	}
	if repo.sessions["sess-dev"].RevokedAt == nil {
		t.Fatal("expected session to be revoked on device mismatch")
	}

	// Even presenting the original matching cookie afterwards must now fail.
	if _, err := svc.AuthenticateSession(ctx, tok, devID); err == nil {
		t.Fatal("expected revoked session to fail even with original device id")
	}
}

func TestBackupKeyLimitEnforced(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)

	k1, err := svc.IssueBackupKey(ctx, "u1", CreateBackupKeyRequest{Name: "key-1"})
	if err != nil {
		t.Fatalf("first key error = %v", err)
	}
	if _, err := svc.IssueBackupKey(ctx, "u1", CreateBackupKeyRequest{Name: "key-2"}); err != nil {
		t.Fatalf("second key error = %v", err)
	}

	// Third active key must be rejected with 409 Conflict.
	if _, err := svc.IssueBackupKey(ctx, "u1", CreateBackupKeyRequest{Name: "key-3"}); err == nil {
		t.Fatal("expected 3rd backup key to be rejected")
	} else {
		var appErr *apperror.Error
		if !errors.As(err, &appErr) || appErr.Status != http.StatusConflict {
			t.Fatalf("expected 409 Conflict, got %v", err)
		}
	}

	// Revoking one allows creating a new key again.
	if err := svc.RevokeBackupKey(ctx, k1.Key.ID, "u1"); err != nil {
		t.Fatalf("RevokeBackupKey() error = %v", err)
	}
	if _, err := svc.IssueBackupKey(ctx, "u1", CreateBackupKeyRequest{Name: "key-3"}); err != nil {
		t.Fatalf("expected key creation after revoke to succeed, got %v", err)
	}
}
