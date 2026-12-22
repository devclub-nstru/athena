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
	backupKeys map[string]*BackupKey
	revokedFor []string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		users:      make(map[string]*User),
		backupKeys: make(map[string]*BackupKey),
	}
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

func (f *fakeRepo) CreateSession(_ context.Context, s *Session) (*Session, error) { return s, nil }
func (f *fakeRepo) FindActiveSessionByID(_ context.Context, _ string) (*Session, error) {
	return nil, ErrNotFound
}
func (f *fakeRepo) RotateSessionRefreshToken(_ context.Context, _, _ string, _ time.Time) error {
	return nil
}
func (f *fakeRepo) RevokeSession(_ context.Context, _ string) error { return nil }
func (f *fakeRepo) RevokeSessionsByUserID(_ context.Context, userID string) error {
	f.revokedFor = append(f.revokedFor, userID)
	return nil
}
func (f *fakeRepo) RevokeSessionsByKaelSID(_ context.Context, _ string) error { return nil }
func (f *fakeRepo) RevokeSessionsByKaelSub(_ context.Context, _ string) error { return nil }
func (f *fakeRepo) TouchSession(_ context.Context, _ string) error            { return nil }

func (f *fakeRepo) CreateBackupKey(_ context.Context, k *BackupKey) (*BackupKey, error) {
	k.ID = "bk-" + k.KeyID
	cp := *k
	f.backupKeys[k.ID] = &cp
	return &cp, nil
}
func (f *fakeRepo) FindActiveBackupKeyByKeyID(_ context.Context, _ string) (*BackupKey, error) {
	return nil, ErrNotFound
}
func (f *fakeRepo) ListBackupKeysByUser(_ context.Context, _ string) ([]BackupKey, error) {
	return nil, nil
}
func (f *fakeRepo) RevokeBackupKey(_ context.Context, _, _ string) error { return nil }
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
