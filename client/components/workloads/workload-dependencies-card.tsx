"use client";

import { useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { WorkloadStatusBadge } from "@/components/workloads/status-badge";
import { getApiErrorMessage } from "@/lib/api";
import { useSetDependenciesMutation } from "@/lib/queries";
import type { Workload } from "@/lib/types";

interface WorkloadDependenciesCardProps {
  workloadId: string;
  currentDeps: string[];
  otherWorkloads: Workload[];
  canEdit: boolean;
}

export function WorkloadDependenciesCard({
  workloadId,
  currentDeps,
  otherWorkloads,
  canEdit,
}: WorkloadDependenciesCardProps) {
  const depsMutation = useSetDependenciesMutation(workloadId);
  const [selectedDeps, setSelectedDeps] = useState<string[] | null>(null);
  const activeDeps = selectedDeps ?? currentDeps;

  return (
    <section className="space-y-3 rounded-md border border-border bg-surface p-4">
      <h2 className="text-xs font-medium text-foreground">Depends on</h2>
      {otherWorkloads.length === 0 ? (
        <p className="text-xs text-subtle">No other workloads exist yet.</p>
      ) : (
        <div className="space-y-1.5">
          {otherWorkloads.map((w) => {
            const checked = activeDeps.includes(w.id);
            return (
              <label
                key={w.id}
                className="flex cursor-pointer items-center justify-between gap-2 rounded border border-border bg-background px-3 py-2 text-xs"
              >
                <span className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    disabled={!canEdit}
                    checked={checked}
                    onChange={(e) => {
                      const next = e.target.checked
                        ? [...activeDeps, w.id]
                        : activeDeps.filter((id) => id !== w.id);
                      setSelectedDeps(next);
                    }}
                    className="accent-zinc-300"
                  />
                  <span className="text-foreground">{w.name}</span>
                  <Badge>{w.kind}</Badge>
                </span>
                <WorkloadStatusBadge status={w.status} />
              </label>
            );
          })}
        </div>
      )}

      {depsMutation.error && (
        <Alert variant="error">{getApiErrorMessage(depsMutation.error)}</Alert>
      )}

      {canEdit && otherWorkloads.length > 0 && (
        <Button
          size="sm"
          loading={depsMutation.isPending}
          onClick={async () => {
            await depsMutation.mutateAsync(activeDeps);
            setSelectedDeps(null);
          }}
        >
          Save dependencies
        </Button>
      )}
    </section>
  );
}
