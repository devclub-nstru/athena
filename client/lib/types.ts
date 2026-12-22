export type AuthMode = "disabled" | "key_only" | "both";
export type UserRole = "viewer" | "developer" | "admin";
export type AuthMethod = "kael" | "backup_key";

export interface HealthResponse {
  status: "ok" | "degraded";
  environment: string;
  database: "up" | "down";
  docker: "up" | "down";
  auth: {
    mode: AuthMode;
    backup_key: boolean;
    kael: boolean;
  };
}

export interface User {
  id: string;
  kael_sub?: string;
  email: string;
  email_verified: boolean;
  name: string;
  picture_url?: string;
  role: UserRole;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface AuthResult {
  user: User;
  session_id: string;
  auth_method: AuthMethod;
  expires_at: string;
}

export interface MeResponse {
  user: User;
  session_id: string;
  auth_method: AuthMethod;
  expires_at: string;
}

export interface LogoutResponse {
  logged_out: boolean;
  logout_url?: string;
}

export interface ApiErrorBody {
  error: {
    code: string;
    message: string;
    details?: unknown;
  };
}

export interface SessionItem {
  id: string;
  auth_method: AuthMethod;
  device_id?: string;
  device_name?: string;
  device_type?: string;
  browser?: string;
  os?: string;
  ip_address?: string;
  user_agent?: string;
  is_current: boolean;
  created_at: string;
  last_used_at: string;
  expires_at: string;
}

export interface SessionListResponse {
  sessions: SessionItem[];
}

export interface RevokeSessionsResponse {
  revoked_count: number;
}

export interface BackupKeyItem {
  id: string;
  user_id: string;
  name: string;
  key_id: string;
  fingerprint: string;
  expires_at?: string;
  revoked_at?: string;
  last_used_at?: string;
  created_at: string;
}

export interface BackupKeyListResponse {
  keys: BackupKeyItem[];
}

export interface CreateBackupKeyRequest {
  name: string;
  expires_in?: string;
}

export interface CreateBackupKeyResponse {
  key: BackupKeyItem;
  pem: string;
}

export type AuditOutcome = "success" | "failure" | "denied";

export interface AuditLogEntry {
  id: string;
  action: string;
  outcome: AuditOutcome;
  actor_id?: string;
  actor_role?: string;
  target_type?: string;
  target_id?: string;
  session_id?: string;
  device_id?: string;
  ip_address?: string;
  user_agent?: string;
  reason?: string;
  metadata?: Record<string, unknown>;
  created_at: string;
}

export interface AuditLogFilter {
  action?: string;
  outcome?: AuditOutcome | "";
  actor_id?: string;
  target_type?: string;
  target_id?: string;
  limit: number;
  offset: number;
}

export interface AuditListResponse {
  logs: AuditLogEntry[];
  total: number;
  limit: number;
  offset: number;
}

export interface HostMetrics {
  cpu_percent: number;
  cpu_cores: number;
  memory_used_bytes: number;
  memory_total_bytes: number;
  memory_percent: number;
  disk_used_bytes: number;
  disk_total_bytes: number;
  disk_percent: number;
  net_rx_bytes: number;
  net_tx_bytes: number;
  net_rx_bps: number;
  net_tx_bps: number;
  uptime_seconds: number;
}

export interface AggregateStats {
  cpu_percent: number;
  memory_bytes: number;
  net_rx_bytes: number;
  net_tx_bytes: number;
  block_read_bytes: number;
  block_write_bytes: number;
}

export interface ContainerTelemetry {
  id: string;
  name: string;
  image: string;
  managed: boolean;
  workload_id?: string;
  workload_name?: string;
  replica_index: number;
  state: string;
  health_status: string;
  host_ports: number[];
  cpu_percent: number;
  memory_usage_bytes: number;
  memory_limit_bytes: number;
  net_rx_bytes: number;
  net_tx_bytes: number;
  block_read_bytes: number;
  block_write_bytes: number;
}

export interface DockerSummary {
  available: boolean;
  version?: string;
  os?: string;
  arch?: string;
  ncpus: number;
  mem_total_bytes: number;
  total_containers: number;
  running_containers: number;
  managed_count: number;
  unmanaged_count: number;
  managed_stats: AggregateStats;
  unmanaged_stats: AggregateStats;
  combined_stats: AggregateStats;
  containers: ContainerTelemetry[];
}

export interface HistoryPoint {
  timestamp: string;
  cpu_percent: number;
  memory_percent: number;
  net_rx_bps: number;
  net_tx_bps: number;
  docker_cpu_percent: number;
  docker_memory_bytes: number;
}

export interface TelemetryOverviewResponse {
  timestamp: string;
  host: HostMetrics;
  docker: DockerSummary;
  history: HistoryPoint[];
}
