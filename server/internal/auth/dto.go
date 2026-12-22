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
	IDToken      string    `json:"-"`
	DeviceID     string    `json:"-"`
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

// SessionResponse describes an active session with an IsCurrent marker.
type SessionResponse struct {
	ID         string     `json:"id"`
	AuthMethod AuthMethod `json:"auth_method"`
	DeviceID   *string    `json:"device_id,omitempty"`
	DeviceName string     `json:"device_name,omitempty"`
	DeviceType string     `json:"device_type,omitempty"`
	Browser    string     `json:"browser,omitempty"`
	OS         string     `json:"os,omitempty"`
	IPAddress  *string    `json:"ip_address,omitempty"`
	UserAgent  *string    `json:"user_agent,omitempty"`
	IsCurrent  bool       `json:"is_current"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt time.Time  `json:"last_used_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
}

// SessionListResponse is returned by GET /api/auth/sessions and admin session listing.
type SessionListResponse struct {
	Sessions []SessionResponse `json:"sessions"`
}

// RevokeAllSessionsRequest is the optional JSON body for POST /api/auth/sessions/revoke-all.
type RevokeAllSessionsRequest struct {
	KeepCurrent bool `json:"keep_current"`
}

// RevokeSessionsResponse reports how many sessions were revoked.
type RevokeSessionsResponse struct {
	RevokedCount int64 `json:"revoked_count"`
}
