import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { InfraSpecsResponse } from "@/lib/types";

export const infraKeys = {
  specs: ["infra", "specs"] as const,
};

export function useInfraSpecsQuery(enabled = true) {
  return useQuery<InfraSpecsResponse>({
    queryKey: infraKeys.specs,
    enabled,
    staleTime: 5 * 60_000,
    queryFn: async () => {
      const res = await api.get<InfraSpecsResponse>("/api/infra/specs");
      return res.data;
    },
  });
}
