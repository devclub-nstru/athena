import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { TelemetryOverviewResponse } from "@/lib/types";

export const telemetryKeys = {
  overview: ["telemetry", "overview"] as const,
};

export function useTelemetryOverviewQuery(
  enabled = true,
  refetchInterval: number | false = 10_000
) {
  return useQuery<TelemetryOverviewResponse>({
    queryKey: telemetryKeys.overview,
    enabled,
    refetchInterval,
    queryFn: async () => {
      const res = await api.get<TelemetryOverviewResponse>(
        "/api/telemetry/overview"
      );
      return res.data;
    },
  });
}
