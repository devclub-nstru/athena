"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { Sidebar } from "@/components/layout/sidebar";
import { SystemOverview } from "@/components/overview/system-overview";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { isUnauthorizedError } from "@/lib/api";
import { useLogoutMutation, useMeQuery } from "@/lib/queries";

export default function HomePage() {
  const router = useRouter();
  const meQuery = useMeQuery();
  const logoutMutation = useLogoutMutation();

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
          </div>
          <Skeleton className="h-10 w-full" />
        </aside>
        <main className="min-w-0 flex-1 px-8 py-8">
          <Skeleton className="h-5 w-28" />
          <div className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-24 w-full" />
            ))}
          </div>
        </main>
      </div>
    );
  }

  if (!meQuery.data) {
    return (
      <main className="flex min-h-screen flex-col items-center justify-center gap-4 bg-background px-6">
        <p className="text-xs text-muted">Could not load your session.</p>
        <Button
          variant="secondary"
          size="sm"
          onClick={() => router.replace("/login")}
        >
          Go to sign in
        </Button>
      </main>
    );
  }

  const { user, auth_method, session_id } = meQuery.data;
  const isOperator = user.role === "developer" || user.role === "admin";

  return (
    <div className="flex min-h-screen bg-background">
      <Sidebar
        user={user}
        onLogout={handleLogout}
        loggingOut={logoutMutation.isPending}
      />

      <main className="min-w-0 flex-1 px-8 py-8">
        {isOperator ? (
          <SystemOverview />
        ) : (
          <>
            <h1 className="text-base font-medium text-foreground">Overview</h1>

            <div className="mt-6 max-w-2xl rounded-lg border border-border bg-surface p-5">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="space-y-1">
                  <p className="text-sm font-medium text-foreground">
                    {user.name || user.email}
                  </p>
                  <p className="font-mono text-xs text-muted">{user.email}</p>
                </div>
                <div className="flex items-center gap-2">
                  <Badge>{user.role}</Badge>
                  <Badge>{auth_method === "kael" ? "kael" : "backup_key"}</Badge>
                </div>
              </div>

              <div className="mt-5 border-t border-border pt-4 text-xs">
                <span className="text-subtle">Session </span>
                <span className="font-mono text-muted">
                  {session_id.slice(0, 8)}
                </span>
              </div>
            </div>
          </>
        )}
      </main>
    </div>
  );
}
