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
