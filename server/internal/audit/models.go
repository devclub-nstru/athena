package audit

import "time"

// Action is a strongly-typed identifier for an auditable security or admin event.
type Action string

const (
	ActionLoginKael            Action = "auth.login.kael"
	ActionLoginBackupKey       Action = "auth.login.backup_key"
	ActionLogout               Action = "auth.logout"
	ActionRefresh              Action = "auth.refresh"
	ActionBackchannelLogout    Action = "auth.backchannel_logout"
	ActionSessionRevoked       Action = "auth.session.revoked"
	ActionSessionsRevokedAll   Action = "auth.sessions.revoked_all"
	ActionSessionDeviceMismatch Action = "auth.session.device_mismatch"
	ActionBackupKeyIssued      Action = "auth.key.issued"
	ActionBackupKeyRevoked     Action = "auth.key.revoked"
	ActionAdminBootstrapped    Action = "auth.admin.bootstrapped"
	ActionUserRoleChanged       Action = "auth.user.role_changed"
	ActionUserStatusChanged     Action = "auth.user.status_changed"
	ActionProjectCreated        Action = "project.created"
	ActionProjectDeleted        Action = "project.deleted"
	ActionWorkloadCreated       Action = "workload.created"
	ActionWorkloadUpdated       Action = "workload.updated"
	ActionWorkloadDeleted       Action = "workload.deleted"
	ActionWorkloadScaled        Action = "workload.scaled"
	ActionWorkloadEnvUpdated    Action = "workload.env.updated"
	ActionWorkloadEnvDeleted    Action = "workload.env.deleted"
	ActionWorkloadEnvRevealed   Action = "workload.env.revealed"
	ActionWorkloadDepsUpdated   Action = "workload.dependency.updated"
)

// Outcome classifies the result of an audited action.
type Outcome string

const (
	OutcomeSuccess Outcome = "success"
	OutcomeFailure Outcome = "failure"
	OutcomeDenied  Outcome = "denied"
)

// IsValid reports whether o is a supported audit outcome.
func (o Outcome) IsValid() bool {
	return o == OutcomeSuccess || o == OutcomeFailure || o == OutcomeDenied
}

// TargetType identifies the entity affected by an audited action.
type TargetType string

const (
	TargetUser      TargetType = "user"
	TargetSession   TargetType = "session"
	TargetBackupKey TargetType = "backup_key"
	TargetProject   TargetType = "project"
	TargetWorkload  TargetType = "workload"
)

// Entry represents a persisted row in audit_logs.
type Entry struct {
	ID         string         `json:"id"`
	Action     Action         `json:"action"`
	Outcome    Outcome        `json:"outcome"`
	ActorID    *string        `json:"actor_id,omitempty"`
	ActorRole  *string        `json:"actor_role,omitempty"`
	TargetType *TargetType    `json:"target_type,omitempty"`
	TargetID   *string        `json:"target_id,omitempty"`
	SessionID  *string        `json:"session_id,omitempty"`
	DeviceID   *string        `json:"device_id,omitempty"`
	IPAddress  *string        `json:"ip_address,omitempty"`
	UserAgent  *string        `json:"user_agent,omitempty"`
	Reason     *string        `json:"reason,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

// Event is the typed input passed to Service.Record.
type Event struct {
	Action     Action
	Outcome    Outcome
	ActorID    string
	ActorRole  string
	TargetType TargetType
	TargetID   string
	SessionID  string
	DeviceID   string
	IPAddress  string
	UserAgent  string
	Reason     string
	Metadata   map[string]any
}

// Filter specifies query filters and pagination for listing audit logs.
type Filter struct {
	Action     Action
	Outcome    Outcome
	ActorID    string
	TargetType TargetType
	TargetID   string
	Since      *time.Time
	Until      *time.Time
	Limit      int
	Offset     int
}

// ListResponse is the paginated JSON payload returned by GET /api/audit/logs.
type ListResponse struct {
	Logs   []Entry `json:"logs"`
	Total  int     `json:"total"`
	Limit  int     `json:"limit"`
	Offset int     `json:"offset"`
}
