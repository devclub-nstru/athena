package auth

import "time"

// AuthResult is returned by login flows containing the authenticated user and
// session details.
type AuthResult struct {
	User         User      `json:"user"`
	SessionID    string    `json:"session_id"`
	AuthMethod   string    `json:"auth_method"`
	ExpiresAt    time.Time `json:"expires_at"`
	SessionToken string    `json:"-"`
	RefreshToken string    `json:"-"`
}

// BackupKeyLoginRequest is the JSON payload for POST /api/auth/key/login.
type BackupKeyLoginRequest struct {
	Key string `json:"key"`
}

// CreateBackupKeyRequest is the JSON payload for POST /api/auth/keys.
type CreateBackupKeyRequest struct {
	Name      string `json:"name"`
	ExpiresIn string `json:"expires_in,omitempty"` // optional Go duration (e.g. "720h")
}

// CreateBackupKeyResponse returns the newly issued backup key metadata and
// its signed PEM content (shown once).
type CreateBackupKeyResponse struct {
	Key BackupKey `json:"key"`
	PEM string    `json:"pem"`
}

// MeResponse is returned by GET /api/auth/me.
type MeResponse struct {
	User      User       `json:"user"`
	SessionID string     `json:"session_id"`
	Method    AuthMethod `json:"auth_method"`
	ExpiresAt time.Time  `json:"expires_at"`
}

// LogoutResponse is returned by POST /api/auth/logout.
type LogoutResponse struct {
	LoggedOut bool   `json:"logged_out"`
	LogoutURL string `json:"logout_url,omitempty"`
}

// RefreshResponse is returned by POST /api/auth/refresh.
type RefreshResponse struct {
	Refreshed bool      `json:"refreshed"`
	ExpiresAt time.Time `json:"expires_at"`
}

// BackupKeyListResponse is returned by GET /api/auth/keys.
type BackupKeyListResponse struct {
	Keys []BackupKey `json:"keys"`
}

// MessageResponse is a simple JSON acknowledgment payload.
type MessageResponse struct {
	Message string `json:"message"`
}

// UpdateUserRoleRequest is the JSON payload for PATCH /api/auth/admin/users/{id}/role.
type UpdateUserRoleRequest struct {
	Role Role `json:"role"`
}

// UpdateUserStatusRequest is the JSON payload for PATCH /api/auth/admin/users/{id}/status.
type UpdateUserStatusRequest struct {
	IsActive bool `json:"is_active"`
}

// UserListResponse is returned by GET /api/auth/admin/users.
type UserListResponse struct {
	Users []User `json:"users"`
}
