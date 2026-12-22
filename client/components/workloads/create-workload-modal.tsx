"use client";

import { X } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Select, type SelectOption } from "@/components/ui/select";
import { DockerImagePicker } from "@/components/workloads/docker-image-picker";
import { getApiErrorMessage } from "@/lib/api";
import { useCreateWorkloadMutation } from "@/lib/queries";
import type { WorkloadKind } from "@/lib/types";

interface CreateWorkloadModalProps {
  open: boolean;
  onClose: () => void;
  projectId?: string;
  defaultKind?: WorkloadKind;
  onCreated?: (workloadId: string) => void;
}

const KIND_OPTIONS: SelectOption<WorkloadKind>[] = [
  { value: "service", label: "service" },
  { value: "infra", label: "infra" },
];

export function CreateWorkloadModal({
  open,
  onClose,
  projectId,
  defaultKind = "service",
  onCreated,
}: CreateWorkloadModalProps) {
  const mutation = useCreateWorkloadMutation();
  const [name, setName] = useState("");
  const [image, setImage] = useState("");
  const [kind, setKind] = useState<WorkloadKind>(defaultKind);
  const [replicas, setReplicas] = useState("1");
  const [containerPort, setContainerPort] = useState("");
  const [hostPort, setHostPort] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);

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
    setLocalError(null);

    if (!name.trim() || !image.trim()) {
      setLocalError("Name and Docker image are required.");
      return;
    }
    const desiredReplicas = Number.parseInt(replicas, 10);
    if (Number.isNaN(desiredReplicas) || desiredReplicas < 0) {
      setLocalError("Replicas must be 0 or greater.");
      return;
    }

    const ports: { container_port: number; host_port?: number | null }[] = [];
    if (containerPort.trim()) {
      const cp = Number.parseInt(containerPort, 10);
      if (Number.isNaN(cp) || cp < 1 || cp > 65535) {
        setLocalError("Container port must be between 1 and 65535.");
        return;
      }
      const hp = hostPort.trim() ? Number.parseInt(hostPort, 10) : null;
      if (hp !== null && (Number.isNaN(hp) || hp < 1 || hp > 65535)) {
        setLocalError("Host port must be between 1 and 65535.");
        return;
      }
      ports.push({ container_port: cp, host_port: hp });
    }

    try {
      const created = await mutation.mutateAsync({
        project_id: projectId,
        kind,
        name: name.trim(),
        image: image.trim(),
        desired_replicas: desiredReplicas,
        ports: ports.length > 0 ? ports : undefined,
      });
      setName("");
      setImage("");
      setReplicas("1");
      setContainerPort("");
      setHostPort("");
      onClose();
      onCreated?.(created.workload.id);
    } catch {
      // rendered via mutation.error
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
        aria-label="New workload"
        className="w-full max-w-md rounded-lg border border-border bg-surface"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-border px-5 py-3">
          <h2 className="text-sm font-medium text-foreground">
            {projectId ? "New workload" : "New shared infra"}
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

        <form onSubmit={handleSubmit} className="space-y-4 p-5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div className="space-y-1.5 sm:col-span-2">
              <label htmlFor="wl-name" className="block text-xs text-muted">
                Name
              </label>
              <input
                id="wl-name"
                type="text"
                value={name}
                onChange={(e) => {
                  setName(e.target.value);
                  setLocalError(null);
                }}
                placeholder="e.g. api"
                className="h-9 w-full rounded-md border border-border bg-background px-3 text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
              />
            </div>

            {projectId && (
              <div className="space-y-1.5">
                <span className="block text-xs text-muted">Kind</span>
                <Select
                  value={kind}
                  onChange={setKind}
                  options={KIND_OPTIONS}
                  ariaLabel="Workload kind"
                />
              </div>
            )}
          </div>

          <div className="space-y-1.5">
            <label htmlFor="wl-image" className="block text-xs text-muted">
              Docker Hub image
            </label>
            <DockerImagePicker
              value={image}
              onChange={(val) => {
                setImage(val);
                setLocalError(null);
              }}
              placeholder={
                kind === "infra" ? "postgres:16-alpine" : "nginx:alpine"
              }
            />
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div className="space-y-1.5">
              <label htmlFor="wl-replicas" className="block text-xs text-muted">
                Replicas
              </label>
              <input
                id="wl-replicas"
                type="number"
                min={0}
                value={replicas}
                onChange={(e) => setReplicas(e.target.value)}
                className="h-9 w-full rounded-md border border-border bg-background px-3 font-mono text-xs text-foreground focus:border-border-strong focus:outline-none"
              />
            </div>

            <div className="space-y-1.5">
              <label htmlFor="wl-cport" className="block text-xs text-muted">
                Container port
              </label>
              <input
                id="wl-cport"
                type="number"
                min={1}
                max={65535}
                value={containerPort}
                onChange={(e) => setContainerPort(e.target.value)}
                placeholder="80"
                className="h-9 w-full rounded-md border border-border bg-background px-3 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
              />
            </div>

            <div className="space-y-1.5">
              <label htmlFor="wl-hport" className="block text-xs text-muted">
                Host port
              </label>
              <input
                id="wl-hport"
                type="number"
                min={1}
                max={65535}
                value={hostPort}
                onChange={(e) => setHostPort(e.target.value)}
                placeholder="opt"
                className="h-9 w-full rounded-md border border-border bg-background px-3 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
              />
            </div>
          </div>

          {errorMessage && <Alert variant="error">{errorMessage}</Alert>}

          <div className="flex justify-end gap-2 pt-1">
            <Button variant="secondary" size="sm" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" size="sm" loading={mutation.isPending}>
              Create
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}
