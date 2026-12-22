"use client";

import { ArrowLeft, Play, RotateCw, Square, Trash2 } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { AppShell } from "@/components/layout/app-shell";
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
import { WorkloadConfigCard } from "@/components/workloads/workload-config-card";
import { WorkloadDependenciesCard } from "@/components/workloads/workload-dependencies-card";
import { WorkloadInstancesCard } from "@/components/workloads/workload-instances-card";
import { WorkloadVolumesCard } from "@/components/workloads/workload-volumes-card";
import { getApiErrorMessage } from "@/lib/api";
import {
  useDeleteWorkloadMutation,
  useInfraSpecsQuery,
  useRecreateWorkloadMutation,
  useScaleWorkloadMutation,
  useWorkloadDetailQuery,
  useWorkloadsQuery,
} from "@/lib/queries";

type ViewTab = "overview" | "logs";

function WorkloadDetailContent({ canEdit }: { canEdit: boolean }) {
  const params = useParams<{ id: string }>();
  const workloadId = params.id;
  const router = useRouter();

  const detailQuery = useWorkloadDetailQuery(workloadId, true);
  const infraSpecsQuery = useInfraSpecsQuery(true);
  const allWorkloads = useWorkloadsQuery({}, true);
  const scaleMutation = useScaleWorkloadMutation(workloadId);
  const recreateMutation = useRecreateWorkloadMutation(workloadId);
  const deleteMutation = useDeleteWorkloadMutation();

  const [tab, setTab] = useState<ViewTab>("overview");
  const [replicasDraft, setReplicasDraft] = useState("");
  const [resetVolumesOpen, setResetVolumesOpen] = useState(false);
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);

  const desiredReplicas = detailQuery.data?.workload.desired_replicas;
  useEffect(() => {
    if (desiredReplicas !== undefined) {
      setReplicasDraft(String(desiredReplicas));
    }
  }, [desiredReplicas]);

  async function handleDelete() {
    const projectId = detailQuery.data?.workload.project_id;
    await deleteMutation.mutateAsync(workloadId);
    router.replace(projectId ? `/projects/${projectId}` : "/projects");
  }

  const detail = detailQuery.data;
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

  const headerMutationError =
    scaleMutation.error ?? recreateMutation.error ?? deleteMutation.error;

  return (
    <>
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
          <Alert variant="error">{getApiErrorMessage(detailQuery.error)}</Alert>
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
                          Math.max(0, Number.parseInt(replicasDraft, 10) || 0)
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

      {headerMutationError && (
        <Alert variant="error">
          {getApiErrorMessage(headerMutationError)}
        </Alert>
      )}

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
                    "cursor-pointer border-b-2 px-3 py-2 text-xs font-medium capitalize transition-colors",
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
              <div className="space-y-5 xl:col-span-5">
                <WorkloadConfigCard
                  workload={detail.workload}
                  ports={detail.ports}
                  matchedSpec={matchedSpec}
                  canEdit={canEdit}
                />
                <WorkloadVolumesCard
                  workload={detail.workload}
                  matchedSpec={matchedSpec}
                  canEdit={canEdit}
                  onRequestResetVolumes={() => setResetVolumesOpen(true)}
                />
                <WorkloadInstancesCard
                  instances={detail.instances}
                  desiredReplicas={detail.workload.desired_replicas}
                />
                <WorkloadDependenciesCard
                  workloadId={workloadId}
                  currentDeps={detail.depends_on}
                  otherWorkloads={otherWorkloads}
                  canEdit={canEdit}
                />
              </div>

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
                    spec={matchedSpec}
                    volumes={detail.workload.volumes}
                    env={detail.env}
                    canEdit={canEdit}
                  />
                </div>
              </div>
            </div>
          )}
        </>
      )}

      {detail && (
        <>
          <ConfirmTypeModal
            open={resetVolumesOpen}
            title="Wipe & reset volumes"
            description={`This will stop ${detail.workload.name}, permanently DELETE persistent volume(s) (${(detail.workload.volumes ?? []).map((v) => v.docker_volume_name || v.name).join(", ")}), and start a brand-new container from scratch. All data inside those volumes will be lost.`}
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
                ? `This will stop and remove all containers AND permanently delete persistent Docker volume(s): ${detail.workload.volumes.map((v) => v.docker_volume_name || v.name).join(", ")}. All data will be lost.`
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
    </>
  );
}

export default function WorkloadDetailPage() {
  return (
    <AppShell mainClassName="min-w-0 flex-1 space-y-5 px-8 py-8">
      {({ canEdit }) => (
        <Suspense fallback={null}>
          <WorkloadDetailContent canEdit={canEdit} />
        </Suspense>
      )}
    </AppShell>
  );
}
