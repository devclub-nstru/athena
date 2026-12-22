import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { RevokeSessionsResponse, SessionListResponse } from "@/lib/types";

export const sessionKeys = {
  all: ["auth", "sessions"] as const,
};

export function useSessionsQuery(enabled = true) {
  return useQuery<SessionListResponse>({
    queryKey: sessionKeys.all,
    enabled,
    queryFn: async () => {
      const res = await api.get<SessionListResponse>("/api/auth/sessions");
      return res.data;
    },
  });
}

export function useRevokeSessionMutation() {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (sessionId) => {
      await api.delete(`/api/auth/sessions/${encodeURIComponent(sessionId)}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: sessionKeys.all });
    },
  });
}

export function useRevokeOtherSessionsMutation() {
  const queryClient = useQueryClient();
  return useMutation<RevokeSessionsResponse>({
    mutationFn: async () => {
      const res = await api.post<RevokeSessionsResponse>(
        "/api/auth/sessions/revoke-all?keep_current=true"
      );
      return res.data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: sessionKeys.all });
    },
  });
}
