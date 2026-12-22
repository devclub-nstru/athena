import { Badge } from "@/components/ui/badge";
import type { WorkloadStatus } from "@/lib/types";

const statusStyles: Record<WorkloadStatus, string> = {
  running: "border-emerald-900/60 bg-emerald-950/30 text-emerald-300",
  pulling: "border-blue-900/60 bg-blue-950/30 text-blue-300",
  waiting_deps: "border-amber-900/60 bg-amber-950/30 text-amber-300",
  degraded: "border-amber-900/60 bg-amber-950/30 text-amber-300",
  failed: "border-red-900/60 bg-red-950/30 text-red-300",
  stopped: "border-border text-subtle",
  pending: "border-border text-muted",
};

export function WorkloadStatusBadge({ status }: { status: WorkloadStatus }) {
  return <Badge className={statusStyles[status]}>{status}</Badge>;
}
