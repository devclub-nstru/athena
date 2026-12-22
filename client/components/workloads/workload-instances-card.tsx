"use client";

import type { WorkloadInstance } from "@/lib/types";

interface WorkloadInstancesCardProps {
  instances: WorkloadInstance[];
  desiredReplicas: number;
}

export function WorkloadInstancesCard({
  instances,
  desiredReplicas,
}: WorkloadInstancesCardProps) {
  return (
    <section className="rounded-md border border-border bg-surface">
      <div className="flex items-center justify-between border-b border-border px-4 py-2.5">
        <h2 className="text-xs font-medium text-foreground">Instances</h2>
        <span className="font-mono text-[11px] text-subtle">
          {instances.length} / {desiredReplicas}
        </span>
      </div>

      {instances.length === 0 ? (
        <p className="px-4 py-6 text-xs text-subtle">
          No running container instances yet.
        </p>
      ) : (
        <ul className="divide-y divide-border font-mono text-[11px]">
          {instances.map((inst) => (
            <li
              key={inst.id}
              className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5"
            >
              <div>
                <span className="text-foreground">
                  #{inst.replica_index} {inst.container_name}
                </span>
                <p className="text-[10px] text-subtle">
                  {inst.container_id.slice(0, 12)}
                  {inst.host_ports.length > 0
                    ? ` · ports ${inst.host_ports.join(", ")}`
                    : ""}
                </p>
              </div>
              <span className="text-muted">
                {inst.state}
                {inst.health_status !== "none" ? ` (${inst.health_status})` : ""}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
