import { formatBytes, formatPercent } from "@/lib/format";
import type { DockerSummary, HostMetrics } from "@/lib/types";

interface ResourceDistributionProps {
  host: HostMetrics;
  docker: DockerSummary;
}

interface Segment {
  label: string;
  valueLabel: string;
  percent: number;
  color: string;
}

function AllocationBar({
  title,
  segments,
}: {
  title: string;
  segments: Segment[];
}) {
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="font-medium text-foreground">{title}</span>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-subtle">
          {segments.map((seg) => (
            <span key={seg.label} className="inline-flex items-center gap-1.5">
              <span className={`h-2 w-2 rounded-sm ${seg.color}`} />
              <span>{seg.label}</span>
              <span className="font-mono text-muted">{seg.valueLabel}</span>
            </span>
          ))}
        </div>
      </div>

      <div className="flex h-2.5 w-full overflow-hidden rounded-full bg-background">
        {segments.map((seg) =>
          seg.percent > 0 ? (
            <div
              key={seg.label}
              title={`${seg.label}: ${seg.valueLabel} (${formatPercent(seg.percent)})`}
              className={`h-full transition-all duration-300 ${seg.color}`}
              style={{ width: `${seg.percent}%` }}
            />
          ) : null
        )}
      </div>
    </div>
  );
}

export function ResourceDistribution({
  host,
  docker,
}: ResourceDistributionProps) {
  const memTotal = Math.max(host.memory_total_bytes, 1);
  const managedMem = docker.available ? docker.managed_stats.memory_bytes : 0;
  const unmanagedMem = docker.available
    ? docker.unmanaged_stats.memory_bytes
    : 0;
  const hostOtherMem = Math.max(
    0,
    host.memory_used_bytes - managedMem - unmanagedMem
  );
  const freeMem = Math.max(0, host.memory_total_bytes - host.memory_used_bytes);

  const memSegments: Segment[] = [
    {
      label: "Managed",
      valueLabel: formatBytes(managedMem),
      percent: (managedMem / memTotal) * 100,
      color: "bg-emerald-500/80",
    },
    {
      label: "Unmanaged",
      valueLabel: formatBytes(unmanagedMem),
      percent: (unmanagedMem / memTotal) * 100,
      color: "bg-amber-500/75",
    },
    {
      label: "Host / other",
      valueLabel: formatBytes(hostOtherMem),
      percent: (hostOtherMem / memTotal) * 100,
      color: "bg-zinc-600",
    },
    {
      label: "Available",
      valueLabel: formatBytes(freeMem),
      percent: (freeMem / memTotal) * 100,
      color: "bg-zinc-900",
    },
  ];

  // Docker CPU % is normalized per core (can exceed 100% across cores); normalize against host cores.
  const coreCapacity = Math.max(host.cpu_cores * 100, 100);
  const managedCPUPct = docker.available
    ? (docker.managed_stats.cpu_percent / coreCapacity) * 100
    : 0;
  const unmanagedCPUPct = docker.available
    ? (docker.unmanaged_stats.cpu_percent / coreCapacity) * 100
    : 0;
  const hostOtherCPUPct = Math.max(
    0,
    host.cpu_percent - managedCPUPct - unmanagedCPUPct
  );
  const idleCPUPct = Math.max(0, 100 - host.cpu_percent);

  const cpuSegments: Segment[] = [
    {
      label: "Managed",
      valueLabel: formatPercent(managedCPUPct),
      percent: managedCPUPct,
      color: "bg-emerald-500/80",
    },
    {
      label: "Unmanaged",
      valueLabel: formatPercent(unmanagedCPUPct),
      percent: unmanagedCPUPct,
      color: "bg-amber-500/75",
    },
    {
      label: "Host / other",
      valueLabel: formatPercent(hostOtherCPUPct),
      percent: hostOtherCPUPct,
      color: "bg-zinc-600",
    },
    {
      label: "Idle",
      valueLabel: formatPercent(idleCPUPct),
      percent: idleCPUPct,
      color: "bg-zinc-900",
    },
  ];

  return (
    <section className="space-y-5 rounded-md border border-border bg-surface p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-xs font-medium text-foreground">
            Resource distribution
          </h2>
          <p className="text-[11px] text-subtle">
            Athena-managed workloads vs unmanaged Docker containers vs host
          </p>
        </div>
        {docker.available && (
          <span className="font-mono text-[11px] text-subtle">
            Docker {docker.version}
          </span>
        )}
      </div>

      <AllocationBar title="Memory" segments={memSegments} />
      <AllocationBar title="CPU" segments={cpuSegments} />

      {docker.available && (
        <div className="grid grid-cols-2 gap-3 border-t border-border pt-3.5 text-[11px] sm:grid-cols-4">
          <div>
            <p className="text-subtle">Docker combined mem</p>
            <p className="mt-0.5 font-mono text-foreground">
              {formatBytes(docker.combined_stats.memory_bytes)}
            </p>
          </div>
          <div>
            <p className="text-subtle">Docker combined CPU</p>
            <p className="mt-0.5 font-mono text-foreground">
              {formatPercent(docker.combined_stats.cpu_percent)}
            </p>
          </div>
          <div>
            <p className="text-subtle">Docker Net RX / TX</p>
            <p className="mt-0.5 font-mono text-foreground">
              {formatBytes(docker.combined_stats.net_rx_bytes)} /{" "}
              {formatBytes(docker.combined_stats.net_tx_bytes)}
            </p>
          </div>
          <div>
            <p className="text-subtle">Docker Disk R / W</p>
            <p className="mt-0.5 font-mono text-foreground">
              {formatBytes(docker.combined_stats.block_read_bytes)} /{" "}
              {formatBytes(docker.combined_stats.block_write_bytes)}
            </p>
          </div>
        </div>
      )}
    </section>
  );
}
