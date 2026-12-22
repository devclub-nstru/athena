"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { AuditTable } from "@/components/audit/audit-table";
import { Sidebar } from "@/components/layout/sidebar";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Select, type SelectOption } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { getApiErrorMessage, isUnauthorizedError } from "@/lib/api";
import {
  useAuditLogsQuery,
  useLogoutMutation,
  useMeQuery,
} from "@/lib/queries";
import type { AuditOutcome } from "@/lib/types";

const PAGE_SIZE = 25;

const OUTCOME_OPTIONS: SelectOption<AuditOutcome | "">[] = [
  { value: "", label: "All outcomes" },
  { value: "success", label: "success" },
  { value: "failure", label: "failure" },
  { value: "denied", label: "denied" },
];

export default function AuditPage() {
  const router = useRouter();
  const meQuery = useMeQuery();
  const logoutMutation = useLogoutMutation();

  const [action, setAction] = useState("");
  const [outcome, setOutcome] = useState<AuditOutcome | "">("");
  const [actorId, setActorId] = useState("");
  const [offset, setOffset] = useState(0);

  useEffect(() => {
    if (meQuery.isError && isUnauthorizedError(meQuery.error)) {
      router.replace("/login");
    }
  }, [meQuery.isError, meQuery.error, router]);

  const user = meQuery.data?.user;
  const canViewAll = user?.role === "developer" || user?.role === "admin";

  const logsQuery = useAuditLogsQuery(
    {
      action,
      outcome,
      actor_id: canViewAll ? actorId : undefined,
      limit: PAGE_SIZE,
      offset,
    },
    Boolean(user)
  );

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
          <Skeleton className="mt-2 h-3.5 w-64" />
          <div className="mt-6 flex gap-2.5">
            <Skeleton className="h-8 w-64" />
            <Skeleton className="h-8 w-32" />
            <Skeleton className="h-8 w-60" />
          </div>
          <div className="mt-4 space-y-2 rounded-md border border-border bg-surface p-3">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-8 w-full" />
            ))}
          </div>
        </main>
      </div>
    );
  }

  if (!user) return null;

  const logs = logsQuery.data?.logs ?? [];
  const total = logsQuery.data?.total ?? 0;
  const from = total === 0 ? 0 : offset + 1;
  const to = Math.min(offset + logs.length, total);
  const hasPrev = offset > 0;
  const hasNext = offset + PAGE_SIZE < total;

  return (
    <div className="flex min-h-screen bg-background">
      <Sidebar
        user={user}
        onLogout={handleLogout}
        loggingOut={logoutMutation.isPending}
      />

      <main className="min-w-0 flex-1 px-8 py-8">
        <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
          <div className="space-y-1">
            <h1 className="text-base font-medium text-foreground">
              Audit logs
            </h1>
            <p className="text-xs text-subtle">
              {canViewAll
                ? "Platform-wide security and operational events."
                : "Showing your own activity logs only."}
            </p>
          </div>
        </div>

        <div className="mb-4 flex flex-wrap items-center gap-2.5">
          <input
            type="text"
            value={action}
            onChange={(e) => {
              setAction(e.target.value);
              setOffset(0);
            }}
            placeholder="Filter by action (e.g. auth.login.kael)"
            className="h-8 w-64 rounded-md border border-border bg-surface px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
          />

          <Select
            value={outcome}
            onChange={(val) => {
              setOutcome(val);
              setOffset(0);
            }}
            options={OUTCOME_OPTIONS}
            ariaLabel="Filter by outcome"
          />

          {canViewAll && (
            <input
              type="text"
              value={actorId}
              onChange={(e) => {
                setActorId(e.target.value);
                setOffset(0);
              }}
              placeholder="Actor ID (UUID)"
              className="h-8 w-60 rounded-md border border-border bg-surface px-2.5 font-mono text-xs text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
            />
          )}

          {(action || outcome || actorId) && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setAction("");
                setOutcome("");
                setActorId("");
                setOffset(0);
              }}
            >
              Clear
            </Button>
          )}
        </div>

        {logsQuery.isError ? (
          <Alert variant="error">{getApiErrorMessage(logsQuery.error)}</Alert>
        ) : logsQuery.isLoading ? (
          <div className="overflow-hidden rounded-md border border-border bg-surface">
            <div className="border-b border-border bg-background px-3.5 py-2.5">
              <Skeleton className="h-3.5 w-full max-w-md" />
            </div>
            <div className="divide-y divide-border">
              {Array.from({ length: 6 }).map((_, i) => (
                <div key={i} className="flex items-center gap-4 px-3.5 py-3">
                  <Skeleton className="h-3.5 w-32" />
                  <Skeleton className="h-3.5 w-40" />
                  <Skeleton className="h-5 w-16" />
                  <Skeleton className="h-3.5 w-24" />
                  <Skeleton className="h-3.5 flex-1" />
                </div>
              ))}
            </div>
          </div>
        ) : (
          <>
            <AuditTable logs={logs} />

            <div className="mt-4 flex items-center justify-between text-xs text-subtle">
              <span className="font-mono">
                {total === 0 ? "0 results" : `Showing ${from}-${to} of ${total}`}
              </span>
              <div className="flex items-center gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={!hasPrev || logsQuery.isFetching}
                  onClick={() => setOffset((o) => Math.max(0, o - PAGE_SIZE))}
                >
                  <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
                  Previous
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={!hasNext || logsQuery.isFetching}
                  onClick={() => setOffset((o) => o + PAGE_SIZE)}
                >
                  Next
                  <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
              </div>
            </div>
          </>
        )}
      </main>
    </div>
  );
}
