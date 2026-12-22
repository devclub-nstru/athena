"use client";

import { ArrowLeft, Plus, Trash2 } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { Sidebar } from "@/components/layout/sidebar";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { CreateWorkloadModal } from "@/components/workloads/create-workload-modal";
import { ProjectGraph } from "@/components/workloads/project-graph";
import { WorkloadStatusBadge } from "@/components/workloads/status-badge";
import { getApiErrorMessage, isUnauthorizedError } from "@/lib/api";
import {
  useDeleteProjectMutation,
  useLogoutMutation,
  useMeQuery,
  useProjectDetailQuery,
  useSetProjectInfraMutation,
  useWorkloadsQuery,
} from "@/lib/queries";

type ViewMode = "list" | "graph";

function ProjectDetailContent() {
  const params = useParams<{ id: string }>();
  const projectId = params.id;
  const router = useRouter();

  const meQuery = useMeQuery();
  const logoutMutation = useLogoutMutation();
  const detailQuery = useProjectDetailQuery(projectId, Boolean(meQuery.data));
  const sharedInfraCatalog = useWorkloadsQuery(
    { kind: "infra" },
    Boolean(meQuery.data)
  );
  const attachInfra = useSetProjectInfraMutation(projectId);
  const deleteProject = useDeleteProjectMutation();

  const [view, setView] = useState<ViewMode>("list");
  const [newWorkloadOpen, setNewWorkloadOpen] = useState(false);
  const [selectedInfraId, setSelectedInfraId] = useState("");

  useEffect(() => {
    if (meQuery.isError && isUnauthorizedError(meQuery.error)) {
      router.replace("/login");
    }
  }, [meQuery.isError, meQuery.error, router]);

  async function handleLogout() {
    const res = await logoutMutation.mutateAsync();
    if (res.logout_url) {
      window.location.href = res.logout_url;
      return;
    }
    router.replace("/login");
  }

  async function handleDeleteProject() {
    await deleteProject.mutateAsync(projectId);
    router.replace("/projects");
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
  const attachedIds = new Set(detail?.shared_infra.map((w) => w.id) ?? []);
  const availableSharedInfra = (sharedInfraCatalog.data?.workloads ?? []).filter(
    (w) => !w.project_id && !attachedIds.has(w.id)
  );

  return (
    <div className="flex min-h-screen bg-background">
      <Sidebar
        user={user}
        onLogout={handleLogout}
        loggingOut={logoutMutation.isPending}
      />

      <main className="min-w-0 flex-1 space-y-6 px-8 py-8">
        <div>
          <Link
            href="/projects"
            className="mb-3 inline-flex items-center gap-1.5 text-xs text-subtle transition-colors hover:text-foreground"
          >
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            Projects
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
            <div className="flex flex-wrap items-center justify-between gap-4">
              <div>
                <h1 className="text-base font-medium text-foreground">
                  {detail.project.name}
                </h1>
                <p className="font-mono text-[11px] text-subtle">
                  {detail.project.slug}
                  {detail.project.description
                    ? ` · ${detail.project.description}`
                    : ""}
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <div className="flex rounded-md border border-border bg-surface p-0.5 text-xs">
                  {(["list", "graph"] as ViewMode[]).map((mode) => (
                    <button
                      key={mode}
                      type="button"
                      onClick={() => setView(mode)}
                      className={[
                        "rounded px-2.5 py-1 capitalize transition-colors cursor-pointer",
                        view === mode
                          ? "bg-surface-elevated text-foreground"
                          : "text-subtle hover:text-foreground",
                      ].join(" ")}
                    >
                      {mode}
                    </button>
                  ))}
                </div>

                {canEdit && (
                  <>
                    <Button size="sm" onClick={() => setNewWorkloadOpen(true)}>
                      <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                      New workload
                    </Button>
                    <Button
                      variant="danger"
                      size="sm"
                      loading={deleteProject.isPending}
                      onClick={handleDeleteProject}
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                  </>
                )}
              </div>
            </div>
          ) : null}
        </div>

        {detail && view === "graph" ? (
          <ProjectGraph
            workloads={detail.workloads}
            sharedInfra={detail.shared_infra}
            edges={detail.edges}
          />
        ) : detail ? (
          <div className="space-y-6">
            <section className="space-y-2">
              <h2 className="text-xs font-medium text-subtle">Workloads</h2>
              {detail.workloads.length === 0 ? (
                <div className="rounded-md border border-border bg-surface px-4 py-10 text-center text-xs text-subtle">
                  No workloads in this project yet.
                </div>
              ) : (
                <div className="overflow-x-auto rounded-md border border-border bg-surface">
                  <table className="w-full text-left text-xs">
                    <thead className="border-b border-border bg-background text-[11px] text-subtle">
                      <tr>
                        <th className="px-4 py-2.5 font-medium">Name</th>
                        <th className="px-4 py-2.5 font-medium">Image</th>
                        <th className="px-4 py-2.5 font-medium">Status</th>
                        <th className="px-4 py-2.5 text-right font-medium">
                          Replicas
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border">
                      {detail.workloads.map((w) => (
                        <tr
                          key={w.id}
                          onClick={() => router.push(`/workloads/${w.id}`)}
                          className="cursor-pointer transition-colors hover:bg-surface-elevated/40"
                        >
                          <td className="px-4 py-2.5">
                            <div className="flex items-center gap-2">
                              <span className="font-medium text-foreground">
                                {w.name}
                              </span>
                              <Badge>{w.kind}</Badge>
                            </div>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-[11px] text-muted">
                            {w.image}
                          </td>
                          <td className="px-4 py-2.5">
                            <WorkloadStatusBadge status={w.status} />
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono text-[11px] text-foreground">
                            {w.desired_replicas}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>

            <section className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-xs font-medium text-subtle">
                  Attached shared infrastructure
                </h2>
                {canEdit && availableSharedInfra.length > 0 && (
                  <div className="flex items-center gap-2">
                    <Select
                      value={selectedInfraId}
                      onChange={setSelectedInfraId}
                      placeholder="Attach shared infra..."
                      options={availableSharedInfra.map((w) => ({
                        value: w.id,
                        label: `${w.name} (${w.image})`,
                      }))}
                    />
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={!selectedInfraId}
                      loading={attachInfra.isPending}
                      onClick={async () => {
                        await attachInfra.mutateAsync({
                          workload_id: selectedInfraId,
                        });
                        setSelectedInfraId("");
                      }}
                    >
                      Attach
                    </Button>
                  </div>
                )}
              </div>

              {detail.shared_infra.length === 0 ? (
                <div className="rounded-md border border-border bg-surface px-4 py-6 text-center text-xs text-subtle">
                  No shared infrastructure attached.
                </div>
              ) : (
                <div className="overflow-x-auto rounded-md border border-border bg-surface">
                  <table className="w-full text-left text-xs">
                    <tbody className="divide-y divide-border">
                      {detail.shared_infra.map((w) => (
                        <tr
                          key={w.id}
                          className="transition-colors hover:bg-surface-elevated/40"
                        >
                          <td
                            onClick={() => router.push(`/workloads/${w.id}`)}
                            className="cursor-pointer px-4 py-2.5 font-medium text-foreground"
                          >
                            {w.name}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-[11px] text-muted">
                            {w.image}
                          </td>
                          <td className="px-4 py-2.5">
                            <WorkloadStatusBadge status={w.status} />
                          </td>
                          {canEdit && (
                            <td className="px-4 py-2.5 text-right">
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() =>
                                  attachInfra.mutate({
                                    workload_id: w.id,
                                    detach: true,
                                  })
                                }
                              >
                                Detach
                              </Button>
                            </td>
                          )}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          </div>
        ) : null}
      </main>

      <CreateWorkloadModal
        open={newWorkloadOpen}
        onClose={() => setNewWorkloadOpen(false)}
        projectId={projectId}
        onCreated={(id) => router.push(`/workloads/${id}`)}
      />
    </div>
  );
}

export default function ProjectDetailPage() {
  return (
    <Suspense fallback={null}>
      <ProjectDetailContent />
    </Suspense>
  );
}
