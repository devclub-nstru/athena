import type { ReactNode } from "react";

export function Badge({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <span
      className={`inline-flex items-center rounded border border-border bg-surface-elevated px-2 py-0.5 font-mono text-[11px] text-muted ${className}`}
    >
      {children}
    </span>
  );
}
