import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { HealthResponse } from "@/lib/types";

export const healthKeys = {
  all: ["health"] as const,
};

export function useHealthQuery() {
  return useQuery<HealthResponse>({
    queryKey: healthKeys.all,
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
