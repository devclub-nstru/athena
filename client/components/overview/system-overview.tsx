"use client";

import { RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";
import { ContainersTable } from "@/components/overview/containers-table";
import { OverviewSkeleton } from "@/components/overview/overview-skeleton";
import { ResourceDistribution } from "@/components/overview/resource-distribution";
import { StatStrip } from "@/components/overview/stat-strip";
import { TrendCharts } from "@/components/overview/trend-charts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Select, type SelectOption } from "@/components/ui/select";
import { getApiErrorMessage } from "@/lib/api";
import { formatUptime } from "@/lib/format";
import { useTelemetryOverviewQuery } from "@/lib/queries";

const STORAGE_KEY = "athena:telemetry-refresh";

const REFRESH_OPTIONS: SelectOption<string>[] = [
  { value: "off", label: "Off" },
  { value: "5000", label: "Every 5s" },
  { value: "10000", label: "Every 10s" },
  { value: "30000", label: "Every 30s" },
  { value: "60000", label: "Every 1m" },
  { value: "300000", label: "Every 5m" },
];

export function SystemOverview() {
  const [refreshValue, setRefreshValue] = useState("10000");

  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(STORAGE_KEY);
      if (saved && REFRESH_OPTIONS.some((o) => o.value === saved)) {
        setRefreshValue(saved);
      }
    } catch {
      // ignore storage errors
    }
  }, []);

  function handleRefreshChange(val: string) {
    setRefreshValue(val);
    try {
      window.localStorage.setItem(STORAGE_KEY, val);
    } catch {
      // ignore storage errors
    }
  }

  const refetchInterval: number | false =
    refreshValue === "off" ? false : Number(refreshValue);

  const query = useTelemetryOverviewQuery(true, refetchInterval);
  const data = query.data;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-medium text-foreground">Overview</h1>
          {data && (
            <p className="font-mono text-[11px] text-subtle">
              Host uptime {formatUptime(data.host.uptime_seconds)} · updated{" "}
              {new Date(data.timestamp).toLocaleTimeString()}
            </p>
          )}
        </div>

        <div className="flex items-center gap-2">
          <Select
            value={refreshValue}
            onChange={handleRefreshChange}
            options={REFRESH_OPTIONS}
            ariaLabel="Auto-refresh interval"
          />
          <Button
            variant="secondary"
            size="sm"
            loading={query.isFetching && !query.isLoading}
            onClick={() => query.refetch()}
          >
            <RefreshCw className="h-3 w-3" aria-hidden="true" />
            Refresh
          </Button>
        </div>
      </div>

      {query.isLoading ? (
        <OverviewSkeleton />
      ) : query.isError ? (
        <Alert variant="error">{getApiErrorMessage(query.error)}</Alert>
      ) : data ? (
        <>
          <StatStrip host={data.host} docker={data.docker} />
          <TrendCharts history={data.history} />
          <ResourceDistribution host={data.host} docker={data.docker} />
          <ContainersTable docker={data.docker} />
        </>
      ) : null}
    </div>
  );
}
