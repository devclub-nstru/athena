import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { projectKeys } from "@/lib/queries/projects";
import type {
  CreateWorkloadRequest,
  EnvVarInput,
  RevealEnvResponse,
  Workload,
  WorkloadDetailResponse,
  WorkloadKind,
  WorkloadListResponse,
  WorkloadLogsResponse,
  WorkloadPort,
  WorkloadVolumeMount,
} from "@/lib/types";

export const workloadKeys = {
  all: ["workloads"] as const,
  list: (projectId?: string, kind?: WorkloadKind) =>
    ["workloads", { projectId, kind }] as const,
  detail: (id: string) => ["workloads", id] as const,
};

export function useWorkloadsQuery(
  params: { projectId?: string; kind?: WorkloadKind } = {},
  enabled = true
) {
  return useQuery<WorkloadListResponse>({
    queryKey: workloadKeys.list(params.projectId, params.kind),
    enabled,
    queryFn: async () => {
      const query: Record<string, string> = {};
      if (params.projectId) query.project_id = params.projectId;
      if (params.kind) query.kind = params.kind;
      const res = await api.get<WorkloadListResponse>("/api/workloads", {
        params: query,
      });
      return res.data;
    },
  });
}

export function useWorkloadDetailQuery(id: string, enabled = true) {
  return useQuery<WorkloadDetailResponse>({
    queryKey: workloadKeys.detail(id),
    enabled: enabled && Boolean(id),
    // Poll rapidly (2s) while transitioning so pending -> pulling -> running streams live.
    refetchInterval: (query) => {
      const status = query.state.data?.workload.status;
      if (
        status === "pending" ||
        status === "pulling" ||
        status === "waiting_deps"
      ) {
        return 2_000;
      }
      return 10_000;
    },
    queryFn: async () => {
      const res = await api.get<WorkloadDetailResponse>(
        `/api/workloads/${encodeURIComponent(id)}`
      );
      return res.data;
    },
  });
}

export function useWorkloadLogsQuery(
  id: string,
  options: {
    replica?: number;
    tail?: number;
    enabled?: boolean;
    refetchInterval?: number | false;
  } = {}
) {
  const { replica = 0, tail = 200, enabled = true, refetchInterval = 3_000 } =
    options;
  return useQuery<WorkloadLogsResponse>({
    queryKey: ["workloads", id, "logs", { replica, tail }] as const,
    enabled: enabled && Boolean(id),
    refetchInterval,
    retry: false,
    queryFn: async () => {
      const res = await api.get<WorkloadLogsResponse>(
        `/api/workloads/${encodeURIComponent(id)}/logs`,
        { params: { replica, tail } }
      );
      return res.data;
    },
  });
}

export function useCreateWorkloadMutation() {
  const queryClient = useQueryClient();
  return useMutation<WorkloadDetailResponse, Error, CreateWorkloadRequest>({
    mutationFn: async (payload) => {
      const res = await api.post<WorkloadDetailResponse>(
        "/api/workloads",
        payload
      );
      return res.data;
    },
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: workloadKeys.all });
      if (data.workload.project_id) {
        queryClient.invalidateQueries({
          queryKey: projectKeys.detail(data.workload.project_id),
        });
      }
    },
  });
}

export function useUpdateWorkloadMutation(id: string) {
  const queryClient = useQueryClient();
  return useMutation<
    WorkloadDetailResponse,
    Error,
    {
      name?: string;
      image?: string;
      desired_replicas?: number;
      ports?: WorkloadPort[];
      volumes?: WorkloadVolumeMount[];
    }
  >({
    mutationFn: async (payload) => {
      const res = await api.patch<WorkloadDetailResponse>(
        `/api/workloads/${encodeURIComponent(id)}`,
        payload
      );
      return res.data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: workloadKeys.detail(id) });
      queryClient.invalidateQueries({ queryKey: workloadKeys.all });
    },
  });
}

export function useScaleWorkloadMutation(id: string) {
  const queryClient = useQueryClient();
  return useMutation<Workload, Error, number>({
    mutationFn: async (desired_replicas) => {
      const res = await api.post<Workload>(
        `/api/workloads/${encodeURIComponent(id)}/scale`,
        { desired_replicas }
      );
      return res.data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: workloadKeys.detail(id) });
      queryClient.invalidateQueries({ queryKey: workloadKeys.all });
    },
  });
}

