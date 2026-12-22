"use client";

import { useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { Sidebar } from "@/components/layout/sidebar";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { isUnauthorizedError } from "@/lib/api";
import { useLogoutMutation, useMeQuery } from "@/lib/queries";
import type { MeResponse, User } from "@/lib/types";

export interface AppSession {
  user: User;
  authMethod: MeResponse["auth_method"];
  sessionId: string;
  canEdit: boolean;
}

export function isOperatorRole(role: User["role"]): boolean {
  return role === "developer" || role === "admin";
}

interface AppShellProps {
  mainClassName?: string;
  children: (session: AppSession) => ReactNode;
}

export function AppShell({
  mainClassName = "min-w-0 flex-1 px-8 py-8",
  children,
}: AppShellProps) {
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
            <Skeleton className="h-8 w-full" />
          </div>
          <Skeleton className="h-10 w-full" />
        </aside>
        <main className="min-w-0 flex-1 space-y-4 px-8 py-8">
          <Skeleton className="h-5 w-36" />
          <Skeleton className="h-24 w-full" />
          <Skeleton className="h-24 w-full" />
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

  return (
    <div className="flex min-h-screen bg-background">
      <Sidebar
        user={user}
        onLogout={handleLogout}
        loggingOut={logoutMutation.isPending}
      />
      <main className={mainClassName}>
        {children({
          user,
          authMethod: auth_method,
          sessionId: session_id,
          canEdit: isOperatorRole(user.role),
        })}
      </main>
    </div>
  );
}
