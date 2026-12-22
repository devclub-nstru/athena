"use client";

import { KeyRound, Plus, RefreshCw, Trash2, Users } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmTypeModal } from "@/components/ui/confirm-type-modal";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { getApiErrorMessage } from "@/lib/api";
import {
  useCreatePostgresRoleMutation,
  useDropPostgresRoleMutation,
  usePostgresDatabasesQuery,
  usePostgresRolesQuery,
  useUpdatePostgresRolePasswordMutation,
} from "@/lib/queries";

interface PgRolesCardProps {
  workloadId: string;
  isRunning: boolean;
  canEdit: boolean;
}

function generatePassword(length = 24): string {
  const chars =
    "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_";
  const bytes = new Uint8Array(length);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => chars[b % chars.length]).join("");
}

export function PgRolesCard({
  workloadId,
  isRunning,
  canEdit,
}: PgRolesCardProps) {
  const rolesQuery = usePostgresRolesQuery(workloadId, isRunning);
  const dbsQuery = usePostgresDatabasesQuery(workloadId, isRunning);
  const createRole = useCreatePostgresRoleMutation(workloadId);
  const updatePassword = useUpdatePostgresRolePasswordMutation(workloadId);
  const dropRole = useDropPostgresRoleMutation(workloadId);

  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [canLogin, setCanLogin] = useState(true);
  const [createDB, setCreateDB] = useState(false);
  const [grantDB, setGrantDB] = useState("");
  const [editingRole, setEditingRole] = useState<string | null>(null);
  const [newRolePass, setNewRolePass] = useState("");
  const [pendingDrop, setPendingDrop] = useState<string | null>(null);
  const [localError, setLocalError] = useState<string | null>(null);

  const roles = rolesQuery.data?.roles ?? [];
  const databases = dbsQuery.data?.databases ?? [];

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
    if (canLogin && !password) {
      setLocalError("Password is required for login roles.");
      return;
    }
    try {
      await createRole.mutateAsync({
        name: trimmed,
        password,
        can_login: canLogin,
        create_db: createDB,
        grant_db: grantDB || undefined,
      });
      setName("");
      setPassword("");
      setGrantDB("");
    } catch {
      // shown via createRole.error
    }
  }

  const errorMessage =
    localError ??
    (createRole.error
      ? getApiErrorMessage(createRole.error)
      : updatePassword.error
        ? getApiErrorMessage(updatePassword.error)
        : dropRole.error
          ? getApiErrorMessage(dropRole.error)
          : null);

  return (
    <section className="rounded-md border border-border bg-surface">
      <div className="flex items-center justify-between border-b border-border px-4 py-2.5">
        <div className="flex items-center gap-2">
          <Users className="h-3.5 w-3.5 text-subtle" aria-hidden="true" />
          <h2 className="text-xs font-medium text-foreground">
            PostgreSQL roles &amp; users
          </h2>
        </div>
        {isRunning && (
          <span className="font-mono text-[11px] text-subtle">
            {roles.length}
          </span>
        )}
      </div>

      <div className="space-y-3 p-4">
        {!isRunning ? (
          <p className="text-xs text-subtle">
            Start this PostgreSQL instance to manage roles and users.
          </p>
        ) : rolesQuery.isLoading ? (
          <div className="space-y-1.5">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : rolesQuery.isError ? (
          <Alert variant="error">{getApiErrorMessage(rolesQuery.error)}</Alert>
        ) : (
          <ul className="divide-y divide-border rounded border border-border bg-background">
            {roles.map((r) => {
              const isEditing = editingRole === r.name;
              return (
                <li
                  key={r.name}
                  className="space-y-2 px-3 py-2.5 text-xs"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-mono text-[11px] font-medium text-foreground">
                        {r.name}
                      </span>
                      {r.superuser && <Badge>superuser</Badge>}
                      {r.can_login && <Badge>login</Badge>}
                      {r.create_db && <Badge>createdb</Badge>}
                    </div>

                    {canEdit && (
                      <div className="flex items-center gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => {
                            setEditingRole(isEditing ? null : r.name);
                            setNewRolePass("");
                          }}
                        >
                          <KeyRound className="h-3 w-3" aria-hidden="true" />
                          Password
                        </Button>
                        {!r.superuser && (
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => setPendingDrop(r.name)}
                          >
                            <Trash2 className="h-3 w-3" aria-hidden="true" />
                          </Button>
                        )}
                      </div>
                    )}
                  </div>

                  {isEditing && (
                    <div className="flex flex-wrap items-center gap-2 pt-1">
                      <input
                        type="password"
                        value={newRolePass}
                        onChange={(e) => setNewRolePass(e.target.value)}
                        placeholder="New password"
                        className="h-7 flex-1 min-w-[160px] rounded border border-border-strong bg-surface px-2 font-mono text-[11px] text-foreground focus:outline-none"
                      />
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setNewRolePass(generatePassword())}
                      >
                        <RefreshCw className="h-3 w-3" aria-hidden="true" />
                        Gen
                      </Button>
                      <Button
                        size="sm"
                        disabled={!newRolePass}
                        loading={updatePassword.isPending}
                        onClick={async () => {
                          await updatePassword.mutateAsync({
                            role: r.name,
                            password: newRolePass,
                          });
                          setEditingRole(null);
                          setNewRolePass("");
                        }}
                      >
                        Save
                      </Button>
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}

        {canEdit && isRunning && (
          <form
            onSubmit={handleCreate}
            className="space-y-2.5 rounded-md border border-border bg-background p-3"
          >
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <input
                type="text"
                value={name}
                onChange={(e) => {
                  setName(e.target.value);
                  setLocalError(null);
                }}
                placeholder="role_name"
                className="h-8 rounded-md border border-border bg-surface px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
              />
              <div className="flex items-center gap-1.5">
                <input
                  type="password"
                  value={password}
                  onChange={(e) => {
                    setPassword(e.target.value);
                    setLocalError(null);
                  }}
                  placeholder="password"
                  className="h-8 flex-1 rounded-md border border-border bg-surface px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setPassword(generatePassword());
                    setLocalError(null);
                  }}
                >
                  <RefreshCw className="h-3 w-3" aria-hidden="true" />
                </Button>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-3 text-xs text-muted">
                <label className="inline-flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={canLogin}
                    onChange={(e) => setCanLogin(e.target.checked)}
                    className="accent-zinc-300"
                  />
                  Login
                </label>
                <label className="inline-flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={createDB}
                    onChange={(e) => setCreateDB(e.target.checked)}
                    className="accent-zinc-300"
                  />
                  Create DB
                </label>
                {databases.length > 0 && (
                  <Select
                    value={grantDB}
                    onChange={setGrantDB}
                    placeholder="Grant DB (opt)"
                    options={[
                      { value: "", label: "No DB grant" },
                      ...databases.map((db) => ({
                        value: db,
                        label: `Grant ${db}`,
                      })),
                    ]}
                  />
                )}
              </div>

              <Button type="submit" size="sm" loading={createRole.isPending}>
                <Plus className="h-3 w-3" aria-hidden="true" />
                Create role
              </Button>
            </div>
          </form>
        )}

        {errorMessage && <Alert variant="error">{errorMessage}</Alert>}
      </div>

      <ConfirmTypeModal
        open={Boolean(pendingDrop)}
        title={`Drop role ${pendingDrop ?? ""}`}
        description={`This will permanently drop PostgreSQL role "${pendingDrop ?? ""}". Any apps connecting as this user will stop working immediately.`}
        confirmText={pendingDrop ?? ""}
        confirmLabel="Drop role"
        loading={dropRole.isPending}
        onClose={() => setPendingDrop(null)}
        onConfirm={async () => {
          if (!pendingDrop) return;
          await dropRole.mutateAsync(pendingDrop);
          setPendingDrop(null);
        }}
      />
    </section>
  );
}
