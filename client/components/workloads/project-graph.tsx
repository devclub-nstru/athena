"use client";

import {
  Background,
  Controls,
  MarkerType,
  ReactFlow,
  type Edge,
  type Node,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useRouter } from "next/navigation";
import { useMemo } from "react";
import type { DependencyEdge, Workload, WorkloadStatus } from "@/lib/types";

interface ProjectGraphProps {
  workloads: Workload[];
  sharedInfra: Workload[];
  edges: DependencyEdge[];
}

const statusBorder: Record<WorkloadStatus, string> = {
  running: "#10b981",
  pulling: "#60a5fa",
  waiting_deps: "#f59e0b",
  degraded: "#f59e0b",
  failed: "#ef4444",
  stopped: "#3f3f46",
  pending: "#52525b",
};

export function ProjectGraph({
  workloads,
  sharedInfra,
  edges,
}: ProjectGraphProps) {
  const router = useRouter();

  const { nodes, flowEdges } = useMemo(() => {
    const services = workloads.filter((w) => w.kind === "service");
    const infra = [
      ...workloads.filter((w) => w.kind === "infra"),
      ...sharedInfra,
    ];
    const byId = new Map<string, Workload>();
    for (const w of [...services, ...infra]) {
      byId.set(w.id, w);
    }

    const builtNodes: Node[] = [];
    // Services on top row, infra on bottom row for instant readability.
    services.forEach((w, i) => {
      builtNodes.push({
        id: w.id,
        position: { x: i * 240, y: 0 },
        data: {
          label: (
            <div className="text-left">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate font-medium text-zinc-100">
                  {w.name}
                </span>
                <span className="font-mono text-[10px] text-zinc-400">
                  {w.desired_replicas}x
                </span>
              </div>
              <p className="mt-0.5 truncate font-mono text-[10px] text-zinc-400">
                {w.image}
              </p>
              <p className="mt-1 font-mono text-[10px] text-zinc-500">
                service · {w.status}
              </p>
            </div>
          ),
        },
        style: {
          width: 200,
          background: "#111113",
          color: "#fafafa",
          border: `1px solid ${statusBorder[w.status]}`,
          borderRadius: 6,
          padding: 10,
          fontSize: 12,
          cursor: "pointer",
        },
      });
    });

    infra.forEach((w, i) => {
      builtNodes.push({
        id: w.id,
        position: { x: i * 240, y: services.length > 0 ? 180 : 0 },
        data: {
          label: (
            <div className="text-left">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate font-medium text-zinc-100">
                  {w.name}
                </span>
                <span className="font-mono text-[10px] text-zinc-400">
                  {w.desired_replicas}x
                </span>
              </div>
              <p className="mt-0.5 truncate font-mono text-[10px] text-zinc-400">
                {w.image}
              </p>
              <p className="mt-1 font-mono text-[10px] text-zinc-500">
                {w.project_id ? "infra" : "shared infra"} · {w.status}
              </p>
            </div>
          ),
        },
        style: {
          width: 200,
          background: "#18181b",
          color: "#fafafa",
          border: `1px dashed ${statusBorder[w.status]}`,
          borderRadius: 6,
          padding: 10,
          fontSize: 12,
          cursor: "pointer",
        },
      });
    });

    const builtEdges: Edge[] = edges.map((e) => {
      const target = byId.get(e.depends_on_id);
      const color = target ? statusBorder[target.status] : "#52525b";
      return {
        id: `${e.workload_id}->${e.depends_on_id}`,
        source: e.workload_id,
        target: e.depends_on_id,
        animated: target?.status === "pulling" || target?.status === "waiting_deps",
        markerEnd: { type: MarkerType.ArrowClosed, color },
        style: { stroke: color, strokeWidth: 1.5 },
      };
    });

    return { nodes: builtNodes, flowEdges: builtEdges };
  }, [workloads, sharedInfra, edges]);

  if (nodes.length === 0) {
    return (
      <div className="rounded-md border border-border bg-surface px-4 py-12 text-center text-xs text-subtle">
        Add workloads or attach shared infrastructure to view the dependency graph.
      </div>
    );
  }

  return (
    <div className="h-[460px] w-full overflow-hidden rounded-md border border-border bg-background">
      <ReactFlow
        nodes={nodes}
        edges={flowEdges}
        fitView
        fitViewOptions={{ padding: 0.25 }}
        onNodeClick={(_, node) => router.push(`/workloads/${node.id}`)}
        proOptions={{ hideAttribution: true }}
      >
        <Background color="#27272a" gap={20} size={1} />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}
