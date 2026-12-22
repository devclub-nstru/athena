"use client";

import { ArrowLeft, Play, RotateCw, Square, Trash2 } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { Sidebar } from "@/components/layout/sidebar";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmTypeModal } from "@/components/ui/confirm-type-modal";
import { Skeleton } from "@/components/ui/skeleton";
import { DatabasesCard } from "@/components/workloads/databases-card";
import { EnvTab } from "@/components/workloads/env-tab";
import { LogsTab } from "@/components/workloads/logs-tab";
import { PgRolesCard } from "@/components/workloads/pg-roles-card";
import { RedisCard } from "@/components/workloads/redis-card";
import { WorkloadStatusBadge } from "@/components/workloads/status-badge";
import { getApiErrorMessage, isUnauthorizedError } from "@/lib/api";
import {
  useDeleteWorkloadMutation,
  useInfraSpecsQuery,
  useLogoutMutation,
  useMeQuery,
  useRecreateWorkloadMutation,
  useScaleWorkloadMutation,
  useSetDependenciesMutation,
  useUpdateWorkloadMutation,
  useWorkloadDetailQuery,
  useWorkloadsQuery,
} from "@/lib/queries";

type ViewTab = "overview" | "logs";

function WorkloadDetailContent() {
  const params = useParams<{ id: string }>();
  const workloadId = params.id;
  const router = useRouter();

  const meQuery = useMeQuery();
  const logoutMutation = useLogoutMutation();
  const detailQuery = useWorkloadDetailQuery(workloadId, Boolean(meQuery.data));
  const infraSpecsQuery = useInfraSpecsQuery(Boolean(meQuery.data));
  const allWorkloads = useWorkloadsQuery({}, Boolean(meQuery.data));
  const scaleMutation = useScaleWorkloadMutation(workloadId);
  const updateMutation = useUpdateWorkloadMutation(workloadId);
  const recreateMutation = useRecreateWorkloadMutation(workloadId);
  const depsMutation = useSetDependenciesMutation(workloadId);
  const deleteMutation = useDeleteWorkloadMutation();

  const [tab, setTab] = useState<ViewTab>("overview");
  const [replicasDraft, setReplicasDraft] = useState("");
  const [imageDraft, setImageDraft] = useState("");
  const [hostPortDraft, setHostPortDraft] = useState("");
  const [volNameDraft, setVolNameDraft] = useState("");
  const [volPathDraft, setVolPathDraft] = useState("");
  const [resetVolumesOpen, setResetVolumesOpen] = useState(false);
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);
  const [selectedDeps, setSelectedDeps] = useState<string[] | null>(null);

  useEffect(() => {
    if (meQuery.isError && isUnauthorizedError(meQuery.error)) {
      router.replace("/login");
    }
  }, [meQuery.isError, meQuery.error, router]);

  useEffect(() => {
    if (detailQuery.data) {
      setReplicasDraft(String(detailQuery.data.workload.desired_replicas));
      setImageDraft(detailQuery.data.workload.image);
      const firstPort = detailQuery.data.ports[0];
      setHostPortDraft(firstPort?.host_port ? String(firstPort.host_port) : "");
    }
  }, [
    detailQuery.data?.workload.desired_replicas,
    detailQuery.data?.workload.image,
    detailQuery.data?.ports,
  ]);

  async function handleLogout() {
    const res = await logoutMutation.mutateAsync();
    if (res.logout_url) {
      window.location.href = res.logout_url;
      return;
    }
    router.replace("/login");
  }

  async function handleDelete() {
    const projectId = detailQuery.data?.workload.project_id;
    await deleteMutation.mutateAsync(workloadId);
    router.replace(projectId ? `/projects/${projectId}` : "/projects");
  }

  if (meQuery.isLoading) {
    return (
      <div className="flex min-h-screen bg-background">
        <aside className="flex h-screen w-56 shrink-0 flex-col border-r border-border bg-surface p-3">
          <Skeleton className="mb-6 h-5 w-20" />
          <Skeleton className="h-8 w-full" />
        </aside>
        <main className="min-w-0 flex-1 space-y-4 px-8 py-8">
          <Skeleton className="h-6 w-48" />
          <Skeleton className="h-64 w-full" />
        </main>
      </div>
    );
  }

  const user = meQuery.data?.user;
  if (!user) return null;

  const canEdit = user.role === "developer" || user.role === "admin";
  const detail = detailQuery.data;
  const activeDeps = selectedDeps ?? detail?.depends_on ?? [];
  const otherWorkloads = (allWorkloads.data?.workloads ?? []).filter(
    (w) => w.id !== workloadId
  );

  const matchedSpec = detail?.workload.spec_id
    ? infraSpecsQuery.data?.specs.find(
        (s) => s.id === detail.workload.spec_id
      )
    : undefined;
  const isSingleInstanceInfra =
    detail?.workload.kind === "infra" &&
    (matchedSpec ? !matchedSpec.supports_replicas : true);

  return (
    <div className="flex min-h-screen bg-background">
      <Sidebar
        user={user}
        onLogout={handleLogout}
        loggingOut={logoutMutation.isPending}
      />

      <main className="min-w-0 flex-1 space-y-5 px-8 py-8">
        <div>
          <Link
            href={
              detail?.workload.project_id
                ? `/projects/${detail.workload.project_id}`
                : "/projects"
            }
            className="mb-3 inline-flex items-center gap-1.5 text-xs text-subtle transition-colors hover:text-foreground"
          >
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            {detail?.workload.project_id ? "Back to project" : "Projects"}
          </Link>

          {detailQuery.isLoading ? (
            <div className="space-y-2">
              <Skeleton className="h-6 w-48" />
              <Skeleton className="h-4 w-72" />
            </div>
          ) : detailQuery.isError ? (
            <Alert variant="error">
              {getApiErrorMessage(detailQuery.error)}
            </Alert>
          ) : detail ? (
            <div className="flex flex-wrap items-start justify-between gap-4">
              <div className="space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h1 className="text-base font-medium text-foreground">
                    {detail.workload.name}
                  </h1>
                  <Badge>{detail.workload.kind}</Badge>
                  {detail.workload.spec_id && (
                    <Badge>{detail.workload.spec_id}</Badge>
                  )}
                  <WorkloadStatusBadge status={detail.workload.status} />
                </div>
                <p className="font-mono text-[11px] text-subtle">
                  {detail.workload.slug} · {detail.workload.image}
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                {canEdit &&
                  (isSingleInstanceInfra ? (
                    detail.workload.desired_replicas === 0 ? (
                      <Button
                        size="sm"
                        loading={scaleMutation.isPending}
                        onClick={() => scaleMutation.mutate(1)}
                      >
                        <Play className="h-3 w-3" aria-hidden="true" />
                        Start
                      </Button>
                    ) : (
                      <Button
                        variant="secondary"
                        size="sm"
                        loading={scaleMutation.isPending}
                        onClick={() => scaleMutation.mutate(0)}
                      >
                        <Square className="h-3 w-3" aria-hidden="true" />
                        Stop
                      </Button>
                    )
                  ) : (
                    <div className="flex items-center gap-1.5">
                      <span className="text-[11px] text-subtle">Replicas</span>
                      <input
                        type="number"
                        min={0}
                        value={replicasDraft}
                        onChange={(e) => setReplicasDraft(e.target.value)}
                        className="h-8 w-16 rounded-md border border-border bg-surface px-2 font-mono text-xs text-foreground focus:border-border-strong focus:outline-none"
                      />
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={scaleMutation.isPending}
                        onClick={() =>
                          scaleMutation.mutate(
                            Math.max(
                              0,
                              Number.parseInt(replicasDraft, 10) || 0
                            )
                          )
                        }
                      >
                        Scale
                      </Button>
                    </div>
                  ))}

                {canEdit && (
                  <>
                    <Button
                      variant="secondary"
                      size="sm"
                      loading={recreateMutation.isPending && !resetVolumesOpen}
                      onClick={() =>
                        recreateMutation.mutate({ resetVolumes: false })
                      }
                    >
                      <RotateCw className="h-3 w-3" aria-hidden="true" />
                      Restart
                    </Button>
                    <Button
                      variant="danger"
                      size="sm"
                      loading={deleteMutation.isPending}
                      onClick={() => setDeleteConfirmOpen(true)}
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                      Delete
                    </Button>
                  </>
                )}
              </div>
            </div>
          ) : null}
        </div>

        {detail?.workload.last_error && (
          <Alert variant="warning" title="Controller note">
            <span className="font-mono">{detail.workload.last_error}</span>
          </Alert>
        )}

        {detail && (
          <>
            <div className="flex gap-1 border-b border-border">
              {(["overview", "logs"] as ViewTab[]).map((t) => {
                const active = tab === t;
                return (
                  <button
                    key={t}
                    type="button"
                    onClick={() => setTab(t)}
                    className={[
                      "border-b-2 px-3 py-2 text-xs font-medium capitalize transition-colors cursor-pointer",
                      active
                        ? "border-foreground text-foreground"
                        : "border-transparent text-subtle hover:text-foreground",
                    ].join(" ")}
                  >
                    {t === "logs"
                      ? `Logs (${detail.instances.length})`
                      : "Overview"}
                  </button>
                );
              })}
            </div>

            {tab === "logs" ? (
              <LogsTab workloadId={workloadId} instances={detail.instances} />
            ) : (
              <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
                {/* Left column: Runtime config, instances, dependencies */}
                <div className="space-y-5 xl:col-span-5">
                  <section className="rounded-md border border-border bg-surface">
                    <div className="border-b border-border px-4 py-2.5">
                      <h2 className="text-xs font-medium text-foreground">
                        Configuration
                      </h2>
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
                                  updateMutation.mutate({
                                    image: imageDraft.trim(),
                                  })
                                }
                              >
                                Save
                              </Button>
                            </>
                          ) : (
                            <span className="font-mono text-[11px] text-foreground">
                              {detail.workload.image}
                            </span>
                          )}
                        </dd>
                      </div>

                      <div className="flex items-start justify-between gap-4 px-4 py-3">
                        <dt className="text-subtle">Ports</dt>
                        <dd className="text-right font-mono text-[11px] text-foreground">
                          {detail.ports.length === 0 ? (
                            <span className="text-subtle">none</span>
                          ) : canEdit && detail.ports.length === 1 ? (
                            <div className="flex items-center gap-1.5">
                              <input
                                type="number"
                                min={1}
                                max={65535}
                                value={hostPortDraft}
                                onChange={(e) =>
                                  setHostPortDraft(e.target.value)
                                }
                                placeholder="internal"
                                className="h-7 w-20 rounded border border-border bg-background px-2 font-mono text-[11px] text-foreground focus:border-border-strong focus:outline-none"
                              />
                              <span className="text-subtle">
                                → {detail.ports[0].container_port}/
                                {detail.ports[0].protocol}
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
                                        container_port:
                                          detail.ports[0].container_port,
                                        host_port:
                                          hp && !Number.isNaN(hp) ? hp : null,
                                        protocol: detail.ports[0].protocol,
                                      },
                                    ],
                                  });
                                }}
                              >
                                Save
                              </Button>
                            </div>
                          ) : (
                            detail.ports.map((p, i) => (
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
                          {!detail.workload.volumes ||
                          detail.workload.volumes.length === 0 ? (
                            <span className="text-subtle">none</span>
                          ) : (
                            detail.workload.volumes.map((v) => (
                              <div key={v.name}>
                                athena-{detail.workload.slug}-{v.name} →{" "}
                                <span className="text-muted">
                                  {v.container_path}
                                </span>
                              </div>
                            ))
                          )}
                        </dd>
                      </div>
                    </dl>
                  </section>

                  <section className="rounded-md border border-border bg-surface">
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
                      <h2 className="text-xs font-medium text-foreground">
                        Persistent volumes
                      </h2>
                      {canEdit &&
                        detail.workload.volumes &&
                        detail.workload.volumes.length > 0 && (
                          <Button
                            variant="danger"
                            size="sm"
                            onClick={() => setResetVolumesOpen(true)}
                          >
                            Wipe &amp; reset
                          </Button>
                        )}
                    </div>

                    <div className="space-y-3 p-4">
                      {!detail.workload.volumes ||
                      detail.workload.volumes.length === 0 ? (
                        <p className="text-xs text-subtle">
                          No persistent volumes mounted.
                        </p>
                      ) : (
                        <ul className="divide-y divide-border rounded border border-border bg-background font-mono text-[11px]">
                          {detail.workload.volumes.map((v) => (
                            <li
                              key={v.name}
                              className="flex flex-wrap items-center justify-between gap-2 px-3 py-2"
                            >
                              <div>
                                <span className="text-foreground">
                                  athena-{detail.workload.slug}-{v.name}
                                </span>
                                <span className="ml-2 text-subtle">
                                  → {v.container_path}
                                </span>
                              </div>
                              {canEdit && !matchedSpec && (
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  onClick={() =>
                                    updateMutation.mutate({
                                      volumes: (
                                        detail.workload.volumes ?? []
                                      ).filter((x) => x.name !== v.name),
                                    })
                                  }
                                >
                                  <Trash2
                                    className="h-3 w-3"
                                    aria-hidden="true"
                                  />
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
                                volumes: [
                                  ...(detail.workload.volumes ?? []),
                                  { name, container_path },
                                ],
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
                            className="h-8 flex-1 min-w-[140px] rounded-md border border-border bg-background px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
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
                          <span className="font-mono">{matchedSpec.id}</span>{" "}
                          spec. Use Wipe &amp; reset to re-initialize from
                          scratch.
                        </p>
                      )}
                    </div>
                  </section>

                  <section className="rounded-md border border-border bg-surface">
                    <div className="flex items-center justify-between border-b border-border px-4 py-2.5">
                      <h2 className="text-xs font-medium text-foreground">
                        Instances
                      </h2>
                      <span className="font-mono text-[11px] text-subtle">
                        {detail.instances.length} /{" "}
                        {detail.workload.desired_replicas}
                      </span>
                    </div>

                    {detail.instances.length === 0 ? (
                      <p className="px-4 py-6 text-xs text-subtle">
                        No running container instances yet.
                      </p>
                    ) : (
                      <ul className="divide-y divide-border font-mono text-[11px]">
                        {detail.instances.map((inst) => (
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
                              {inst.health_status !== "none"
                                ? ` (${inst.health_status})`
                                : ""}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                  </section>

                  <section className="space-y-3 rounded-md border border-border bg-surface p-4">
                    <h2 className="text-xs font-medium text-foreground">
                      Depends on
                    </h2>
                    {otherWorkloads.length === 0 ? (
                      <p className="text-xs text-subtle">
                        No other workloads exist yet.
                      </p>
                    ) : (
                      <div className="space-y-1.5">
                        {otherWorkloads.map((w) => {
                          const checked = activeDeps.includes(w.id);
                          return (
                            <label
                              key={w.id}
                              className="flex items-center justify-between gap-2 rounded border border-border bg-background px-3 py-2 text-xs cursor-pointer"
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
                                <span className="text-foreground">
                                  {w.name}
                                </span>
                                <Badge>{w.kind}</Badge>
                              </span>
                              <WorkloadStatusBadge status={w.status} />
                            </label>
                          );
                        })}
                      </div>
                    )}

                    {depsMutation.error && (
                      <Alert variant="error">
                        {getApiErrorMessage(depsMutation.error)}
                      </Alert>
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
                </div>

                {/* Right column: Databases (Postgres) + Environment variables */}
                <div className="space-y-5 xl:col-span-7">
                  {detail.workload.spec_id === "postgres" && (
                    <>
                      <DatabasesCard
                        workloadId={workloadId}
                        isRunning={detail.workload.status === "running"}
                        canEdit={canEdit}
                      />
                      <PgRolesCard
                        workloadId={workloadId}
                        isRunning={detail.workload.status === "running"}
                        canEdit={canEdit}
                      />
                    </>
                  )}
                  {detail.workload.spec_id === "redis" && (
                    <RedisCard
                      workloadId={workloadId}
                      workloadName={detail.workload.name}
                      workloadSlug={detail.workload.slug}
                      ports={detail.ports}
                      isRunning={detail.workload.status === "running"}
                      canEdit={canEdit}
                    />
                  )}
                  <div className="space-y-3">
                    <h2 className="text-xs font-medium text-subtle">
                      Environment variables
                    </h2>
                    <EnvTab
                      workloadId={workloadId}
                      workloadName={detail.workload.name}
                      workloadSlug={detail.workload.slug}
                      specId={detail.workload.spec_id}
                      hasVolumes={Boolean(
                        detail.workload.volumes &&
                          detail.workload.volumes.length > 0
                      )}
                      env={detail.env}
                      canEdit={canEdit}
                    />
                  </div>
                </div>
              </div>
            )}
          </>
        )}
      </main>

      {detail && (
        <>
          <ConfirmTypeModal
            open={resetVolumesOpen}
            title="Wipe & reset volumes"
            description={`This will stop ${detail.workload.name}, permanently DELETE persistent volume(s) (${(detail.workload.volumes ?? []).map((v) => `athena-${detail.workload.slug}-${v.name}`).join(", ")}), and start a brand-new container from scratch. All data inside those volumes will be lost.`}
            confirmText={detail.workload.name}
            confirmLabel="Wipe volumes & restart"
            loading={recreateMutation.isPending}
            onClose={() => setResetVolumesOpen(false)}
            onConfirm={async () => {
              await recreateMutation.mutateAsync({ resetVolumes: true });
              setResetVolumesOpen(false);
            }}
          />

          <ConfirmTypeModal
            open={deleteConfirmOpen}
            title={`Delete ${detail.workload.name}`}
            description={
              detail.workload.volumes && detail.workload.volumes.length > 0
                ? `This will stop and remove all containers AND permanently delete persistent Docker volume(s): ${detail.workload.volumes.map((v) => `athena-${detail.workload.slug}-${v.name}`).join(", ")}. All data will be lost.`
                : `This will stop and permanently remove ${detail.workload.name} and all of its containers.`
            }
            confirmText={detail.workload.name}
            confirmLabel="Delete permanently"
            loading={deleteMutation.isPending}
            onClose={() => setDeleteConfirmOpen(false)}
            onConfirm={handleDelete}
          />
        </>
      )}
    </div>
  );
}

export default function WorkloadDetailPage() {
  return (
    <Suspense fallback={null}>
      <WorkloadDetailContent />
    </Suspense>
  );
}
