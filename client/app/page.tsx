"use client";

import { AppShell } from "@/components/layout/app-shell";
import { SystemOverview } from "@/components/overview/system-overview";
import { Badge } from "@/components/ui/badge";

export default function HomePage() {
  return (
    <AppShell>
      {({ user, authMethod, sessionId, canEdit }) =>
        canEdit ? (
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
                  <Badge>{authMethod === "kael" ? "kael" : "backup_key"}</Badge>
                </div>
              </div>

              <div className="mt-5 border-t border-border pt-4 text-xs">
                <span className="text-subtle">Session </span>
                <span className="font-mono text-muted">
                  {sessionId.slice(0, 8)}
                </span>
              </div>
            </div>
          </>
        )
      }
    </AppShell>
  );
}
