"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Sidebar } from "@/components/layout/sidebar";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { CreateInfraModal } from "@/components/workloads/create-infra-modal";
import { CreateProjectModal } from "@/components/workloads/create-project-modal";
import { WorkloadStatusBadge } from "@/components/workloads/status-badge";
import { getApiErrorMessage, isUnauthorizedError } from "@/lib/api";
import {
  useLogoutMutation,
  useMeQuery,
  useProjectsQuery,
  useWorkloadsQuery,
} from "@/lib/queries";

export default function ProjectsPage() {
  const router = useRouter();
  const meQuery = useMeQuery();
  const logoutMutation = useLogoutMutation();
  const projectsQuery = useProjectsQuery(Boolean(meQuery.data));
  const infraQuery = useWorkloadsQuery({ kind: "infra" }, Boolean(meQuery.data));

  const [newProjectOpen, setNewProjectOpen] = useState(false);
  const [newInfraOpen, setNewInfraOpen] = useState(false);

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

  if (
    meQuery.isLoading ||
    (meQuery.isError && isUnauthorizedError(meQuery.error))
  ) {
    return (
      <div className="flex min-h-screen bg-background">
        <aside className="flex h-screen w-56 shrink-0 flex-col border-r border-border bg-surface p-3">
          <Skeleton className="mb-6 h-5 w-20" />
          <div className="flex-1 space-y-2">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
          <Skeleton className="h-10 w-full" />
        </aside>
        <main className="min-w-0 flex-1 space-y-4 px-8 py-8">
          <Skeleton className="h-5 w-28" />
          <Skeleton className="h-24 w-full" />
          <Skeleton className="h-24 w-full" />
        </main>
      </div>
    );
  }

  const user = meQuery.data?.user;
  if (!user) return null;

  const canEdit = user.role === "developer" || user.role === "admin";
  const projects = projectsQuery.data?.projects ?? [];
  const sharedInfra = (infraQuery.data?.workloads ?? []).filter(
    (w) => !w.project_id
  );

  return (
    <div className="flex min-h-screen bg-background">
      <Sidebar
        user={user}
        onLogout={handleLogout}
        loggingOut={logoutMutation.isPending}
      />

      <main className="min-w-0 flex-1 space-y-8 px-8 py-8">
        <section className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h1 className="text-base font-medium text-foreground">
                Projects
              </h1>
              <p className="text-xs text-subtle">
                Services and infrastructure grouped by project.
              </p>
            </div>
            {canEdit && (
              <Button size="sm" onClick={() => setNewProjectOpen(true)}>
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                New project
              </Button>
            )}
          </div>

          {projectsQuery.isError ? (
            <Alert variant="error">
              {getApiErrorMessage(projectsQuery.error)}
            </Alert>
          ) : projectsQuery.isLoading ? (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {Array.from({ length: 3 }).map((_, i) => (
                <Skeleton key={i} className="h-24 w-full" />
              ))}
            </div>
          ) : projects.length === 0 ? (
            <div className="rounded-md border border-border bg-surface px-4 py-10 text-center text-xs text-subtle">
              No projects yet.
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {projects.map((p) => (
                <Link
                  key={p.id}
                  href={`/projects/${p.id}`}
                  className="rounded-md border border-border bg-surface p-4 transition-colors hover:border-border-strong hover:bg-surface-elevated/40"
                >
                  <p className="text-sm font-medium text-foreground">
                    {p.name}
                  </p>
                  <p className="mt-0.5 font-mono text-[11px] text-subtle">
                    {p.slug}
                  </p>
                  {p.description && (
                    <p className="mt-2 line-clamp-2 text-xs text-muted">
                      {p.description}
                    </p>
                  )}
                </Link>
              ))}
            </div>
          )}
        </section>

        <section className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-medium text-foreground">
                Shared infrastructure
              </h2>
              <p className="text-xs text-subtle">
                Standalone infra workloads attachable across multiple projects.
              </p>
            </div>
            {canEdit && (
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setNewInfraOpen(true)}
              >
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                New shared infra
              </Button>
            )}
          </div>

          {infraQuery.isLoading ? (
            <div className="space-y-2">
              {Array.from({ length: 2 }).map((_, i) => (
                <Skeleton key={i} className="h-12 w-full" />
              ))}
            </div>
          ) : sharedInfra.length === 0 ? (
            <div className="rounded-md border border-border bg-surface px-4 py-8 text-center text-xs text-subtle">
              No shared infrastructure defined yet.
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
                  {sharedInfra.map((w) => (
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
                          <Badge>infra</Badge>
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
      </main>

      <CreateProjectModal
        open={newProjectOpen}
        onClose={() => setNewProjectOpen(false)}
        onCreated={(id) => router.push(`/projects/${id}`)}
      />
      <CreateInfraModal
        open={newInfraOpen}
        onClose={() => setNewInfraOpen(false)}
        onCreated={(id) => router.push(`/workloads/${id}`)}
      />
    </div>
  );
}
