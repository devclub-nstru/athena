"use client";

import { KeyRound, Upload } from "lucide-react";
import { useRef, useState, type DragEvent, type FormEvent } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { getApiErrorMessage } from "@/lib/api";
import { useBackupKeyLoginMutation } from "@/lib/queries";

interface BackupKeyFormProps {
  onSuccess: () => void;
  onCancel?: () => void;
}

export function BackupKeyForm({ onSuccess, onCancel }: BackupKeyFormProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [mode, setMode] = useState<"upload" | "paste">("upload");
  const [file, setFile] = useState<File | null>(null);
  const [pemText, setPemText] = useState("");
  const [dragging, setDragging] = useState(false);
  const [localError, setLocalError] = useState<string | null>(null);

  const loginMutation = useBackupKeyLoginMutation();

  function handleDrop(e: DragEvent<HTMLButtonElement>) {
    e.preventDefault();
    setDragging(false);
    const dropped = e.dataTransfer.files?.[0];
    if (dropped) {
      setFile(dropped);
      setLocalError(null);
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setLocalError(null);

    if (mode === "upload") {
      if (!file) {
        setLocalError("Select a .pem backup key file first.");
        return;
      }
      try {
        await loginMutation.mutateAsync(file);
        onSuccess();
      } catch {
        // Rendered via loginMutation.error
      }
      return;
    }

    const trimmed = pemText.trim();
    if (!trimmed) {
      setLocalError("Paste your signed backup key PEM.");
      return;
    }
    try {
      await loginMutation.mutateAsync(trimmed);
      onSuccess();
    } catch {
      // Rendered via loginMutation.error
    }
  }

  const errorMessage =
    localError ??
    (loginMutation.error ? getApiErrorMessage(loginMutation.error) : null);

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <div className="flex items-center justify-between text-xs">
        <span className="inline-flex items-center gap-1.5 text-muted">
          <KeyRound className="h-3.5 w-3.5" aria-hidden="true" />
          Backup key
        </span>
        <button
          type="button"
          onClick={() => {
            setMode((m) => (m === "upload" ? "paste" : "upload"));
            setLocalError(null);
            loginMutation.reset();
          }}
          className="text-subtle transition-colors hover:text-foreground cursor-pointer"
        >
          {mode === "upload" ? "Paste PEM instead" : "Upload file instead"}
        </button>
      </div>

      {mode === "upload" ? (
        <div>
          <input
            ref={inputRef}
            type="file"
            accept=".pem,.key,.txt"
            className="hidden"
            onChange={(e) => {
              const selected = e.target.files?.[0] ?? null;
              setFile(selected);
              setLocalError(null);
            }}
          />
          <button
            type="button"
            onClick={() => inputRef.current?.click()}
            onDragOver={(e) => {
              e.preventDefault();
              setDragging(true);
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={handleDrop}
            className={[
              "flex w-full flex-col items-center justify-center gap-2 rounded-md border border-dashed px-4 py-7 text-center transition-colors cursor-pointer",
              dragging
                ? "border-border-strong bg-surface-elevated"
                : "border-border bg-background hover:border-border-strong hover:bg-surface-elevated/50",
            ].join(" ")}
          >
            <Upload className="h-4 w-4 text-subtle" aria-hidden="true" />
            {file ? (
              <div className="space-y-0.5">
                <p className="font-mono text-xs text-foreground">{file.name}</p>
                <p className="text-[11px] text-subtle">Click to replace</p>
              </div>
            ) : (
              <div className="space-y-0.5">
                <p className="text-xs text-muted">
                  Drop your <span className="font-mono text-foreground">.pem</span> key here
                </p>
                <p className="text-[11px] text-subtle">or click to browse</p>
              </div>
            )}
          </button>
        </div>
      ) : (
        <textarea
          value={pemText}
          onChange={(e) => {
            setPemText(e.target.value);
            setLocalError(null);
          }}
          rows={6}
          spellCheck={false}
          placeholder={"-----BEGIN ATHENA BACKUP KEY-----\n...\n-----END ATHENA BACKUP KEY-----"}
          className="w-full rounded-md border border-border bg-background p-3 font-mono text-[11px] leading-relaxed text-foreground placeholder:text-subtle focus:border-border-strong focus:outline-none"
        />
      )}

      {errorMessage && <Alert variant="error">{errorMessage}</Alert>}

      <Button type="submit" fullWidth loading={loginMutation.isPending}>
        Sign in with backup key
      </Button>

      {onCancel && (
        <div className="text-center">
          <button
            type="button"
            onClick={onCancel}
            className="text-xs text-subtle transition-colors hover:text-foreground cursor-pointer"
          >
            Back to Kael sign in
          </button>
        </div>
      )}
    </form>
  );
}
