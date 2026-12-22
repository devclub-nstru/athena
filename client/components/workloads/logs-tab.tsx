"use client";

import { ArrowDown, Check, Copy, RotateCw } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { api } from "@/lib/api";
import type { WorkloadInstance, WorkloadLogsResponse } from "@/lib/types";

interface LogsTabProps {
  workloadId: string;
  instances: WorkloadInstance[];
}

type StreamState = "connecting" | "live" | "closed" | "error";

const MAX_LINES = 1000;

export function LogsTab({ workloadId, instances }: LogsTabProps) {
  const [replica, setReplica] = useState("0");
  const [lines, setLines] = useState<string[]>([]);
  const [loadingPast, setLoadingPast] = useState(false);
  const [state, setState] = useState<StreamState>("connecting");
  const [reconnectTick, setReconnectTick] = useState(0);
  const [copied, setCopied] = useState(false);
  const [autoScroll, setAutoScroll] = useState(true);
  const preRef = useRef<HTMLPreElement>(null);

  useEffect(() => {
    if (instances.length === 0) return;

    let cancelled = false;
    let es: EventSource | null = null;

    setLines([]);
    setLoadingPast(true);
    setState("connecting");

    async function loadAndStream() {
      // 1. Fetch all recent past logs immediately via JSON (never buffered by proxy).
      try {
        const res = await api.get<WorkloadLogsResponse>(
          `/api/workloads/${encodeURIComponent(workloadId)}/logs`,
          { params: { replica: Number(replica) || 0, tail: 500 } }
        );
        if (!cancelled) {
          const past = res.data.logs
            ? res.data.logs.split(/\r?\n/).filter((l, i, arr) => i < arr.length - 1 || l !== "")
            : [];
          setLines(past.slice(-MAX_LINES));
        }
      } catch {
        // Continue to open SSE stream even if snapshot fails.
      } finally {
        if (!cancelled) setLoadingPast(false);
      }

      if (cancelled) return;

      // 2. Stream only new upcoming log lines live via SSE (tail=0 avoids duplicates).
      const streamUrl = `/api/workloads/${encodeURIComponent(workloadId)}/logs/stream?replica=${encodeURIComponent(replica)}&tail=0`;
      es = new EventSource(streamUrl, { withCredentials: true });

      es.onopen = () => {
        if (!cancelled) setState("live");
      };

      es.onmessage = (event) => {
        if (cancelled) return;
        const line = event.data;
        setLines((prev) => {
          if (prev.length >= MAX_LINES) {
            return [...prev.slice(prev.length - MAX_LINES + 1), line];
          }
          return [...prev, line];
        });
      };

      es.addEventListener("end", () => {
        if (!cancelled) setState("closed");
        es?.close();
      });

      es.onerror = () => {
        if (!cancelled) setState("error");
        es?.close();
      };
    }

    loadAndStream();

    return () => {
      cancelled = true;
      es?.close();
    };
  }, [workloadId, replica, instances.length, reconnectTick]);

  // Keep scrolled to bottom whenever new log lines arrive and auto-scroll is active.
  useEffect(() => {
    if (!autoScroll || !preRef.current) return;
    preRef.current.scrollTop = preRef.current.scrollHeight;
  }, [lines, autoScroll]);

  function handleScroll() {
    const el = preRef.current;
    if (!el) return;
    const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
    setAutoScroll(distanceFromBottom < 40);
  }

  function scrollToBottom() {
    const el = preRef.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
    setAutoScroll(true);
  }

  const joined = lines.join("\n");

  async function handleCopy() {
    await navigator.clipboard.writeText(joined);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  }

  const stateLabel: Record<StreamState, string> = {
    connecting: "Connecting...",
    live: "Live",
    closed: "Stream ended",
    error: "Disconnected",
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-3">
          {instances.length > 1 && (
            <Select
              value={replica}
              onChange={setReplica}
              ariaLabel="Select replica"
              options={instances.map((inst) => ({
                value: String(inst.replica_index),
                label: `Replica #${inst.replica_index}`,
              }))}
            />
          )}
          {instances.length > 0 && (
            <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-subtle">
              <span
                className={[
                  "h-1.5 w-1.5 rounded-full",
                  state === "live"
                    ? "bg-emerald-500"
                    : state === "connecting"
                      ? "bg-amber-500"
                      : "bg-zinc-600",
                ].join(" ")}
                aria-hidden="true"
              />
              {stateLabel[state]}
            </span>
          )}
        </div>

        <div className="flex items-center gap-2">
          {!autoScroll && instances.length > 0 && (
            <Button variant="secondary" size="sm" onClick={scrollToBottom}>
              <ArrowDown className="h-3 w-3" aria-hidden="true" />
              Scroll to bottom
            </Button>
          )}
          <Button
            variant="secondary"
            size="sm"
            disabled={!joined}
            onClick={handleCopy}
          >
            {copied ? (
              <Check className="h-3 w-3" aria-hidden="true" />
            ) : (
              <Copy className="h-3 w-3" aria-hidden="true" />
            )}
            {copied ? "Copied" : "Copy"}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={instances.length === 0}
            onClick={() => setReconnectTick((t) => t + 1)}
          >
            <RotateCw className="h-3 w-3" aria-hidden="true" />
            Reconnect
          </Button>
        </div>
      </div>

      {instances.length === 0 ? (
        <div className="rounded-md border border-border bg-surface px-4 py-10 text-center text-xs text-subtle">
          No running container instances yet. Logs will stream once the
          scheduler starts a container.
        </div>
      ) : loadingPast && lines.length === 0 ? (
        <div className="space-y-2 rounded-md border border-border bg-background p-4">
          {Array.from({ length: 10 }).map((_, i) => (
            <Skeleton key={i} className="h-3.5 w-full" />
          ))}
        </div>
      ) : (
        <pre
          ref={preRef}
          onScroll={handleScroll}
          className="h-[480px] overflow-auto rounded-md border border-border bg-background p-4 font-mono text-[11px] leading-relaxed text-zinc-300 whitespace-pre-wrap break-words"
        >
          {joined || "No log output yet."}
        </pre>
      )}
    </div>
  );
}
