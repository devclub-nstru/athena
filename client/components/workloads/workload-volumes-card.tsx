"use client";

import { Trash2 } from "lucide-react";
import { useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { getApiErrorMessage } from "@/lib/api";
import { useUpdateWorkloadMutation } from "@/lib/queries";
import type { InfraSpec, Workload } from "@/lib/types";

interface WorkloadVolumesCardProps {
  workload: Workload;
  matchedSpec?: InfraSpec;
  canEdit: boolean;
  onRequestResetVolumes: () => void;
}

export function WorkloadVolumesCard({
  workload,
  matchedSpec,
  canEdit,
  onRequestResetVolumes,
}: WorkloadVolumesCardProps) {
  const updateMutation = useUpdateWorkloadMutation(workload.id);
  const [volNameDraft, setVolNameDraft] = useState("");
  const [volPathDraft, setVolPathDraft] = useState("");
  const volumes = workload.volumes ?? [];

  return (
    <section className="rounded-md border border-border bg-surface">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
        <h2 className="text-xs font-medium text-foreground">
          Persistent volumes
        </h2>
        {canEdit && volumes.length > 0 && (
          <Button variant="danger" size="sm" onClick={onRequestResetVolumes}>
            Wipe &amp; reset
          </Button>
        )}
      </div>

      <div className="space-y-3 p-4">
        {volumes.length === 0 ? (
          <p className="text-xs text-subtle">No persistent volumes mounted.</p>
        ) : (
          <ul className="divide-y divide-border rounded border border-border bg-background font-mono text-[11px]">
            {volumes.map((v) => (
              <li
                key={v.name}
                className="flex flex-wrap items-center justify-between gap-2 px-3 py-2"
              >
                <div>
                  <span className="text-foreground">
                    {v.docker_volume_name || v.name}
                  </span>
                  <span className="ml-2 text-subtle">→ {v.container_path}</span>
                </div>
                {canEdit && !matchedSpec && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      updateMutation.mutate({
                        volumes: volumes.filter((x) => x.name !== v.name),
                      })
                    }
                  >
                    <Trash2 className="h-3 w-3" aria-hidden="true" />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}

        {canEdit && !matchedSpec && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const name = volNameDraft.trim();
              const container_path = volPathDraft.trim();
              if (!name || !container_path.startsWith("/")) return;
              updateMutation.mutate(
                {
                  volumes: [...volumes, { name, container_path }],
                },
                {
                  onSuccess: () => {
                    setVolNameDraft("");
                    setVolPathDraft("");
                  },
                }
              );
            }}
            className="flex flex-wrap items-center gap-2"
          >
            <input
              type="text"
              value={volNameDraft}
              onChange={(e) => setVolNameDraft(e.target.value)}
              placeholder="data"
              className="h-8 w-24 rounded-md border border-border bg-background px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
            />
            <input
              type="text"
              value={volPathDraft}
              onChange={(e) => setVolPathDraft(e.target.value)}
              placeholder="/var/lib/data"
              className="h-8 min-w-[140px] flex-1 rounded-md border border-border bg-background px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
            />
            <Button
              type="submit"
              variant="secondary"
              size="sm"
              loading={updateMutation.isPending}
            >
              Add
            </Button>
          </form>
        )}

        {matchedSpec && (
          <p className="text-[11px] text-subtle">
            Mount path is managed by the{" "}
            <span className="font-mono">{matchedSpec.id}</span> spec. Use Wipe
            &amp; reset to re-initialize from scratch.
          </p>
        )}

        {updateMutation.error && (
          <Alert variant="error">
            {getApiErrorMessage(updateMutation.error)}
          </Alert>
        )}
      </div>
    </section>
  );
}
