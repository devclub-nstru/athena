type DotState = "up" | "degraded" | "down" | "unknown";

const dotColor: Record<DotState, string> = {
  up: "bg-emerald-500",
  degraded: "bg-amber-500",
  down: "bg-red-500",
  unknown: "bg-zinc-600",
};

export function StatusDot({
  state,
  label,
}: {
  state: DotState;
  label: string;
}) {
  return (
    <span className="inline-flex items-center gap-1.5 text-[11px] text-subtle">
      <span
        className={`h-1.5 w-1.5 rounded-full ${dotColor[state]}`}
        aria-hidden="true"
      />
      <span>{label}</span>
    </span>
  );
}