export function useDeleteWorkloadMutation() {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (id) => {
      await api.delete(`/api/workloads/${encodeURIComponent(id)}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: workloadKeys.all });
      queryClient.invalidateQueries({ queryKey: projectKeys.all });
    },
  });
}

export function useSetEnvMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<void, Error, EnvVarInput[]>({
    mutationFn: async (vars) => {
      await api.put(`/api/workloads/${encodeURIComponent(workloadId)}/env`, {
        vars,
      });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: workloadKeys.detail(workloadId),
      });
    },
  });
}

export function useDeleteEnvMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (key) => {
      await api.delete(
        `/api/workloads/${encodeURIComponent(workloadId)}/env/${encodeURIComponent(key)}`
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: workloadKeys.detail(workloadId),
      });
    },
  });
}

export function useRevealEnvMutation(workloadId: string) {
  return useMutation<RevealEnvResponse, Error, string>({
    mutationFn: async (key) => {
      const res = await api.post<RevealEnvResponse>(
        `/api/workloads/${encodeURIComponent(workloadId)}/env/${encodeURIComponent(key)}/reveal`
      );
      return res.data;
    },
  });
}

export function useSetDependenciesMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string[]>({
    mutationFn: async (depends_on) => {
      await api.put(
        `/api/workloads/${encodeURIComponent(workloadId)}/dependencies`,
        { depends_on }
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: workloadKeys.detail(workloadId),
      });
      queryClient.invalidateQueries({ queryKey: projectKeys.all });
    },
  });
}

export function useRecreateWorkloadMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<void, Error, { resetVolumes?: boolean }>({
    mutationFn: async ({ resetVolumes = false }) => {
      await api.post(
        `/api/workloads/${encodeURIComponent(workloadId)}/recreate`,
        null,
        { params: { reset_volumes: resetVolumes ? "true" : "false" } }
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: workloadKeys.detail(workloadId),
      });
      queryClient.invalidateQueries({ queryKey: workloadKeys.all });
    },
  });
}

export function usePostgresDatabasesQuery(
  workloadId: string,
  enabled = true
) {
  return useQuery<{ databases: string[]; protected_databases?: string[] }>({
    queryKey: ["workloads", workloadId, "databases"] as const,
    enabled: enabled && Boolean(workloadId),
    retry: false,
    queryFn: async () => {
      const res = await api.get<{
        databases: string[];
        protected_databases?: string[];
      }>(`/api/workloads/${encodeURIComponent(workloadId)}/databases`);
      return res.data;
    },
  });
}

export function useCreatePostgresDatabaseMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (name) => {
      await api.post(
        `/api/workloads/${encodeURIComponent(workloadId)}/databases`,
        { name }
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["workloads", workloadId, "databases"],
      });
    },
  });
}

export function useDropPostgresDatabaseMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (dbName) => {
      await api.delete(
        `/api/workloads/${encodeURIComponent(workloadId)}/databases/${encodeURIComponent(dbName)}`
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["workloads", workloadId, "databases"],
      });
    },
  });
}

export interface PostgresRoleItem {
  name: string;
  superuser: boolean;
  can_login: boolean;
  create_db: boolean;
}

export function usePostgresRolesQuery(workloadId: string, enabled = true) {
  return useQuery<{ roles: PostgresRoleItem[] }>({
    queryKey: ["workloads", workloadId, "pg-roles"] as const,
    enabled: enabled && Boolean(workloadId),
    retry: false,
    queryFn: async () => {
      const res = await api.get<{ roles: PostgresRoleItem[] }>(
        `/api/workloads/${encodeURIComponent(workloadId)}/pg-roles`
      );
      return res.data;
    },
  });
}

export function useCreatePostgresRoleMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<
    void,
    Error,
    {
      name: string;
      password: string;
      can_login: boolean;
      create_db: boolean;
      grant_db?: string;
    }
  >({
    mutationFn: async (payload) => {
      await api.post(
        `/api/workloads/${encodeURIComponent(workloadId)}/pg-roles`,
        payload
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["workloads", workloadId, "pg-roles"],
      });
    },
  });
}

export function useUpdatePostgresRolePasswordMutation(workloadId: string) {
  return useMutation<void, Error, { role: string; password: string }>({
    mutationFn: async ({ role, password }) => {
      await api.patch(
        `/api/workloads/${encodeURIComponent(workloadId)}/pg-roles/${encodeURIComponent(role)}/password`,
        { password }
      );
    },
  });
}

export function useDropPostgresRoleMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (role) => {
      await api.delete(
        `/api/workloads/${encodeURIComponent(workloadId)}/pg-roles/${encodeURIComponent(role)}`
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["workloads", workloadId, "pg-roles"],
      });
    },
  });
}

export interface RedisInfoResponse {
  version: string;
  role: string;
  uptime_seconds: number;
  connected_clients: number;
  used_memory_bytes: number;
  used_memory_human: string;
  total_keys: number;
  keyspace_hits: number;
  keyspace_misses: number;
  hit_rate_percent: number;
  aof_enabled: boolean;
}

export function useRedisInfoQuery(workloadId: string, enabled = true) {
  return useQuery<RedisInfoResponse>({
    queryKey: ["workloads", workloadId, "redis-info"] as const,
    enabled: enabled && Boolean(workloadId),
    refetchInterval: 10_000,
    retry: false,
    queryFn: async () => {
      const res = await api.get<RedisInfoResponse>(
        `/api/workloads/${encodeURIComponent(workloadId)}/redis/info`
      );
      return res.data;
    },
  });
}

export function useFlushRedisMutation(workloadId: string) {
  const queryClient = useQueryClient();
  return useMutation<void>({
    mutationFn: async () => {
      await api.post(
        `/api/workloads/${encodeURIComponent(workloadId)}/redis/flush`
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["workloads", workloadId, "redis-info"],
      });
    },
  });
}
