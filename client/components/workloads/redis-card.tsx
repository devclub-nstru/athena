"use client";

import { Check, Copy, Eye, EyeOff, Trash2 } from "lucide-react";
import { useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmTypeModal } from "@/components/ui/confirm-type-modal";
import { Skeleton } from "@/components/ui/skeleton";
import { getApiErrorMessage } from "@/lib/api";
import { formatPercent, formatUptime } from "@/lib/format";
import {
  useFlushRedisMutation,
  useRedisInfoQuery,
  useRevealEnvMutation,
} from "@/lib/queries";
import type { WorkloadPort } from "@/lib/types";

interface RedisCardProps {
  workloadId: string;
  workloadName: string;
  workloadSlug: string;
  ports: WorkloadPort[];
  isRunning: boolean;
  canEdit: boolean;
}

export function RedisCard({
  workloadId,
  workloadName,
  workloadSlug,
  ports,
  isRunning,
  canEdit,
}: RedisCardProps) {
  const infoQuery = useRedisInfoQuery(workloadId, isRunning);
  const flushMutation = useFlushRedisMutation(workloadId);
  const revealMutation = useRevealEnvMutation(workloadId);

  const [password, setPassword] = useState<string | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [flushOpen, setFlushOpen] = useState(false);

  const hostPort = ports.find((p) => p.host_port)?.host_port ?? null;
  const info = infoQuery.data;

  async function toggleReveal() {
    if (password !== null) {
      setPassword(null);
      return;
    }
    const res = await revealMutation.mutateAsync("REDIS_PASSWORD");
    setPassword(res.value);
  }

  async function copyUrl(label: string, host: string, port: number) {
    let pw = password;
    if (pw === null) {
      const res = await revealMutation.mutateAsync("REDIS_PASSWORD");
      pw = res.value;
      setPassword(pw);
    }
    await navigator.clipboard.writeText(
      `redis://:${encodeURIComponent(pw)}@${host}:${port}`
    );
    setCopiedKey(label);
    setTimeout(() => setCopiedKey(null), 1500);
  }

  const containerPort = ports[0]?.container_port ?? 6379;
  const displayPw = password ?? "••••••••";
  const internalURL = `redis://:${displayPw}@${workloadSlug}:${containerPort}`;
  const hostURL = hostPort ? `redis://:${displayPw}@localhost:${hostPort}` : null;

  return (
    <section className="rounded-md border border-border bg-surface">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
        <div className="flex items-center gap-2">
          <h2 className="text-xs font-medium text-foreground">Redis</h2>
          {info && (
            <span className="font-mono text-[11px] text-subtle">
              v{info.version} · {info.role}
            </span>
          )}
        </div>
        {canEdit && isRunning && (
          <Button
            variant="danger"
            size="sm"
            onClick={() => setFlushOpen(true)}
          >
            <Trash2 className="h-3 w-3" aria-hidden="true" />
            Flush all
          </Button>
        )}
      </div>

      <div className="space-y-4 p-4">
        {!isRunning ? (
          <p className="text-xs text-subtle">
            Start this Redis instance to inspect live stats and flush keys.
          </p>
        ) : infoQuery.isLoading ? (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-12 w-full" />
            ))}
          </div>
        ) : infoQuery.isError ? (
          <Alert variant="error">{getApiErrorMessage(infoQuery.error)}</Alert>
        ) : info ? (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <div className="rounded border border-border bg-background px-3 py-2">
              <p className="text-[10px] text-subtle">Memory</p>
              <p className="mt-0.5 font-mono text-sm text-foreground">
                {info.used_memory_human || "0B"}
              </p>
            </div>
            <div className="rounded border border-border bg-background px-3 py-2">
              <p className="text-[10px] text-subtle">Total keys</p>
              <p className="mt-0.5 font-mono text-sm text-foreground">
                {info.total_keys}
              </p>
            </div>
            <div className="rounded border border-border bg-background px-3 py-2">
              <p className="text-[10px] text-subtle">Clients</p>
              <p className="mt-0.5 font-mono text-sm text-foreground">
                {info.connected_clients}
              </p>
            </div>
            <div className="rounded border border-border bg-background px-3 py-2">
              <p className="text-[10px] text-subtle">Hit rate</p>
              <p className="mt-0.5 font-mono text-sm text-foreground">
                {formatPercent(info.hit_rate_percent)}
              </p>
            </div>
            <div className="rounded border border-border bg-background px-3 py-2">
              <p className="text-[10px] text-subtle">Uptime</p>
              <p className="mt-0.5 font-mono text-sm text-foreground">
                {formatUptime(info.uptime_seconds)}
              </p>
            </div>
            <div className="rounded border border-border bg-background px-3 py-2">
              <p className="text-[10px] text-subtle">Persistence</p>
              <p className="mt-0.5 font-mono text-sm text-foreground">
                {info.aof_enabled ? "AOF on" : "Ephemeral"}
              </p>
            </div>
          </div>
        ) : null}

        <div className="space-y-2 border-t border-border pt-3">
          <div className="flex items-center justify-between">
            <span className="text-[11px] text-subtle">Connection strings</span>
            {canEdit && (
              <Button variant="ghost" size="sm" onClick={() => void toggleReveal()}>
                {password !== null ? (
                  <EyeOff className="h-3 w-3" aria-hidden="true" />
                ) : (
                  <Eye className="h-3 w-3" aria-hidden="true" />
                )}
                {password !== null ? "Hide" : "Reveal"}
              </Button>
            )}
          </div>

          <div className="flex items-center justify-between gap-2 rounded border border-border bg-background px-3 py-2">
            <span className="truncate font-mono text-[11px] text-muted">
              {internalURL}
            </span>
            {canEdit && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => void copyUrl("internal", workloadSlug, containerPort)}
              >
                {copiedKey === "internal" ? (
                  <Check className="h-3 w-3" aria-hidden="true" />
                ) : (
                  <Copy className="h-3 w-3" aria-hidden="true" />
                )}
              </Button>
            )}
          </div>

          {hostURL && hostPort && (
            <div className="flex items-center justify-between gap-2 rounded border border-border bg-background px-3 py-2">
              <span className="truncate font-mono text-[11px] text-muted">
                {hostURL}
              </span>
              {canEdit && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => void copyUrl("host", "localhost", hostPort)}
                >
                  {copiedKey === "host" ? (
                    <Check className="h-3 w-3" aria-hidden="true" />
                  ) : (
                    <Copy className="h-3 w-3" aria-hidden="true" />
                  )}
                </Button>
              )}
            </div>
          )}
        </div>

        {flushMutation.error && (
          <Alert variant="error">
            {getApiErrorMessage(flushMutation.error)}
          </Alert>
        )}
      </div>

      <ConfirmTypeModal
        open={flushOpen}
        title={`Flush all keys in ${workloadName}`}
        description="This will execute FLUSHALL and permanently delete every key across all databases in this Redis instance."
        confirmText={workloadName}
        confirmLabel="Flush all keys"
        loading={flushMutation.isPending}
        onClose={() => setFlushOpen(false)}
        onConfirm={async () => {
          await flushMutation.mutateAsync();
          setFlushOpen(false);
        }}
      />
    </section>
  );
}
