"use client";

import { ChevronsUpDown, LogOut, Settings } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { SettingsModal } from "@/components/settings/settings-modal";
import type { User } from "@/lib/types";

interface SidebarProps {
  user: User;
  onLogout: () => void;
  loggingOut?: boolean;
}

const navItems = [
  { href: "/", label: "Overview", match: (p: string) => p === "/" },
  {
    href: "/projects",
    label: "Projects",
    match: (p: string) =>
      p.startsWith("/projects") || p.startsWith("/workloads"),
  },
  {
    href: "/audit",
    label: "Audit logs",
    match: (p: string) => p.startsWith("/audit"),
  },
];

export function Sidebar({ user, onLogout, loggingOut = false }: SidebarProps) {
  const pathname = usePathname();
  const [menuOpen, setMenuOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!menuOpen) return;
    function handleClickOutside(e: MouseEvent) {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    }
    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") setMenuOpen(false);
    }
    document.addEventListener("mousedown", handleClickOutside);
    window.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      window.removeEventListener("keydown", handleKeyDown);
    };
  }, [menuOpen]);

  return (
    <>
      <aside className="flex h-screen w-56 shrink-0 flex-col border-r border-border bg-surface sticky top-0">
        <div className="flex h-12 items-center border-b border-border px-4">
          <Link href="/" className="text-sm font-medium text-foreground">
            Athena
          </Link>
        </div>

        <nav className="flex-1 space-y-0.5 px-2 py-3 text-xs">
          {navItems.map((item) => {
            const active = item.match(pathname);
            return (
              <Link
                key={item.href}
                href={item.href}
                className={[
                  "block rounded-md px-2.5 py-2 font-medium transition-colors",
                  active
                    ? "bg-surface-elevated text-foreground"
                    : "text-subtle hover:bg-surface-elevated/60 hover:text-foreground",
                ].join(" ")}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div ref={menuRef} className="relative border-t border-border p-2">
          {menuOpen && (
            <div
              role="menu"
              className="absolute right-2 bottom-full left-2 mb-1.5 overflow-hidden rounded-md border border-border bg-surface-elevated p-1"
            >
              <button
                type="button"
                role="menuitem"
                onClick={() => {
                  setMenuOpen(false);
                  setSettingsOpen(true);
                }}
                className="flex w-full items-center gap-2 rounded px-2.5 py-2 text-left text-xs text-foreground transition-colors hover:bg-zinc-800 cursor-pointer"
              >
                <Settings className="h-3.5 w-3.5 text-subtle" aria-hidden="true" />
                Settings
              </button>
              <button
                type="button"
                role="menuitem"
                disabled={loggingOut}
                onClick={() => {
                  setMenuOpen(false);
                  onLogout();
                }}
                className="flex w-full items-center gap-2 rounded px-2.5 py-2 text-left text-xs text-foreground transition-colors hover:bg-zinc-800 disabled:opacity-50 cursor-pointer"
              >
                <LogOut className="h-3.5 w-3.5 text-subtle" aria-hidden="true" />
                Sign out
              </button>
            </div>
          )}

          <button
            type="button"
            onClick={() => setMenuOpen((o) => !o)}
            className="flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-2 text-left transition-colors hover:bg-surface-elevated cursor-pointer"
          >
            <div className="min-w-0">
              <p className="truncate text-xs font-medium text-foreground">
                {user.name || user.email}
              </p>
              <p className="truncate text-[11px] text-subtle">{user.role}</p>
            </div>
            <ChevronsUpDown
              className="h-3.5 w-3.5 shrink-0 text-subtle"
              aria-hidden="true"
            />
          </button>
        </div>
      </aside>

      <SettingsModal
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
      />
    </>
  );
}
