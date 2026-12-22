"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { BackupKeyForm } from "@/components/auth/backup-key-form";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { getApiErrorMessage } from "@/lib/api";
import { useHealthQuery } from "@/lib/queries";

const ERROR_LABELS: Record<string, string> = {
  access_denied: "Access was denied by Kael.",
  auth_failed: "Authentication failed. Please try again.",
  invalid_state: "Login session expired. Please try again.",
};

export function LoginCard() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [showBackupKey, setShowBackupKey] = useState(false);

  const healthQuery = useHealthQuery();
  const health = healthQuery.data;
  const authMode = health?.auth.mode;
  const kaelAvailable = Boolean(health?.auth.kael);

  const callbackError = searchParams.get("error");
  const callbackErrorText = callbackError
    ? ERROR_LABELS[callbackError] ?? `Sign in failed (${callbackError}).`
    : null;

  function handleSuccess() {
    router.replace("/");
  }

  return (
    <div className="w-full max-w-[340px]">
      <h1 className="mb-6 text-lg font-medium tracking-tight text-foreground">
        Athena
      </h1>

      <div className="space-y-4">
        {callbackErrorText && <Alert variant="error">{callbackErrorText}</Alert>}

        {healthQuery.isLoading ? (
          <div className="space-y-3">
            <Skeleton className="h-10 w-full" />
            <div className="flex justify-center">
              <Skeleton className="h-3.5 w-36" />
            </div>
          </div>
        ) : healthQuery.isError ? (
          <div className="space-y-3">
            <Alert variant="error">
              {getApiErrorMessage(healthQuery.error)}
            </Alert>
            <Button
              variant="secondary"
              fullWidth
              onClick={() => healthQuery.refetch()}
            >
              Retry
            </Button>
          </div>
        ) : authMode === "disabled" ? (
          <div className="space-y-3">
            <Alert variant="warning">
              Login is disabled because{" "}
              <span className="font-mono">AUTH_PRIVATE_KEY_PATH</span> is not
              set on the server.
            </Alert>
            <Button
              variant="secondary"
              fullWidth
              onClick={() => healthQuery.refetch()}
            >
              Retry
            </Button>
          </div>
        ) : kaelAvailable && !showBackupKey ? (
          <div className="space-y-3">
            <a
              href="/api/auth/kael/login"
              className="inline-flex h-10 w-full items-center justify-center rounded-md bg-foreground px-4 text-sm font-medium text-background transition-colors hover:bg-zinc-200"
            >
              Sign in with Kael
            </a>

            <div className="text-center">
              <button
                type="button"
                onClick={() => setShowBackupKey(true)}
                className="text-xs text-subtle transition-colors hover:text-foreground cursor-pointer"
              >
                Sign in using backup key
              </button>
            </div>
          </div>
        ) : (
          <BackupKeyForm
            onSuccess={handleSuccess}
            onCancel={kaelAvailable ? () => setShowBackupKey(false) : undefined}
          />
        )}
      </div>
    </div>
  );
}
