import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, isUnauthorizedError } from "@/lib/api";
import type {
  AuthResult,
  HealthResponse,
  LogoutResponse,
  MeResponse,
} from "@/lib/types";

export const queryKeys = {
  health: ["health"] as const,
  me: ["auth", "me"] as const,
};

export function useHealthQuery() {
  return useQuery<HealthResponse>({
    queryKey: queryKeys.health,
    queryFn: async () => {
      // /health returns 503 when DB is down, but still includes a valid JSON body.
      const res = await api.get<HealthResponse>("/health", {
        validateStatus: (status) => status === 200 || status === 503,
      });
      return res.data;
    },
    refetchInterval: 30_000,
  });
}

export function useMeQuery() {
  return useQuery<MeResponse>({
    queryKey: queryKeys.me,
    queryFn: async () => {
      const res = await api.get<MeResponse>("/api/auth/me");
      return res.data;
    },
    retry: (failureCount, error) => {
      if (isUnauthorizedError(error)) return false;
      return failureCount < 1;
    },
  });
}

export function useBackupKeyLoginMutation() {
  const queryClient = useQueryClient();
  return useMutation<AuthResult, Error, File | string>({
    mutationFn: async (input) => {
      if (typeof input === "string") {
        const res = await api.post<AuthResult>("/api/auth/key/login", {
          key: input,
        });
        return res.data;
      }
      const form = new FormData();
      form.append("key", input);
      const res = await api.post<AuthResult>("/api/auth/key/login", form);
      return res.data;
    },
    onSuccess: (data) => {
      queryClient.setQueryData<MeResponse>(queryKeys.me, {
        user: data.user,
        session_id: data.session_id,
        auth_method: data.auth_method,
        expires_at: data.expires_at,
      });
    },
  });
}

export function useLogoutMutation() {
  const queryClient = useQueryClient();
  return useMutation<LogoutResponse>({
    mutationFn: async () => {
      const res = await api.post<LogoutResponse>("/api/auth/logout");
      return res.data;
    },
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: queryKeys.me });
    },
  });
}
