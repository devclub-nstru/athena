"use client";

import { useMemo, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { formatBytes, formatPercent } from "@/lib/format";
import type { DockerSummary } from "@/lib/types";

type FilterMode = "all" | "managed" | "unmanaged";
type SortKey = "memory" | "cpu";

export function ContainersTable({ docker }: { docker: DockerSummary }) {
  const [filter, setFilter] = useState<FilterMode>("all");
  const [sortBy, setSortBy] = useState<SortKey>("memory");

  const filtered = useMemo(() => {
    const list = docker.containers.filter((ct) => {
      if (filter === "managed") return ct.managed;
      if (filter === "unmanaged") return !ct.managed;
      return true;
    });
    return [...list].sort((a, b) =>
      sortBy === "cpu"
        ? b.cpu_percent - a.cpu_percent
        : b.memory_usage_bytes - a.memory_usage_bytes
    );
  }, [docker.containers, filter, sortBy]);

  const filterTabs: { id: FilterMode; label: string; count: number }[] = [
    { id: "all", label: "All", count: docker.total_containers },
    { id: "managed", label: "Managed", count: docker.managed_count },
    { id: "unmanaged", label: "Unmanaged", count: docker.unmanaged_count },
  ];

  return (
    <section className="rounded-md border border-border bg-surface">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 py-3">
        <div>
          <h2 className="text-xs font-medium text-foreground">
            Docker containers
          </h2>
          <p className="text-[11px] text-subtle">
            Live stats across managed and unmanaged containers
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="flex rounded-md border border-border bg-background p-0.5 text-[11px]">
            {filterTabs.map((tab) => {
              const active = filter === tab.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  onClick={() => setFilter(tab.id)}
                  className={[
                    "rounded px-2.5 py-1 transition-colors cursor-pointer",
                    active
                      ? "bg-surface-elevated text-foreground"
                      : "text-subtle hover:text-foreground",
                  ].join(" ")}
                >
                  {tab.label} ({tab.count})
                </button>
              );
            })}
          </div>

          <div className="flex rounded-md border border-border bg-background p-0.5 text-[11px]">
            {(["memory", "cpu"] as SortKey[]).map((key) => {
              const active = sortBy === key;
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => setSortBy(key)}
                  className={[
                    "rounded px-2 py-1 capitalize transition-colors cursor-pointer",
                    active
                      ? "bg-surface-elevated text-foreground"
                      : "text-subtle hover:text-foreground",
                  ].join(" ")}
                >
                  {key}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {!docker.available ? (
        <div className="px-4 py-10 text-center text-xs text-subtle">
          Docker daemon is unreachable. Host metrics above are still live.
        </div>
      ) : filtered.length === 0 ? (
        <div className="px-4 py-10 text-center text-xs text-subtle">
          No containers in this view.
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-border bg-background text-[11px] text-subtle">
              <tr>
                <th className="px-4 py-2.5 font-medium">Container</th>
                <th className="px-4 py-2.5 font-medium">Image</th>
                <th className="px-4 py-2.5 font-medium">State</th>
                <th className="px-4 py-2.5 text-right font-medium">CPU</th>
                <th className="px-4 py-2.5 text-right font-medium">Memory</th>
                <th className="px-4 py-2.5 text-right font-medium">
                  Net RX / TX
                </th>
                <th className="px-4 py-2.5 text-right font-medium">
                  Disk R / W
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {filtered.map((ct) => {
                const memPct =
                  ct.memory_limit_bytes > 0
                    ? Math.min(
                        100,
                        (ct.memory_usage_bytes / ct.memory_limit_bytes) * 100
                      )
                    : 0;
                const dotColor =
                  ct.state === "running" && ct.health_status !== "unhealthy"
                    ? "bg-emerald-500"
                    : ct.health_status === "unhealthy"
                      ? "bg-red-500"
                      : "bg-zinc-600";

                return (
                  <tr
                    key={ct.id}
                    className="transition-colors hover:bg-surface-elevated/40"
                  >
                    <td className="px-4 py-2.5">
                      <div className="flex items-center gap-2">
                        <span className="font-mono text-[11px] font-medium text-foreground">
                          {ct.name || ct.id.slice(0, 12)}
                        </span>
                        <Badge
                          className={
                            ct.managed
                              ? "border-emerald-900/60 bg-emerald-950/30 text-emerald-300"
                              : "border-border text-subtle"
                          }
                        >
                          {ct.managed ? "managed" : "unmanaged"}
                        </Badge>
                      </div>
                      <p className="mt-0.5 font-mono text-[10px] text-subtle">
                        {ct.id.slice(0, 12)}
                        {ct.workload_name ? ` · ${ct.workload_name}` : ""}
                      </p>
                    </td>
                    <td className="max-w-[200px] truncate px-4 py-2.5 font-mono text-[11px] text-muted">
                      {ct.image}
                    </td>
                    <td className="whitespace-nowrap px-4 py-2.5">
                      <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-muted">
                        <span
                          className={`h-1.5 w-1.5 rounded-full ${dotColor}`}
                          aria-hidden="true"
                        />
                        {ct.state}
                        {ct.health_status !== "none"
                          ? ` (${ct.health_status})`
                          : ""}
                      </span>
                    </td>
                    <td className="whitespace-nowrap px-4 py-2.5 text-right font-mono text-[11px] text-foreground">
                      {ct.state === "running"
                        ? formatPercent(ct.cpu_percent)
                        : "—"}
                    </td>
                    <td className="whitespace-nowrap px-4 py-2.5 text-right">
                      {ct.state === "running" ? (
                        <div className="inline-flex flex-col items-end gap-1">
                          <span className="font-mono text-[11px] text-foreground">
                            {formatBytes(ct.memory_usage_bytes)}
                          </span>
                          <div className="h-1 w-16 overflow-hidden rounded-full bg-background">
                            <div
                              className="h-full rounded-full bg-zinc-400"
                              style={{ width: `${memPct}%` }}
                            />
                          </div>
                        </div>
                      ) : (
                        <span className="font-mono text-[11px] text-subtle">
                          —
                        </span>
                      )}
                    </td>
                    <td className="whitespace-nowrap px-4 py-2.5 text-right font-mono text-[11px] text-muted">
                      {ct.state === "running"
                        ? `${formatBytes(ct.net_rx_bytes)} / ${formatBytes(ct.net_tx_bytes)}`
                        : "—"}
                    </td>
                    <td className="whitespace-nowrap px-4 py-2.5 text-right font-mono text-[11px] text-muted">
                      {ct.state === "running"
                        ? `${formatBytes(ct.block_read_bytes)} / ${formatBytes(ct.block_write_bytes)}`
                        : "—"}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
