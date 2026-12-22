"use client";

import { Fragment, useState } from "react";
import { Badge } from "@/components/ui/badge";
import type { AuditLogEntry, AuditOutcome } from "@/lib/types";

const outcomeStyle: Record<AuditOutcome, string> = {
  success: "border-emerald-900/60 bg-emerald-950/30 text-emerald-300",
  failure: "border-red-900/60 bg-red-950/30 text-red-300",
  denied: "border-amber-900/60 bg-amber-950/30 text-amber-300",
};

function shortId(id?: string): string {
  if (!id) return "—";
  return id.length > 10 ? `${id.slice(0, 8)}...` : id;
}

export function AuditTable({ logs }: { logs: AuditLogEntry[] }) {
  const [expandedId, setExpandedId] = useState<string | null>(null);

  if (logs.length === 0) {
    return (
      <div className="rounded-md border border-border bg-surface px-4 py-10 text-center text-xs text-subtle">
        No audit logs match the current filters.
      </div>
    );
  }

  return (
    <div className="overflow-x-auto rounded-md border border-border bg-surface">
      <table className="w-full text-left text-xs">
        <thead className="border-b border-border bg-background text-[11px] text-subtle">
          <tr>
            <th className="px-3.5 py-2.5 font-medium">Time</th>
            <th className="px-3.5 py-2.5 font-medium">Action</th>
            <th className="px-3.5 py-2.5 font-medium">Outcome</th>
            <th className="px-3.5 py-2.5 font-medium">Actor</th>
            <th className="px-3.5 py-2.5 font-medium">Target</th>
            <th className="px-3.5 py-2.5 font-medium">IP</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-border">
          {logs.map((entry) => {
            const expanded = expandedId === entry.id;
            return (
              <Fragment key={entry.id}>
                <tr
                  onClick={() => setExpandedId(expanded ? null : entry.id)}
                  className="cursor-pointer transition-colors hover:bg-surface-elevated/60"
                >
                  <td className="whitespace-nowrap px-3.5 py-2.5 font-mono text-[11px] text-subtle">
                    {new Date(entry.created_at).toLocaleString()}
                  </td>
                  <td className="whitespace-nowrap px-3.5 py-2.5 font-mono text-[11px] text-foreground">
                    {entry.action}
                  </td>
                  <td className="whitespace-nowrap px-3.5 py-2.5">
                    <Badge className={outcomeStyle[entry.outcome]}>
                      {entry.outcome}
                    </Badge>
                  </td>
                  <td className="whitespace-nowrap px-3.5 py-2.5 font-mono text-[11px] text-muted">
                    {shortId(entry.actor_id)}
                    {entry.actor_role ? (
                      <span className="ml-1.5 text-subtle">
                        ({entry.actor_role})
                      </span>
                    ) : null}
                  </td>
                  <td className="whitespace-nowrap px-3.5 py-2.5 font-mono text-[11px] text-muted">
                    {entry.target_type
                      ? `${entry.target_type}:${shortId(entry.target_id)}`
                      : "—"}
                  </td>
                  <td className="whitespace-nowrap px-3.5 py-2.5 font-mono text-[11px] text-subtle">
                    {entry.ip_address || "—"}
                  </td>
                </tr>

                {expanded && (
                  <tr className="bg-background">
                    <td colSpan={6} className="px-4 py-3">
                      <dl className="grid grid-cols-1 gap-2 text-[11px] sm:grid-cols-3">
                        <div>
                          <dt className="text-subtle">Actor ID</dt>
                          <dd className="font-mono text-muted">
                            {entry.actor_id || "—"}
                          </dd>
                        </div>
                        <div>
                          <dt className="text-subtle">Session ID</dt>
                          <dd className="font-mono text-muted">
                            {entry.session_id || "—"}
                          </dd>
                        </div>
                        <div>
                          <dt className="text-subtle">Device ID</dt>
                          <dd className="font-mono text-muted">
                            {entry.device_id || "—"}
                          </dd>
                        </div>
                        {entry.reason && (
                          <div className="sm:col-span-3">
                            <dt className="text-subtle">Reason</dt>
                            <dd className="font-mono text-muted">
                              {entry.reason}
                            </dd>
                          </div>
                        )}
                        {entry.metadata &&
                          Object.keys(entry.metadata).length > 0 && (
                            <div className="sm:col-span-3">
                              <dt className="mb-1 text-subtle">Metadata</dt>
                              <pre className="overflow-x-auto rounded border border-border bg-surface p-2 font-mono text-[11px] text-muted">
                                {JSON.stringify(entry.metadata, null, 2)}
                              </pre>
                            </div>
                          )}
                      </dl>
                    </td>
                  </tr>
                )}
              </Fragment>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
