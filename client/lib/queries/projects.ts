import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type {
  CreateProjectRequest,
  Project,
  ProjectDetailResponse,
  ProjectListResponse,
} from "@/lib/types";

export const projectKeys = {
  all: ["projects"] as const,
  detail: (id: string) => ["projects", id] as const,
};

export function useProjectsQuery(enabled = true) {
  return useQuery<ProjectListResponse>({
    queryKey: projectKeys.all,
    enabled,
    queryFn: async () => {
      const res = await api.get<ProjectListResponse>("/api/projects");
      return res.data;
    },
  });
}

export function useProjectDetailQuery(id: string, enabled = true) {
  return useQuery<ProjectDetailResponse>({
    queryKey: projectKeys.detail(id),
    enabled: enabled && Boolean(id),
    refetchInterval: 10_000,
    queryFn: async () => {
      const res = await api.get<ProjectDetailResponse>(
        `/api/projects/${encodeURIComponent(id)}`
      );
      return res.data;
    },
  });
}

export function useCreateProjectMutation() {
  const queryClient = useQueryClient();
  return useMutation<Project, Error, CreateProjectRequest>({
    mutationFn: async (payload) => {
      const res = await api.post<Project>("/api/projects", payload);
      return res.data;
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: projectKeys.all });
    },
  });
}

export function useDeleteProjectMutation() {
  const queryClient = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (id) => {
      await api.delete(`/api/projects/${encodeURIComponent(id)}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: projectKeys.all });
    },
  });
}

export function useSetProjectInfraMutation(projectId: string) {
  const queryClient = useQueryClient();
  return useMutation<void, Error, { workload_id: string; detach?: boolean }>({
    mutationFn: async (payload) => {
      await api.post(
        `/api/projects/${encodeURIComponent(projectId)}/infra`,
        payload
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: projectKeys.detail(projectId),
      });
    },
  });
}
