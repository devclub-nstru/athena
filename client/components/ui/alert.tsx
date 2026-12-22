import type { ReactNode } from "react";

type AlertVariant = "error" | "warning" | "info";

interface AlertProps {
  variant?: AlertVariant;
  title?: string;
  children: ReactNode;
  className?: string;
}

const styles: Record<AlertVariant, string> = {
  error: "border-red-900/60 bg-red-950/30 text-red-200",
  warning: "border-amber-900/60 bg-amber-950/30 text-amber-200",
  info: "border-border bg-surface-elevated text-muted",
};

export function Alert({
  variant = "info",
  title,
  children,
  className = "",
}: AlertProps) {
  return (
    <div
      role="alert"
      className={`rounded-md border px-3 py-2.5 text-xs leading-relaxed ${styles[variant]} ${className}`}
    >
      {title && <p className="mb-0.5 font-medium text-foreground">{title}</p>}
      <div>{children}</div>
    </div>
  );
}
