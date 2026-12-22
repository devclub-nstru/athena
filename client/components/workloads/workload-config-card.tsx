"use client";

import { useEffect, useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { getApiErrorMessage } from "@/lib/api";
import { useUpdateWorkloadMutation } from "@/lib/queries";
import type { InfraSpec, Workload, WorkloadPort } from "@/lib/types";

interface WorkloadConfigCardProps {
  workload: Workload;
  ports: WorkloadPort[];
  matchedSpec?: InfraSpec;
  canEdit: boolean;
}

export function WorkloadConfigCard({
  workload,
  ports,
  matchedSpec,
  canEdit,
}: WorkloadConfigCardProps) {
  const updateMutation = useUpdateWorkloadMutation(workload.id);
  const firstPort = ports[0];
  const firstHostPortStr = firstPort?.host_port
    ? String(firstPort.host_port)
    : "";

  const [imageDraft, setImageDraft] = useState(workload.image);
  const [hostPortDraft, setHostPortDraft] = useState(firstHostPortStr);

  // Sync only when the primitive server values actually change (not on every poll array ref).
  useEffect(() => {
    setImageDraft(workload.image);
  }, [workload.image]);

  useEffect(() => {
    setHostPortDraft(firstHostPortStr);
  }, [firstHostPortStr]);

  return (
    <section className="rounded-md border border-border bg-surface">
      <div className="border-b border-border px-4 py-2.5">
        <h2 className="text-xs font-medium text-foreground">Configuration</h2>
      </div>

      <dl className="divide-y divide-border text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
          <dt className="text-subtle">Image</dt>
          <dd className="flex items-center gap-2">
            {canEdit && !matchedSpec ? (
              <>
                <input
                  type="text"
                  value={imageDraft}
                  onChange={(e) => setImageDraft(e.target.value)}
                  className="h-7 w-48 rounded border border-border bg-background px-2 font-mono text-[11px] text-foreground focus:border-border-strong focus:outline-none"
                />
                <Button
                  size="sm"
                  variant="secondary"
                  loading={updateMutation.isPending}
                  onClick={() =>
                    updateMutation.mutate({ image: imageDraft.trim() })
                  }
                >
                  Save
                </Button>
              </>
            ) : (
              <span className="font-mono text-[11px] text-foreground">
                {workload.image}
              </span>
            )}
          </dd>
        </div>

        <div className="flex items-start justify-between gap-4 px-4 py-3">
          <dt className="text-subtle">Ports</dt>
          <dd className="text-right font-mono text-[11px] text-foreground">
            {ports.length === 0 ? (
              <span className="text-subtle">none</span>
            ) : canEdit && ports.length === 1 && firstPort ? (
              <div className="flex items-center gap-1.5">
                <input
                  type="number"
                  min={1}
                  max={65535}
                  value={hostPortDraft}
                  onChange={(e) => setHostPortDraft(e.target.value)}
                  placeholder="internal"
                  className="h-7 w-20 rounded border border-border bg-background px-2 font-mono text-[11px] text-foreground focus:border-border-strong focus:outline-none"
                />
                <span className="text-subtle">
                  → {firstPort.container_port}/{firstPort.protocol}
                </span>
                <Button
                  size="sm"
                  variant="secondary"
                  loading={updateMutation.isPending}
                  onClick={() => {
                    const hp = hostPortDraft.trim()
                      ? Number.parseInt(hostPortDraft, 10)
                      : null;
                    updateMutation.mutate({
                      ports: [
                        {
                          container_port: firstPort.container_port,
                          host_port: hp && !Number.isNaN(hp) ? hp : null,
                          protocol: firstPort.protocol,
                        },
                      ],
                    });
                  }}
                >
                  Save
                </Button>
              </div>
            ) : (
              ports.map((p, i) => (
                <div key={p.id ?? i}>
                  {p.host_port ? `${p.host_port} → ` : ""}
                  {p.container_port}/{p.protocol}
                </div>
              ))
            )}
          </dd>
        </div>

        <div className="flex items-start justify-between gap-4 px-4 py-3">
          <dt className="text-subtle">Volumes</dt>
          <dd className="text-right font-mono text-[11px] text-foreground">
            {!workload.volumes || workload.volumes.length === 0 ? (
              <span className="text-subtle">none</span>
            ) : (
              workload.volumes.map((v) => (
                <div key={v.name}>
                  {v.docker_volume_name || v.name} →{" "}
                  <span className="text-muted">{v.container_path}</span>
                </div>
              ))
            )}
          </dd>
        </div>
      </dl>

      {updateMutation.error && (
        <div className="border-t border-border p-3">
          <Alert variant="error">
            {getApiErrorMessage(updateMutation.error)}
          </Alert>
        </div>
      )}
    </section>
  );
}
