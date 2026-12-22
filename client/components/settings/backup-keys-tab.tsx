"use client";

import { Check, Copy, Download } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { getApiErrorMessage } from "@/lib/api";
import {
  useBackupKeysQuery,
  useCreateBackupKeyMutation,
  useRevokeBackupKeyMutation,
} from "@/lib/queries";
import type { CreateBackupKeyResponse } from "@/lib/types";

const MAX_ACTIVE_KEYS = 2;

function isActiveKey(k: { revoked_at?: string; expires_at?: string }): boolean {
  if (k.revoked_at) return false;
  if (k.expires_at && new Date(k.expires_at).getTime() <= Date.now()) {
    return false;
  }
  return true;
}

export function BackupKeysTab() {
  const keysQuery = useBackupKeysQuery(true);
  const createKey = useCreateBackupKeyMutation();
  const revokeKey = useRevokeBackupKeyMutation();

  const [name, setName] = useState("");
  const [expiresIn, setExpiresIn] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);
  const [created, setCreated] = useState<CreateBackupKeyResponse | null>(null);
  const [copied, setCopied] = useState(false);

  const keys = keysQuery.data?.keys ?? [];
  const activeCount = keys.filter(isActiveKey).length;
  const atLimit = activeCount >= MAX_ACTIVE_KEYS;

  async function handleCreate(e: FormEvent) {
    e.preventDefault();
    setLocalError(null);

    const trimmedName = name.trim();
    if (!trimmedName) {
      setLocalError("Key name is required.");
      return;
    }

    try {
      const res = await createKey.mutateAsync({
        name: trimmedName,
        ...(expiresIn.trim() ? { expires_in: expiresIn.trim() } : {}),
      });
      setCreated(res);
      setName("");
      setExpiresIn("");
    } catch {
      // Displayed via createKey.error
    }
  }

  async function handleCopy(pem: string) {
    await navigator.clipboard.writeText(pem);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  }

  function handleDownload(pem: string, keyName: string) {
    const safe = keyName.toLowerCase().replace(/[^a-z0-9-_]+/g, "-") || "backup";
    const blob = new Blob([pem], { type: "application/x-pem-file" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `athena-${safe}.pem`;
    a.click();
    URL.revokeObjectURL(url);
  }

  const errorMessage =
    localError ?? (createKey.error ? getApiErrorMessage(createKey.error) : null);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <h3 className="text-sm font-medium text-foreground">Backup keys</h3>
          <p className="text-xs text-subtle">
            Signed PEM keys for signing in when Kael is unavailable.
          </p>
        </div>
        <span className="font-mono text-xs text-subtle">
          {activeCount}/{MAX_ACTIVE_KEYS} active
        </span>
      </div>

      {atLimit && (
        <Alert variant="warning" title="Unsafe: backup key limit reached (2/2)">
          You already have 2 active backup keys. Keeping extra recovery keys
          increases exposure if one leaks. Revoke an existing key before
          creating a new one.
        </Alert>
      )}

      {created && (
        <div className="space-y-2 rounded-md border border-border-strong bg-background p-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-xs font-medium text-foreground">
              Save this key now — it won&apos;t be shown again
            </p>
            <div className="flex items-center gap-1.5">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => handleCopy(created.pem)}
              >
                {copied ? (
                  <Check className="h-3 w-3" aria-hidden="true" />
                ) : (
                  <Copy className="h-3 w-3" aria-hidden="true" />
                )}
                {copied ? "Copied" : "Copy"}
              </Button>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => handleDownload(created.pem, created.key.name)}
              >
                <Download className="h-3 w-3" aria-hidden="true" />
                Download
              </Button>
            </div>
          </div>
          <pre className="overflow-x-auto rounded border border-border bg-surface p-2.5 font-mono text-[11px] leading-relaxed text-muted">
            {created.pem}
          </pre>
        </div>
      )}

      <form
        onSubmit={handleCreate}
        className="flex flex-col gap-2.5 rounded-md border border-border bg-background p-3 sm:flex-row sm:items-end"
      >
        <div className="flex-1 space-y-1">
          <label
            htmlFor="backup-key-name"
            className="block text-[11px] text-subtle"
          >
            Name
          </label>
          <input
            id="backup-key-name"
            type="text"
            value={name}
            disabled={atLimit}
            onChange={(e) => {
              setName(e.target.value);
              setLocalError(null);
            }}
            placeholder="e.g. laptop-recovery"
            className="h-8 w-full rounded-md border border-border bg-surface px-2.5 text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none disabled:opacity-50"
          />
        </div>
        <div className="w-full space-y-1 sm:w-28">
          <label
            htmlFor="backup-key-expiry"
            className="block text-[11px] text-subtle"
          >
            Expires (opt)
          </label>
          <input
            id="backup-key-expiry"
            type="text"
            value={expiresIn}
            disabled={atLimit}
            onChange={(e) => setExpiresIn(e.target.value)}
            placeholder="720h"
            className="h-8 w-full rounded-md border border-border bg-surface px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none disabled:opacity-50"
          />
        </div>
        <Button
          type="submit"
          size="sm"
          disabled={atLimit}
          loading={createKey.isPending}
        >
          Create key
        </Button>
      </form>

      {errorMessage && <Alert variant="error">{errorMessage}</Alert>}
      {revokeKey.error && (
        <Alert variant="error">{getApiErrorMessage(revokeKey.error)}</Alert>
      )}

      {keysQuery.isLoading ? (
        <div className="divide-y divide-border rounded-md border border-border">
          {Array.from({ length: 2 }).map((_, i) => (
            <div key={i} className="flex items-center justify-between px-3.5 py-2.5">
              <div className="space-y-1.5">
                <Skeleton className="h-3.5 w-32" />
                <Skeleton className="h-3 w-44" />
              </div>
              <Skeleton className="h-7 w-16" />
            </div>
          ))}
        </div>
      ) : keysQuery.isError ? (
        <Alert variant="error">{getApiErrorMessage(keysQuery.error)}</Alert>
      ) : keys.length === 0 ? (
        <p className="py-4 text-xs text-subtle">No backup keys created yet.</p>
      ) : (
        <ul className="divide-y divide-border rounded-md border border-border">
          {keys.map((k) => {
            const active = isActiveKey(k);
            return (
              <li
                key={k.id}
                className="flex flex-wrap items-center justify-between gap-3 px-3.5 py-2.5"
              >
                <div className="min-w-0 space-y-0.5">
                  <div className="flex items-center gap-2">
                    <span className="truncate text-xs font-medium text-foreground">
                      {k.name}
                    </span>
                    <Badge>{active ? "Active" : "Revoked"}</Badge>
                  </div>
                  <p className="font-mono text-[11px] text-subtle">
                    id:{k.key_id}
                    {k.expires_at
                      ? ` · exp ${new Date(k.expires_at).toLocaleDateString()}`
                      : ""}
                  </p>
                </div>

                {active && (
                  <Button
                    variant="ghost"
                    size="sm"
                    loading={revokeKey.isPending && revokeKey.variables === k.id}
                    onClick={() => revokeKey.mutate(k.id)}
                  >
                    Revoke
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
