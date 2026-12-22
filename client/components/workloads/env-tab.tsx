"use client";

import { Eye, EyeOff, Trash2 } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmTypeModal } from "@/components/ui/confirm-type-modal";
import { getApiErrorMessage } from "@/lib/api";
import {
  useDeleteEnvMutation,
  useRecreateWorkloadMutation,
  useRevealEnvMutation,
  useSetEnvMutation,
} from "@/lib/queries";
import type {
  EnvVarInput,
  EnvVarView,
  InfraSpec,
  WorkloadVolumeMount,
} from "@/lib/types";

interface EnvTabProps {
  workloadId: string;
  workloadName: string;
  spec?: InfraSpec;
  volumes?: WorkloadVolumeMount[];
  env: EnvVarView[];
  canEdit: boolean;
}

export function EnvTab({
  workloadId,
  workloadName,
  spec,
  volumes,
  env,
  canEdit,
}: EnvTabProps) {
  const setEnv = useSetEnvMutation(workloadId);
  const deleteEnv = useDeleteEnvMutation(workloadId);
  const revealEnv = useRevealEnvMutation(workloadId);
  const recreate = useRecreateWorkloadMutation(workloadId);

  const [key, setKey] = useState("");
  const [value, setValue] = useState("");
  const [isSecret, setIsSecret] = useState(true);
  const [revealed, setRevealed] = useState<Record<string, string>>({});
  const [editingKey, setEditingKey] = useState<string | null>(null);
  const [editValue, setEditValue] = useState("");
  const [editLoadingKey, setEditLoadingKey] = useState<string | null>(null);
  const [localError, setLocalError] = useState<string | null>(null);
  const [pendingDestructive, setPendingDestructive] =
    useState<EnvVarInput | null>(null);

  async function saveVar(entry: EnvVarInput, resetVolumes: boolean) {
    await setEnv.mutateAsync([entry]);
    if (resetVolumes) {
      await recreate.mutateAsync({ resetVolumes: true });
    }
    if (entry.is_secret && entry.key in revealed) {
      setRevealed((prev) => ({ ...prev, [entry.key]: entry.value }));
    }
    setKey("");
    setValue("");
    setEditingKey(null);
    setEditValue("");
    setPendingDestructive(null);
  }

  function submitEntry(entry: EnvVarInput) {
    const fieldSpec = spec?.env_fields.find((f) => f.key === entry.key);
    const hasVolumes = Boolean(volumes && volumes.length > 0);
    if (fieldSpec?.requires_volume_reset && hasVolumes) {
      setPendingDestructive(entry);
      return;
    }
    void saveVar(entry, false).catch(() => {
      // shown via setEnv.error
    });
  }

  function handleAdd(e: FormEvent) {
    e.preventDefault();
    setLocalError(null);
    const trimmedKey = key.trim();
    if (!trimmedKey) {
      setLocalError("Key is required.");
      return;
    }
    submitEntry({ key: trimmedKey, value, is_secret: isSecret });
  }

  async function startInlineEdit(v: EnvVarView) {
    setLocalError(null);
    if (!v.is_secret) {
      setEditingKey(v.key);
      setEditValue(v.value);
      return;
    }
    if (v.key in revealed) {
      setEditingKey(v.key);
      setEditValue(revealed[v.key]);
      return;
    }
    // Count editing a hidden secret as an audited reveal.
    setEditLoadingKey(v.key);
    try {
      const res = await revealEnv.mutateAsync(v.key);
      setRevealed((prev) => ({ ...prev, [v.key]: res.value }));
      setEditingKey(v.key);
      setEditValue(res.value);
    } catch {
      // shown via revealEnv.error
    } finally {
      setEditLoadingKey(null);
    }
  }

  async function handleReveal(envKey: string) {
    if (envKey in revealed) {
      setRevealed((prev) => {
        const next = { ...prev };
        delete next[envKey];
        return next;
      });
      return;
    }
    const res = await revealEnv.mutateAsync(envKey);
    setRevealed((prev) => ({ ...prev, [envKey]: res.value }));
  }

  const errorMessage =
    localError ??
    (setEnv.error
      ? getApiErrorMessage(setEnv.error)
      : recreate.error
        ? getApiErrorMessage(recreate.error)
        : revealEnv.error
          ? getApiErrorMessage(revealEnv.error)
          : deleteEnv.error
            ? getApiErrorMessage(deleteEnv.error)
            : null);

  return (
    <div className="space-y-4">
      {canEdit && (
        <form
          onSubmit={handleAdd}
          className="flex flex-col gap-2.5 rounded-md border border-border bg-surface p-3.5 sm:flex-row sm:items-end"
        >
          <div className="space-y-1 sm:w-48">
            <label htmlFor="env-key" className="block text-[11px] text-subtle">
              Key
            </label>
            <input
              id="env-key"
              type="text"
              value={key}
              onChange={(e) => {
                setKey(e.target.value);
                setLocalError(null);
              }}
              placeholder="DATABASE_URL"
              className="h-8 w-full rounded-md border border-border bg-background px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
            />
          </div>
          <div className="flex-1 space-y-1">
            <label htmlFor="env-val" className="block text-[11px] text-subtle">
              Value
            </label>
            <input
              id="env-val"
              type={isSecret ? "password" : "text"}
              value={value}
              onChange={(e) => setValue(e.target.value)}
              placeholder="value"
              className="h-8 w-full rounded-md border border-border bg-background px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
            />
          </div>
          <label className="inline-flex h-8 items-center gap-2 px-1 text-xs text-muted cursor-pointer">
            <input
              type="checkbox"
              checked={isSecret}
              onChange={(e) => setIsSecret(e.target.checked)}
              className="accent-zinc-300"
            />
            Secret
          </label>
          <Button type="submit" size="sm" loading={setEnv.isPending}>
            Save var
          </Button>
        </form>
      )}

      {errorMessage && <Alert variant="error">{errorMessage}</Alert>}

      {env.length === 0 ? (
        <div className="rounded-md border border-border bg-surface px-4 py-8 text-center text-xs text-subtle">
          No environment variables configured.
        </div>
      ) : (
        <div className="overflow-x-auto rounded-md border border-border bg-surface">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-border bg-background text-[11px] text-subtle">
              <tr>
                <th className="px-4 py-2.5 font-medium">Key</th>
                <th className="px-4 py-2.5 font-medium">Value</th>
                <th className="px-4 py-2.5 font-medium">Type</th>
                {canEdit && (
                  <th className="px-4 py-2.5 text-right font-medium">
                    Actions
                  </th>
                )}
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {env.map((v) => {
                const isRevealed = v.key in revealed;
                const isEditing = editingKey === v.key;
                return (
                  <tr key={v.key}>
                    <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[11px] text-foreground">
                      {v.key}
                    </td>
                    <td className="max-w-[300px] px-4 py-2.5 font-mono text-[11px] text-muted">
                      {isEditing ? (
                        <input
                          type="text"
                          autoFocus
                          value={editValue}
                          onChange={(e) => setEditValue(e.target.value)}
                          onKeyDown={(e) => {
                            if (e.key === "Escape") {
                              setEditingKey(null);
                              setEditValue("");
                            } else if (e.key === "Enter") {
                              e.preventDefault();
                              submitEntry({
                                key: v.key,
                                value: editValue,
                                is_secret: v.is_secret,
                              });
                            }
                          }}
                          className="h-7 w-full min-w-[180px] rounded border border-border-strong bg-background px-2 font-mono text-[11px] text-foreground focus:outline-none"
                        />
                      ) : (
                        <span className="block truncate">
                          {v.is_secret
                            ? isRevealed
                              ? revealed[v.key]
                              : v.value
                            : v.value}
                        </span>
                      )}
                    </td>
                    <td className="whitespace-nowrap px-4 py-2.5">
                      <Badge>{v.is_secret ? "secret" : "plain"}</Badge>
                    </td>
                    {canEdit && (
                      <td className="whitespace-nowrap px-4 py-2.5 text-right">
                        {isEditing ? (
                          <div className="inline-flex items-center gap-1">
                            <Button
                              size="sm"
                              loading={setEnv.isPending}
                              onClick={() =>
                                submitEntry({
                                  key: v.key,
                                  value: editValue,
                                  is_secret: v.is_secret,
                                })
                              }
                            >
                              Save
                            </Button>
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => {
                                setEditingKey(null);
                                setEditValue("");
                              }}
                            >
                              Cancel
                            </Button>
                          </div>
                        ) : (
                          <div className="inline-flex items-center gap-1">
                            <Button
                              variant="ghost"
                              size="sm"
                              loading={editLoadingKey === v.key}
                              onClick={() => void startInlineEdit(v)}
                            >
                              Edit
                            </Button>
                            {v.is_secret && (
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() => handleReveal(v.key)}
                              >
                                {isRevealed ? (
                                  <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
                                ) : (
                                  <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                                )}
                                {isRevealed ? "Hide" : "Reveal"}
                              </Button>
                            )}
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => deleteEnv.mutate(v.key)}
                            >
                              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                            </Button>
                          </div>
                        )}
                      </td>
                    )}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      <ConfirmTypeModal
        open={Boolean(pendingDestructive)}
        title="Volume will be wiped and remade"
        description={`Changing ${pendingDestructive?.key ?? ""} on ${spec?.name ?? workloadName} requires recreating the persistent volume(s) (${(volumes ?? []).map((v) => v.docker_volume_name || v.name).join(", ")}). All existing data inside this instance will be permanently deleted.`}
        confirmText={workloadName}
        confirmLabel="Wipe volume & apply"
        loading={setEnv.isPending || recreate.isPending}
        onClose={() => setPendingDestructive(null)}
        onConfirm={async () => {
          if (!pendingDestructive) return;
          await saveVar(pendingDestructive, true);
        }}
      />
    </div>
  );
}
