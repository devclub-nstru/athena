import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type {
  DockerHubSearchResponse,
  DockerHubTagsResponse,
} from "@/lib/types";

export const dockerHubKeys = {
  search: (q: string) => ["dockerhub", "search", q] as const,
  tags: (image: string) => ["dockerhub", "tags", image] as const,
};

export function useDockerHubSearchQuery(query: string, enabled = true) {
  const trimmed = query.trim();
  return useQuery<DockerHubSearchResponse>({
    queryKey: dockerHubKeys.search(trimmed),
    enabled: enabled && trimmed.length >= 2,
    staleTime: 5 * 60_000,
    queryFn: async () => {
      const res = await api.get<DockerHubSearchResponse>(
        "/api/dockerhub/search",
        { params: { q: trimmed } }
      );
      return res.data;
    },
  });
}

export function useDockerHubTagsQuery(image: string, enabled = true) {
  const repo = image.split(":")[0].trim();
  return useQuery<DockerHubTagsResponse>({
    queryKey: dockerHubKeys.tags(repo),
    enabled: enabled && repo.length >= 2,
    staleTime: 5 * 60_000,
    retry: false,
    queryFn: async () => {
      const res = await api.get<DockerHubTagsResponse>("/api/dockerhub/tags", {
        params: { image: repo },
      });
      return res.data;
    },
  });
}
