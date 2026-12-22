"use client";

import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { getApiErrorMessage } from "@/lib/api";
import {
  useRevokeOtherSessionsMutation,
  useRevokeSessionMutation,
  useSessionsQuery,
} from "@/lib/queries";

function formatRelativeTime(iso: string): string {
  const diffSec = Math.max(
    0,
    Math.floor((Date.now() - new Date(iso).getTime()) / 1000)
  );
  if (diffSec < 60) return "just now";
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)}m ago`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)}h ago`;
  return `${Math.floor(diffSec / 86400)}d ago`;
}

export function SessionsTab() {
  const sessionsQuery = useSessionsQuery(true);
  const revokeOne = useRevokeSessionMutation();
  const revokeOthers = useRevokeOtherSessionsMutation();

  const sessions = sessionsQuery.data?.sessions ?? [];
  const otherCount = sessions.filter((s) => !s.is_current).length;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="text-sm font-medium text-foreground">
            Active sessions
          </h3>
          <p className="text-xs text-subtle">
            Devices currently signed in to your account.
          </p>
        </div>

        {otherCount > 0 && (
          <Button
            variant="danger"
            size="sm"
            loading={revokeOthers.isPending}
            onClick={() => revokeOthers.mutate()}
          >
            Log out other devices
          </Button>
        )}
      </div>

      {revokeOne.error && (
        <Alert variant="error">{getApiErrorMessage(revokeOne.error)}</Alert>
      )}
      {revokeOthers.error && (
        <Alert variant="error">{getApiErrorMessage(revokeOthers.error)}</Alert>
      )}

      {sessionsQuery.isLoading ? (
        <div className="divide-y divide-border rounded-md border border-border">
          {Array.from({ length: 3 }).map((_, i) => (
            <div key={i} className="flex items-center justify-between px-3.5 py-3">
              <div className="space-y-1.5">
                <Skeleton className="h-3.5 w-40" />
                <Skeleton className="h-3 w-52" />
              </div>
              <Skeleton className="h-7 w-16" />
            </div>
          ))}
        </div>
      ) : sessionsQuery.isError ? (
        <Alert variant="error">
          {getApiErrorMessage(sessionsQuery.error)}
        </Alert>
      ) : sessions.length === 0 ? (
        <p className="py-6 text-xs text-subtle">No active sessions found.</p>
      ) : (
        <ul className="divide-y divide-border rounded-md border border-border">
          {sessions.map((s) => (
            <li
              key={s.id}
              className="flex flex-wrap items-center justify-between gap-3 px-3.5 py-3"
            >
              <div className="min-w-0 space-y-1">
                <div className="flex items-center gap-2">
                  <span className="truncate text-xs font-medium text-foreground">
                    {s.device_name || "Unknown Device"}
                  </span>
                  {s.is_current && <Badge>Current</Badge>}
                  <Badge>{s.auth_method === "kael" ? "Kael" : "Key"}</Badge>
                </div>
                <p className="font-mono text-[11px] text-subtle">
                  {s.ip_address || "unknown IP"} · last active{" "}
                  {formatRelativeTime(s.last_used_at)}
                </p>
              </div>

              {!s.is_current && (
                <Button
                  variant="ghost"
                  size="sm"
                  loading={
                    revokeOne.isPending && revokeOne.variables === s.id
                  }
                  onClick={() => revokeOne.mutate(s.id)}
                >
                  Revoke
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
