import { Skeleton } from "@/components/ui/skeleton";

export function OverviewSkeleton() {
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {Array.from({ length: 4 }).map((_, i) => (
          <div
            key={i}
            className="space-y-2 rounded-md border border-border bg-surface p-4"
          >
            <Skeleton className="h-3 w-16" />
            <Skeleton className="h-6 w-24" />
            <Skeleton className="h-3 w-32" />
            <Skeleton className="mt-2 h-1 w-full" />
          </div>
        ))}
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div className="rounded-md border border-border bg-surface p-4">
          <Skeleton className="mb-4 h-4 w-36" />
          <Skeleton className="h-48 w-full" />
        </div>
        <div className="rounded-md border border-border bg-surface p-4">
          <Skeleton className="mb-4 h-4 w-36" />
          <Skeleton className="h-48 w-full" />
        </div>
      </div>

      <div className="space-y-4 rounded-md border border-border bg-surface p-4">
        <Skeleton className="h-4 w-44" />
        <Skeleton className="h-2.5 w-full" />
        <Skeleton className="h-2.5 w-full" />
      </div>

      <div className="space-y-2 rounded-md border border-border bg-surface p-4">
        <Skeleton className="mb-3 h-4 w-40" />
        {Array.from({ length: 4 }).map((_, i) => (
          <Skeleton key={i} className="h-9 w-full" />
        ))}
      </div>
    </div>
  );
}
