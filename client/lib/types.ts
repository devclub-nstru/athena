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

export type WorkloadKind = "service" | "infra";
export type WorkloadStatus =
  | "pending"
  | "pulling"
  | "waiting_deps"
  | "running"
  | "degraded"
  | "stopped"
  | "failed";

export interface Project {
  id: string;
  name: string;
  slug: string;
  description: string;
  created_by?: string;
  created_at: string;
  updated_at: string;
}

export interface ProjectListResponse {
  projects: Project[];
}

export interface WorkloadVolumeMount {
  name: string;
  container_path: string;
  docker_volume_name?: string;
}

export interface Workload {
  id: string;
  project_id?: string;
  spec_id?: string;
  kind: WorkloadKind;
  name: string;
  slug: string;
  image: string;
  desired_replicas: number;
  status: WorkloadStatus;
  last_error?: string;
  volumes?: WorkloadVolumeMount[];
  created_by?: string;
  created_at: string;
  updated_at: string;
}

export interface DependencyEdge {
  workload_id: string;
  depends_on_id: string;
}

export interface ProjectDetailResponse {
  project: Project;
  workloads: Workload[];
  shared_infra: Workload[];
  edges: DependencyEdge[];
}

export interface WorkloadPort {
  id?: string;
  workload_id?: string;
  container_port: number;
  host_port?: number | null;
  protocol: string;
}

export interface EnvVarView {
  key: string;
  value: string;
  is_secret: boolean;
  updated_at: string;
}

export interface EnvVarInput {
  key: string;
  value: string;
  is_secret: boolean;
}

export interface WorkloadInstance {
  id: string;
  workload_id: string;
  replica_index: number;
  container_id: string;
  container_name: string;
  node_name: string;
  state: string;
  health_status: string;
  host_ports: number[];
  last_checked_at: string;
  created_at: string;
  updated_at: string;
}

export interface WorkloadDetailResponse {
  workload: Workload;
  ports: WorkloadPort[];
  env: EnvVarView[];
  depends_on: string[];
  dependents: string[];
  instances: WorkloadInstance[];
}

export interface WorkloadListResponse {
  workloads: Workload[];
}

export interface CreateProjectRequest {
  name: string;
  slug?: string;
  description?: string;
}

export interface CreateWorkloadRequest {
  project_id?: string;
  spec_id?: string;
  kind: WorkloadKind;
  name: string;
  slug?: string;
  image: string;
  desired_replicas: number;
  ports?: { container_port: number; host_port?: number | null; protocol?: string }[];
  volumes?: WorkloadVolumeMount[];
  env?: EnvVarInput[];
  depends_on?: string[];
}

export interface WorkloadLogsResponse {
  workload_id: string;
  replica_index: number;
  container_id: string;
  logs: string;
}

export interface RevealEnvResponse {
  key: string;
  value: string;
}

export interface DockerHubImageResult {
  name: string;
  description: string;
  pull_count: number;
  star_count: number;
  is_official: boolean;
  is_verified: boolean;
}

export interface DockerHubSearchResponse {
  results: DockerHubImageResult[];
}

export interface DockerHubTag {
  name: string;
  full_size: number;
  last_updated: string;
}

export interface DockerHubTagsResponse {
  image: string;
  tags: DockerHubTag[];
}

export interface InfraPortSpec {
  container_port: number;
  host_port?: number | null;
  protocol: string;
  label: string;
}

export interface InfraEnvOption {
  value: string;
  label: string;
}

export interface InfraEnvCondition {
  key: string;
  disable_values: string[];
}

export interface InfraEnvFieldSpec {
  key: string;
  label: string;
  description?: string;
  default_value?: string;
  placeholder?: string;
  input_type?: "text" | "secret" | "select";
  options?: InfraEnvOption[];
  required: boolean;
  is_secret: boolean;
  requires_volume_reset?: boolean;
}

export interface InfraVolumeSpec {
  name: string;
  container_path: string;
  label: string;
  enabled_when_env?: InfraEnvCondition;
}

export interface InfraSpec {
  id: string;
  name: string;
  category: string;
  description: string;
  image: string;
  supports_replicas: boolean;
  default_replicas: number;
  ports: InfraPortSpec[];
  volumes: InfraVolumeSpec[];
  env_fields: InfraEnvFieldSpec[];
}

export interface InfraSpecsResponse {
  specs: InfraSpec[];
}
