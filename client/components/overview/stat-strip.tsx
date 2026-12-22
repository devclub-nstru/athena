import { formatBytes, formatPercent } from "@/lib/format";
import type { DockerSummary, HostMetrics } from "@/lib/types";

interface StatStripProps {
  host: HostMetrics;
  docker: DockerSummary;
}

export function StatStrip({ host, docker }: StatStripProps) {
  const tiles = [
    {
      label: "CPU",
      value: formatPercent(host.cpu_percent),
      detail: `${host.cpu_cores} cores`,
      barPercent: Math.min(100, host.cpu_percent),
    },
    {
      label: "Memory",
      value: formatPercent(host.memory_percent),
      detail: `${formatBytes(host.memory_used_bytes)} / ${formatBytes(host.memory_total_bytes)}`,
      barPercent: Math.min(100, host.memory_percent),
    },
    {
      label: "Storage",
      value: formatPercent(host.disk_percent),
      detail: `${formatBytes(host.disk_used_bytes)} / ${formatBytes(host.disk_total_bytes)}`,
      barPercent: Math.min(100, host.disk_percent),
    },
    {
      label: "Containers",
      value: docker.available
        ? `${docker.running_containers} / ${docker.total_containers}`
        : "Offline",
      detail: docker.available
        ? `${docker.managed_count} managed · ${docker.unmanaged_count} unmanaged`
        : "Docker daemon unreachable",
      barPercent:
        docker.available && docker.total_containers > 0
          ? (docker.running_containers / docker.total_containers) * 100
          : 0,
    },
  ];

  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
      {tiles.map((tile) => (
        <div
          key={tile.label}
          className="rounded-md border border-border bg-surface p-4"
        >
          <p className="text-[11px] font-medium text-subtle">{tile.label}</p>
          <p className="mt-1.5 font-mono text-xl font-medium tracking-tight text-foreground">
            {tile.value}
          </p>
          <p className="mt-1 truncate font-mono text-[11px] text-subtle">
            {tile.detail}
          </p>
          <div className="mt-3 h-1 w-full overflow-hidden rounded-full bg-background">
            <div
              className="h-full rounded-full bg-zinc-400 transition-all duration-300"
              style={{ width: `${tile.barPercent}%` }}
            />
          </div>
        </div>
      ))}
    </div>
  );
}
