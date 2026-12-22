"use client";

import { AlertTriangle, X } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";

interface ConfirmTypeModalProps {
  open: boolean;
  title: string;
  description: string;
  confirmText: string;
  confirmLabel: string;
  loading?: boolean;
  onConfirm: () => void | Promise<void>;
  onClose: () => void;
}

export function ConfirmTypeModal({
  open,
  title,
  description,
  confirmText,
  confirmLabel,
  loading = false,
  onConfirm,
  onClose,
}: ConfirmTypeModalProps) {
  const [typed, setTyped] = useState("");

  useEffect(() => {
    if (!open) {
      setTyped("");
      return;
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") onClose();
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  const matches = typed.trim() === confirmText;

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!matches) return;
    await onConfirm();
    setTyped("");
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className="w-full max-w-md rounded-lg border border-red-900/60 bg-surface"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-border px-5 py-3">
          <div className="flex items-center gap-2 text-sm font-medium text-red-200">
            <AlertTriangle className="h-4 w-4 text-red-400" aria-hidden="true" />
            {title}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="rounded p-1 text-subtle hover:bg-surface-elevated hover:text-foreground cursor-pointer"
          >
            <X className="h-4 w-4" aria-hidden="true" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4 p-5">
          <p className="text-xs leading-relaxed text-muted">{description}</p>

          <div className="space-y-1.5">
            <label
              htmlFor="confirm-type-input"
              className="block text-xs text-subtle"
            >
              Type{" "}
              <span className="font-mono font-medium text-foreground">
                {confirmText}
              </span>{" "}
              to confirm
            </label>
            <input
              id="confirm-type-input"
              type="text"
              autoComplete="off"
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              placeholder={confirmText}
              className="h-9 w-full rounded-md border border-border bg-background px-3 font-mono text-xs text-foreground placeholder:text-subtle focus:border-red-700 focus:outline-none"
            />
          </div>

          <div className="flex justify-end gap-2 pt-1">
            <Button variant="secondary" size="sm" onClick={onClose}>
              Cancel
            </Button>
            <Button
              type="submit"
              variant="danger"
              size="sm"
              disabled={!matches}
              loading={loading}
            >
              {confirmLabel}
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}
