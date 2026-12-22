"use client";

import { KeyRound, MonitorSmartphone, X } from "lucide-react";
import { useEffect, useState } from "react";
import { BackupKeysTab } from "@/components/settings/backup-keys-tab";
import { SessionsTab } from "@/components/settings/sessions-tab";

type SettingsTab = "sessions" | "backup_keys";

interface SettingsModalProps {
  open: boolean;
  onClose: () => void;
  initialTab?: SettingsTab;
}

const tabs: { id: SettingsTab; label: string; icon: typeof KeyRound }[] = [
  { id: "sessions", label: "Sessions", icon: MonitorSmartphone },
  { id: "backup_keys", label: "Backup keys", icon: KeyRound },
];

export function SettingsModal({
  open,
  onClose,
  initialTab = "sessions",
}: SettingsModalProps) {
  const [activeTab, setActiveTab] = useState<SettingsTab>(initialTab);

  useEffect(() => {
    if (!open) return;
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") onClose();
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Settings"
        className="flex h-[520px] max-h-[85vh] w-full max-w-3xl flex-col overflow-hidden rounded-lg border border-border bg-surface sm:flex-row"
        onClick={(e) => e.stopPropagation()}
      >
        <aside className="flex shrink-0 flex-row gap-1 border-b border-border bg-background p-3 sm:w-48 sm:flex-col sm:border-r sm:border-b-0">
          <p className="mb-2 hidden px-2.5 text-xs font-medium text-subtle sm:block">
            Settings
          </p>
          {tabs.map((tab) => {
            const Icon = tab.icon;
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setActiveTab(tab.id)}
                className={[
                  "flex items-center gap-2 rounded-md px-2.5 py-2 text-left text-xs font-medium transition-colors cursor-pointer",
                  active
                    ? "bg-surface-elevated text-foreground"
                    : "text-subtle hover:bg-surface hover:text-foreground",
                ].join(" ")}
              >
                <Icon className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span>{tab.label}</span>
              </button>
            );
          })}
        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex items-center justify-between border-b border-border px-5 py-3">
            <h2 className="text-sm font-medium text-foreground">
              {activeTab === "sessions" ? "Sessions" : "Backup keys"}
            </h2>
            <button
              type="button"
              onClick={onClose}
              aria-label="Close settings"
              className="rounded p-1 text-subtle transition-colors hover:bg-surface-elevated hover:text-foreground cursor-pointer"
            >
              <X className="h-4 w-4" aria-hidden="true" />
            </button>
          </div>

          <div className="flex-1 overflow-y-auto p-5">
            {activeTab === "sessions" ? <SessionsTab /> : <BackupKeysTab />}
          </div>
        </div>
      </div>
    </div>
  );
}
