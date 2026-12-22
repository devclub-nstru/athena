package auth

import (
	"fmt"
	"time"
)

// Role mirrors the PostgreSQL user_role ENUM.
type Role string

const (
	RoleViewer    Role = "viewer"
	RoleDeveloper Role = "developer"
	RoleAdmin     Role = "admin"
)

// IsValid reports whether r is one of Athena's supported roles.
func (r Role) IsValid() bool {
	return r == RoleViewer || r == RoleDeveloper || r == RoleAdmin
}

// AuthMethod mirrors the allowed values of sessions.auth_method.
type AuthMethod string

const (
	MethodKael      AuthMethod = "kael"
	MethodBackupKey AuthMethod = "backup_key"
)

// User represents a row in the users table.
type User struct {
	ID            string    `json:"id"`
	KaelSub       *string   `json:"kael_sub,omitempty"`
	Email         string    `json:"email"`
	EmailVerified bool      `json:"email_verified"`
	Name          string    `json:"name"`
	PictureURL    string    `json:"picture_url,omitempty"`
	Role          Role      `json:"role"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// String formats a User for logging without exposing sensitive fields.
func (u User) String() string {
	return fmt.Sprintf("User{id=%s,email=%s,role=%s}", u.ID, u.Email, u.Role)
}

// Session represents a row in the sessions table.
type Session struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	KaelSID          *string    `json:"kael_sid,omitempty"`
	RefreshTokenHash *string    `json:"-"`
	AuthMethod       AuthMethod `json:"auth_method"`
	DeviceID         *string    `json:"device_id,omitempty"`
	DeviceName       string     `json:"device_name,omitempty"`
	DeviceType       string     `json:"device_type,omitempty"`
	Browser          string     `json:"browser,omitempty"`
	OS               string     `json:"os,omitempty"`
	IPAddress        *string    `json:"ip_address,omitempty"`
	UserAgent        *string    `json:"user_agent,omitempty"`
	ExpiresAt        time.Time  `json:"expires_at"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	LastUsedAt       time.Time  `json:"last_used_at"`
}

// BackupKey represents a row in the backup_keys table.
type BackupKey struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	Name        string     `json:"name"`
	KeyID       string     `json:"key_id"`
	Fingerprint string     `json:"fingerprint"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// RequestMetadata captures caller context stored on sessions.
type RequestMetadata struct {
	IPAddress string
	UserAgent string
	DeviceID  string
}

// AuthContext carries the authenticated user and session attached to a request.
type AuthContext struct {
	User    User
	Session Session
}
