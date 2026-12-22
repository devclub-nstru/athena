"use client";

import { Eye, EyeOff, RefreshCw, X } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { getApiErrorMessage } from "@/lib/api";
import {
  useCreateWorkloadMutation,
  useInfraSpecsQuery,
} from "@/lib/queries";
import type { InfraSpec, InfraVolumeSpec } from "@/lib/types";

function isVolumeEnabled(
  vol: InfraVolumeSpec,
  envValues: Record<string, string>
): boolean {
  const cond = vol.enabled_when_env;
  if (!cond || !cond.key) return true;
  const val = (envValues[cond.key] ?? "").trim().toLowerCase();
  return !cond.disable_values.some((d) => d.trim().toLowerCase() === val);
}

interface CreateInfraModalProps {
  open: boolean;
  onClose: () => void;
  onCreated?: (workloadId: string) => void;
}

function generatePassword(length = 24): string {
  const chars =
    "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_";
  const bytes = new Uint8Array(length);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => chars[b % chars.length]).join("");
}

export function CreateInfraModal({
  open,
  onClose,
  onCreated,
}: CreateInfraModalProps) {
  const specsQuery = useInfraSpecsQuery(open);
  const mutation = useCreateWorkloadMutation();

  const specs = specsQuery.data?.specs ?? [];
  const [selectedId, setSelectedId] = useState<string>("");
  const [name, setName] = useState("");
  const [envValues, setEnvValues] = useState<Record<string, string>>({});
  const [portOverrides, setPortOverrides] = useState<Record<number, string>>(
    {}
  );
  const [replicas, setReplicas] = useState("1");
  const [revealed, setRevealed] = useState<Record<string, boolean>>({});
  const [localError, setLocalError] = useState<string | null>(null);

  const activeSpec: InfraSpec | undefined =
    specs.find((s) => s.id === selectedId) ?? specs[0];

  useEffect(() => {
    if (!open || !activeSpec) return;
    if (selectedId !== activeSpec.id) {
      setSelectedId(activeSpec.id);
    }
    const defaults: Record<string, string> = {};
    for (const f of activeSpec.env_fields) {
      defaults[f.key] = f.default_value ?? "";
    }
    setEnvValues(defaults);

    const ports: Record<number, string> = {};
    for (const p of activeSpec.ports) {
      ports[p.container_port] = p.host_port ? String(p.host_port) : "";
    }
    setPortOverrides(ports);
    setReplicas(String(activeSpec.default_replicas || 1));
    setName((prev) => prev || `shared-${activeSpec.id}`);
    setLocalError(null);
  }, [open, activeSpec?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!open) return;
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") onClose();
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!activeSpec) return;
    setLocalError(null);

    if (!name.trim()) {
      setLocalError("Instance name is required.");
      return;
    }

    for (const field of activeSpec.env_fields) {
      if (field.required && !(envValues[field.key] ?? "").trim()) {
        setLocalError(`${field.label} (${field.key}) is required.`);
        return;
      }
    }

    const ports = activeSpec.ports.map((p) => {
      const rawHost = (portOverrides[p.container_port] ?? "").trim();
      const hostPort = rawHost ? Number.parseInt(rawHost, 10) : null;
      return {
        container_port: p.container_port,
        host_port:
          hostPort !== null && !Number.isNaN(hostPort) ? hostPort : null,
        protocol: p.protocol,
      };
    });

    for (const p of ports) {
      if (p.host_port !== null && (p.host_port < 1 || p.host_port > 65535)) {
        setLocalError("Host port must be between 1 and 65535.");
        return;
      }
    }

    const desiredReplicas = activeSpec.supports_replicas
      ? Math.max(1, Number.parseInt(replicas, 10) || 1)
      : 1;

    const activeVolumes = (activeSpec.volumes ?? []).filter((v) =>
      isVolumeEnabled(v, envValues)
    );

    try {
      const created = await mutation.mutateAsync({
        spec_id: activeSpec.id,
        kind: "infra",
        name: name.trim(),
        image: activeSpec.image,
        desired_replicas: desiredReplicas,
        ports,
        volumes: activeVolumes.map((v) => ({
          name: v.name,
          container_path: v.container_path,
        })),
        env: activeSpec.env_fields.map((f) => ({
          key: f.key,
          value: envValues[f.key] ?? "",
          is_secret: f.is_secret,
        })),
      });
      setName("");
      setRevealed({});
      onClose();
      onCreated?.(created.workload.id);
    } catch {
      // Displayed via mutation.error
    }
  }

  const errorMessage =
    localError ?? (mutation.error ? getApiErrorMessage(mutation.error) : null);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="New shared infrastructure"
        className="flex max-h-[90vh] w-full max-w-lg flex-col overflow-hidden rounded-lg border border-border bg-surface"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-border px-5 py-3">
          <h2 className="text-sm font-medium text-foreground">
            New shared infrastructure
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="rounded p-1 text-subtle hover:bg-surface-elevated hover:text-foreground cursor-pointer"
          >
            <X className="h-4 w-4" aria-hidden="true" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5">
          {specsQuery.isLoading ? (
            <div className="space-y-3">
              <Skeleton className="h-16 w-full" />
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
            </div>
          ) : specsQuery.isError ? (
            <Alert variant="error">
              {getApiErrorMessage(specsQuery.error)}
            </Alert>
          ) : !activeSpec ? (
            <p className="text-xs text-subtle">
              No supported infrastructure specs configured.
            </p>
          ) : (
            <form id="create-infra-form" onSubmit={handleSubmit} className="space-y-5">
              <div className="space-y-2">
                <span className="block text-xs text-muted">Template</span>
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  {specs.map((spec) => {
                    const active = spec.id === activeSpec.id;
                    return (
                      <button
                        key={spec.id}
                        type="button"
                        onClick={() => {
                          setSelectedId(spec.id);
                          setName(`shared-${spec.id}`);
                        }}
                        className={[
                          "rounded-md border p-3 text-left transition-colors cursor-pointer",
                          active
                            ? "border-border-strong bg-surface-elevated"
                            : "border-border bg-background hover:border-border-strong",
                        ].join(" ")}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-xs font-medium text-foreground">
                            {spec.name}
                          </span>
                          <Badge>{spec.category}</Badge>
                        </div>
                        <p className="mt-1 font-mono text-[10px] text-subtle">
                          {spec.image}
                        </p>
                      </button>
                    );
                  })}
                </div>
                <p className="text-[11px] text-subtle">
                  {activeSpec.description}
                </p>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div className="space-y-1.5 sm:col-span-2">
                  <label
                    htmlFor="infra-name"
                    className="block text-xs text-muted"
                  >
                    Instance name
                  </label>
                  <input
                    id="infra-name"
                    type="text"
                    value={name}
                    onChange={(e) => {
                      setName(e.target.value);
                      setLocalError(null);
                    }}
                    placeholder={`shared-${activeSpec.id}`}
                    className="h-9 w-full rounded-md border border-border bg-background px-3 text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
                  />
                </div>

                <div className="space-y-1.5">
                  <span className="block text-xs text-muted">Image</span>
                  <div className="flex h-9 items-center rounded-md border border-border bg-background px-3 font-mono text-[11px] text-muted">
                    {activeSpec.image}
                  </div>
                </div>
              </div>

              {activeSpec.ports.length > 0 && (
                <div className="space-y-2">
                  <span className="block text-xs text-muted">Ports</span>
                  {activeSpec.ports.map((p) => (
                    <div
                      key={p.container_port}
                      className="flex items-center gap-3 rounded-md border border-border bg-background px-3 py-2 text-xs"
                    >
                      <span className="font-mono text-[11px] text-muted">
                        container {p.container_port}/{p.protocol}
                      </span>
                      <span className="text-subtle">→ host</span>
                      <input
                        type="number"
                        min={1}
                        max={65535}
                        value={portOverrides[p.container_port] ?? ""}
                        onChange={(e) =>
                          setPortOverrides((prev) => ({
                            ...prev,
                            [p.container_port]: e.target.value,
                          }))
                        }
                        placeholder="internal"
                        className="h-7 w-24 rounded border border-border bg-surface px-2 font-mono text-[11px] text-foreground focus:border-border-strong focus:outline-none"
                      />
                    </div>
                  ))}
                </div>
              )}

              {(() => {
                const visibleVolumes = (activeSpec.volumes ?? []).filter((v) =>
                  isVolumeEnabled(v, envValues)
                );
                if (visibleVolumes.length === 0) return null;
                return (
                  <div className="space-y-2">
                    <span className="block text-xs text-muted">
                      Persistent volumes
                    </span>
                    {visibleVolumes.map((v) => (
                      <div
                        key={v.name}
                        className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-background px-3 py-2 font-mono text-[11px]"
                      >
                        <span className="text-foreground">
                          {v.label} ({v.name})
                        </span>
                        <span className="text-subtle">{v.container_path}</span>
                      </div>
                    ))}
                  </div>
                );
              })()}

              {activeSpec.supports_replicas && (
                <div className="space-y-1.5">
                  <label
                    htmlFor="infra-replicas"
                    className="block text-xs text-muted"
                  >
                    Replicas
                  </label>
                  <input
                    id="infra-replicas"
                    type="number"
                    min={1}
                    value={replicas}
                    onChange={(e) => setReplicas(e.target.value)}
                    className="h-9 w-24 rounded-md border border-border bg-background px-3 font-mono text-xs text-foreground focus:border-border-strong focus:outline-none"
                  />
                </div>
              )}

              <div className="space-y-3 border-t border-border pt-4">
                <span className="block text-xs font-medium text-foreground">
                  Configuration
                </span>
                {activeSpec.env_fields.map((field) => {
                  const isVisible = !field.is_secret || revealed[field.key];
                  return (
                    <div key={field.key} className="space-y-1">
                      <div className="flex items-center justify-between gap-2">
                        <label
                          htmlFor={`infra-env-${field.key}`}
                          className="text-xs text-muted"
                        >
                          {field.label}{" "}
                          <span className="font-mono text-[10px] text-subtle">
                            ({field.key})
                          </span>
                          {field.required && (
                            <span className="ml-1 text-red-400">*</span>
                          )}
                        </label>
                        {field.is_secret && (
                          <button
                            type="button"
                            onClick={() => {
                              setEnvValues((prev) => ({
                                ...prev,
                                [field.key]: generatePassword(),
                              }));
                              setLocalError(null);
                            }}
                            className="inline-flex items-center gap-1 text-[11px] text-subtle hover:text-foreground cursor-pointer"
                          >
                            <RefreshCw className="h-2.5 w-2.5" aria-hidden="true" />
                            Generate
                          </button>
                        )}
                      </div>

                      {field.input_type === "select" &&
                      field.options &&
                      field.options.length > 0 ? (
                        <Select
                          value={envValues[field.key] ?? field.default_value ?? ""}
                          onChange={(val) =>
                            setEnvValues((prev) => ({
                              ...prev,
                              [field.key]: val,
                            }))
                          }
                          ariaLabel={field.label}
                          options={field.options}
                        />
                      ) : (
                        <div className="relative flex items-center">
                          <input
                            id={`infra-env-${field.key}`}
                            type={isVisible ? "text" : "password"}
                            value={envValues[field.key] ?? ""}
                            onChange={(e) => {
                              setEnvValues((prev) => ({
                                ...prev,
                                [field.key]: e.target.value,
                              }));
                              setLocalError(null);
                            }}
                            placeholder={field.placeholder}
                            className="h-9 w-full rounded-md border border-border bg-background px-3 pr-9 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
                          />
                          {field.is_secret && (
                            <button
                              type="button"
                              onClick={() =>
                                setRevealed((prev) => ({
                                  ...prev,
                                  [field.key]: !prev[field.key],
                                }))
                              }
                              aria-label={isVisible ? "Hide value" : "Show value"}
                              className="absolute right-2 rounded p-1 text-subtle hover:text-foreground cursor-pointer"
                            >
                              {isVisible ? (
                                <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
                              ) : (
                                <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                              )}
                            </button>
                          )}
                        </div>
                      )}
                      {field.description && (
                        <p className="text-[11px] text-subtle">
                          {field.description}
                        </p>
                      )}
                    </div>
                  );
                })}
              </div>

              {errorMessage && <Alert variant="error">{errorMessage}</Alert>}
            </form>
          )}
        </div>

        <div className="flex justify-end gap-2 border-t border-border px-5 py-3">
          <Button variant="secondary" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            type="submit"
            form="create-infra-form"
            size="sm"
            disabled={!activeSpec || specsQuery.isLoading}
            loading={mutation.isPending}
          >
            Create {activeSpec?.name ?? "infra"}
          </Button>
        </div>
      </div>
    </div>
  );
}
