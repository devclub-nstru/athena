"use client";

import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { formatPercent, formatRate } from "@/lib/format";
import type { HistoryPoint } from "@/lib/types";

interface TrendChartsProps {
  history: HistoryPoint[];
}

function formatTickTime(iso: string): string {
  const d = new Date(iso);
  return d.toLocaleTimeString([], { minute: "2-digit", second: "2-digit" });
}

export function TrendCharts({ history }: TrendChartsProps) {
  const data = history.map((pt) => ({
    ...pt,
    time: formatTickTime(pt.timestamp),
  }));

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <section className="rounded-md border border-border bg-surface p-4">
        <div className="mb-4 flex items-center justify-between">
          <div>
            <h2 className="text-xs font-medium text-foreground">
              CPU &amp; Memory
            </h2>
            <p className="text-[11px] text-subtle">Last 10 minutes</p>
          </div>
          <div className="flex items-center gap-3 text-[11px] text-subtle">
            <span className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-sm bg-zinc-100" />
              CPU
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-sm bg-blue-400" />
              Memory
            </span>
          </div>
        </div>

        <div className="h-48 w-full">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart
              data={data}
              margin={{ top: 4, right: 4, left: -24, bottom: 0 }}
            >
              <CartesianGrid
                stroke="#27272a"
                strokeDasharray="3 3"
                vertical={false}
              />
              <XAxis
                dataKey="time"
                tick={{ fill: "#71717a", fontSize: 10 }}
                axisLine={false}
                tickLine={false}
                minTickGap={24}
              />
              <YAxis
                domain={[0, 100]}
                tick={{ fill: "#71717a", fontSize: 10 }}
                axisLine={false}
                tickLine={false}
                tickFormatter={(v) => `${v}%`}
              />
              <Tooltip
                contentStyle={{
                  backgroundColor: "#18181b",
                  border: "1px solid #27272a",
                  borderRadius: "6px",
                  fontSize: "11px",
                  color: "#fafafa",
                }}
                formatter={(value, name) => [
                  formatPercent(Number(value)),
                  name === "cpu_percent" ? "CPU" : "Memory",
                ]}
              />
              <Area
                type="monotone"
                dataKey="cpu_percent"
                stroke="#f4f4f5"
                strokeWidth={1.5}
                fill="#f4f4f5"
                fillOpacity={0.08}
                isAnimationActive={false}
              />
              <Area
                type="monotone"
                dataKey="memory_percent"
                stroke="#60a5fa"
                strokeWidth={1.5}
                fill="#60a5fa"
                fillOpacity={0.08}
                isAnimationActive={false}
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      </section>

      <section className="rounded-md border border-border bg-surface p-4">
        <div className="mb-4 flex items-center justify-between">
          <div>
            <h2 className="text-xs font-medium text-foreground">
              Network throughput
            </h2>
            <p className="text-[11px] text-subtle">Host RX / TX rate</p>
          </div>
          <div className="flex items-center gap-3 text-[11px] text-subtle">
            <span className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-sm bg-emerald-400" />
              RX
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-sm bg-zinc-400" />
              TX
            </span>
          </div>
        </div>

        <div className="h-48 w-full">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart
              data={data}
              margin={{ top: 4, right: 4, left: -12, bottom: 0 }}
            >
              <CartesianGrid
                stroke="#27272a"
                strokeDasharray="3 3"
                vertical={false}
              />
              <XAxis
                dataKey="time"
                tick={{ fill: "#71717a", fontSize: 10 }}
                axisLine={false}
                tickLine={false}
                minTickGap={24}
              />
              <YAxis
                tick={{ fill: "#71717a", fontSize: 10 }}
                axisLine={false}
                tickLine={false}
                tickFormatter={(v) => formatRate(Number(v))}
                width={68}
              />
              <Tooltip
                contentStyle={{
                  backgroundColor: "#18181b",
                  border: "1px solid #27272a",
                  borderRadius: "6px",
                  fontSize: "11px",
                  color: "#fafafa",
                }}
                formatter={(value, name) => [
                  formatRate(Number(value)),
                  name === "net_rx_bps" ? "RX" : "TX",
                ]}
              />
              <Area
                type="monotone"
                dataKey="net_rx_bps"
                stroke="#34d399"
                strokeWidth={1.5}
                fill="#34d399"
                fillOpacity={0.08}
                isAnimationActive={false}
              />
              <Area
                type="monotone"
                dataKey="net_tx_bps"
                stroke="#a1a1aa"
                strokeWidth={1.5}
                fill="#a1a1aa"
                fillOpacity={0.06}
                isAnimationActive={false}
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      </section>
    </div>
  );
}
