import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type {
  BackupKeyListResponse,
  CreateBackupKeyRequest,
  CreateBackupKeyResponse,
} from "@/lib/types";

export const backupKeyKeys = {
  all: ["auth", "backup-keys"] as const,
};

export function useBackupKeysQuery(enabled = true) {
  return useQuery<BackupKeyListResponse>({
    queryKey: backupKeyKeys.all,
    enabled,
    queryFn: async () => {
      const res = await api.get<BackupKeyListResponse>("/api/auth/keys");
      return res.data;
    },
  });
}

export function useCreateBackupKeyMutation() {
  const queryClient = useQueryClient();
  return useMutation<CreateBackupKeyResponse, Error, CreateBackupKeyRequest>({
    mutationFn: async (payload) => {
      const res = await api.post<CreateBackupKeyResponse>(
        "/api/auth/keys",
        payload
      );
      return res.data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: backupKeyKeys.all });
    },
  });
}

export function useRevokeBackupKeyMutation() {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (keyId) => {
      await api.delete(`/api/auth/keys/${encodeURIComponent(keyId)}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: backupKeyKeys.all });
    },
  });
}
