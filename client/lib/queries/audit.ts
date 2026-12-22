import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { AuditListResponse, AuditLogFilter } from "@/lib/types";

export const auditKeys = {
  all: ["audit", "logs"] as const,
  list: (filter: AuditLogFilter) => ["audit", "logs", filter] as const,
};

export function useAuditLogsQuery(filter: AuditLogFilter, enabled = true) {
  return useQuery<AuditListResponse>({
    queryKey: auditKeys.list(filter),
    enabled,
    placeholderData: keepPreviousData,
    queryFn: async () => {
      const params: Record<string, string | number> = {
        limit: filter.limit,
        offset: filter.offset,
      };
      if (filter.action?.trim()) params.action = filter.action.trim();
      if (filter.outcome) params.outcome = filter.outcome;
      if (filter.actor_id?.trim()) params.actor_id = filter.actor_id.trim();
      if (filter.target_type?.trim())
        params.target_type = filter.target_type.trim();
      if (filter.target_id?.trim()) params.target_id = filter.target_id.trim();

      const res = await api.get<AuditListResponse>("/api/audit/logs", {
        params,
      });
      return res.data;
    },
  });
}
