"use client";

import { Database, Plus, Trash2 } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmTypeModal } from "@/components/ui/confirm-type-modal";
import { Skeleton } from "@/components/ui/skeleton";
import { getApiErrorMessage } from "@/lib/api";
import {
  useCreatePostgresDatabaseMutation,
  useDropPostgresDatabaseMutation,
  usePostgresDatabasesQuery,
} from "@/lib/queries";

interface DatabasesCardProps {
  workloadId: string;
  isRunning: boolean;
  canEdit: boolean;
}

export function DatabasesCard({
  workloadId,
  isRunning,
  canEdit,
}: DatabasesCardProps) {
  const dbsQuery = usePostgresDatabasesQuery(workloadId, isRunning);
  const createDB = useCreatePostgresDatabaseMutation(workloadId);
  const dropDB = useDropPostgresDatabaseMutation(workloadId);

  const [name, setName] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);
  const [pendingDrop, setPendingDrop] = useState<string | null>(null);

  async function handleCreate(e: FormEvent) {
    e.preventDefault();
    setLocalError(null);
    const trimmed = name.trim();
    if (!/^[a-zA-Z_][a-zA-Z0-9_]{0,62}$/.test(trimmed)) {
      setLocalError(
        "Use letters, numbers, and underscores (must start with a letter or _)."
      );
      return;
    }
    try {
      await createDB.mutateAsync(trimmed);
      setName("");
    } catch {
      // shown via createDB.error
    }
  }

  const databases = dbsQuery.data?.databases ?? [];
  const protectedSet = new Set(
    dbsQuery.data?.protected_databases ?? ["postgres"]
  );
  const errorMessage =
    localError ??
    (createDB.error
      ? getApiErrorMessage(createDB.error)
      : dropDB.error
        ? getApiErrorMessage(dropDB.error)
        : null);

  return (
    <section className="rounded-md border border-border bg-surface">
      <div className="flex items-center justify-between border-b border-border px-4 py-2.5">
        <div className="flex items-center gap-2">
          <Database className="h-3.5 w-3.5 text-subtle" aria-hidden="true" />
          <h2 className="text-xs font-medium text-foreground">Databases</h2>
        </div>
        {isRunning && (
          <span className="font-mono text-[11px] text-subtle">
            {databases.length}
          </span>
        )}
      </div>

      <div className="space-y-3 p-4">
        {!isRunning ? (
          <p className="text-xs text-subtle">
            Start this PostgreSQL instance to list, create, or drop databases.
          </p>
        ) : dbsQuery.isLoading ? (
          <div className="space-y-1.5">
            <Skeleton className="h-7 w-full" />
            <Skeleton className="h-7 w-full" />
          </div>
        ) : dbsQuery.isError ? (
          <Alert variant="error">{getApiErrorMessage(dbsQuery.error)}</Alert>
        ) : (
          <ul className="divide-y divide-border rounded border border-border bg-background">
            {databases.map((db) => (
              <li
                key={db}
                className="flex items-center justify-between gap-2 px-3 py-2 font-mono text-[11px]"
              >
                <span className="text-foreground">{db}</span>
                {canEdit && !protectedSet.has(db) && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setPendingDrop(db)}
                  >
                    <Trash2 className="h-3 w-3" aria-hidden="true" />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}

        {canEdit && isRunning && (
          <form onSubmit={handleCreate} className="flex items-center gap-2">
            <input
              type="text"
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                setLocalError(null);
              }}
              placeholder="new_database"
              className="h-8 flex-1 rounded-md border border-border bg-background px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
            />
            <Button type="submit" size="sm" loading={createDB.isPending}>
              <Plus className="h-3 w-3" aria-hidden="true" />
              Create DB
            </Button>
          </form>
        )}

        {errorMessage && <Alert variant="error">{errorMessage}</Alert>}
      </div>

      <ConfirmTypeModal
        open={Boolean(pendingDrop)}
        title={`Drop database ${pendingDrop ?? ""}`}
        description={`This will terminate active connections and permanently drop database "${pendingDrop ?? ""}" along with all of its tables and data.`}
        confirmText={pendingDrop ?? ""}
        confirmLabel="Drop database"
        loading={dropDB.isPending}
        onClose={() => setPendingDrop(null)}
        onConfirm={async () => {
          if (!pendingDrop) return;
          await dropDB.mutateAsync(pendingDrop);
          setPendingDrop(null);
        }}
      />
    </section>
  );
}
