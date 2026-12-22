import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, isUnauthorizedError } from "@/lib/api";
import type { AuthResult, LogoutResponse, MeResponse } from "@/lib/types";

export const authKeys = {
  me: ["auth", "me"] as const,
};

export function useMeQuery() {
  return useQuery<MeResponse>({
    queryKey: authKeys.me,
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
      queryClient.setQueryData<MeResponse>(authKeys.me, {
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
      queryClient.clear();
    },
  });
}
