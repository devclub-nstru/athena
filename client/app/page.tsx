"use client";

import { Loader2, LogOut } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { isUnauthorizedError } from "@/lib/api";
import { useHealthQuery, useLogoutMutation, useMeQuery } from "@/lib/queries";

export default function HomePage() {
  const router = useRouter();
  const meQuery = useMeQuery();
  const healthQuery = useHealthQuery();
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

  if (meQuery.isLoading || (meQuery.isError && isUnauthorizedError(meQuery.error))) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-background">
        <Loader2 className="h-4 w-4 animate-spin text-subtle" aria-hidden="true" />
      </main>
    );
  }

  if (!meQuery.data) {
    return (
      <main className="flex min-h-screen flex-col items-center justify-center gap-4 bg-background px-6">
        <p className="text-xs text-muted">Could not load your session.</p>
        <Button variant="secondary" size="sm" onClick={() => router.replace("/login")}>
          Go to sign in
        </Button>
      </main>
    );
  }

  const { user, auth_method, session_id } = meQuery.data;
  const health = healthQuery.data;

  return (
    <div className="min-h-screen bg-background">
      <header className="border-b border-border bg-surface">
        <div className="mx-auto flex h-12 max-w-5xl items-center justify-between px-6">
          <span className="text-sm font-medium text-foreground">Athena</span>

          <Button
            variant="ghost"
            size="sm"
            onClick={handleLogout}
            loading={logoutMutation.isPending}
          >
            <LogOut className="h-3.5 w-3.5" aria-hidden="true" />
            Sign out
          </Button>
        </div>
      </header>

      <main className="mx-auto max-w-5xl px-6 py-10">
        <div className="rounded-lg border border-border bg-surface p-6">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div className="space-y-1">
              <h1 className="text-base font-medium text-foreground">
                {user.name || user.email}
              </h1>
              <p className="font-mono text-xs text-muted">{user.email}</p>
            </div>
            <div className="flex items-center gap-2">
              <Badge>{user.role}</Badge>
              <Badge>{auth_method === "kael" ? "kael" : "backup_key"}</Badge>
            </div>
          </div>

          <div className="mt-6 border-t border-border pt-4">
            <dl className="grid grid-cols-1 gap-4 text-xs sm:grid-cols-3">
              <div>
                <dt className="text-subtle">Session</dt>
                <dd className="mt-1 font-mono text-muted">
                  {session_id.slice(0, 8)}...
                </dd>
              </div>
              <div>
                <dt className="text-subtle">Environment</dt>
                <dd className="mt-1 font-mono text-muted">
                  {health?.environment ?? "—"}
                </dd>
              </div>
              <div>
                <dt className="text-subtle">Auth mode</dt>
                <dd className="mt-1 font-mono text-muted">
                  {health?.auth.mode ?? "—"}
                </dd>
              </div>
            </dl>
          </div>
        </div>
      </main>
    </div>
  );
}
