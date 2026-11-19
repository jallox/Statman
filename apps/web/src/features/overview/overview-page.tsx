import { useQueries, useQuery } from "@tanstack/react-query";
import { useMemo, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState, ErrorState, PageHeader, Skeleton } from "@/components/ui/feedback";
import { api, type Monitor, type UptimeDay } from "@/lib/api";
import { statusKey, useI18n } from "@/lib/i18n";
import { cn, formatDateTime, formatLatency, formatNumber, formatPercent, uptimeTextTone } from "@/lib/utils";

const statuses = ["up", "degraded", "down", "unknown"] as const;
const statusDot: Record<string, string> = {
  up: "bg-emerald-500",
  degraded: "bg-amber-500",
  down: "bg-rose-500",
  unknown: "bg-slate-400",
};
const statusBar: Record<string, string> = {
  up: "bg-emerald-500",
  degraded: "bg-amber-500",
  down: "bg-rose-500",
  unknown: "bg-slate-300",
};

type LatencySample = { monitor: Monitor; latency: number };

export function OverviewPage() {
  const { t, localeTag } = useI18n();
  const monitorsQuery = useQuery({
    queryKey: ["monitors", "overview"],
    queryFn: () => api.monitors.list({ limit: 200 }),
    refetchInterval: 30_000,
  });

  const uptimeTargets = useMemo(() => {
    const items = monitorsQuery.data?.items ?? [];
    return [...items]
      .sort((a, b) => {
        const aBad = isAttention(a) ? 0 : 1;
        const bBad = isAttention(b) ? 0 : 1;
        if (aBad !== bBad) return aBad - bBad;
        return (b.state?.last_latency_ms ?? 0) - (a.state?.last_latency_ms ?? 0);
      })
      .slice(0, 8);
  }, [monitorsQuery.data]);

  const uptimeQueries = useQueries({
    queries: uptimeTargets.map((monitor) => ({
      queryKey: ["monitors", monitor.id, "uptime", 7],
      queryFn: () => api.monitors.uptime(monitor.id, 7),
      staleTime: 60_000,
    })),
  });

  if (monitorsQuery.isLoading) {
    return (
      <div>
        <PageHeader title={t("overview.title")} description={t("overview.subtitle")} />
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
          {[0, 1, 2, 3].map((index) => (
            <Skeleton key={index} className="h-24 bg-white" />
          ))}
        </div>
        <div className="mt-4 grid gap-4 xl:grid-cols-2">
          <Skeleton className="h-64 bg-white" />
          <Skeleton className="h-64 bg-white" />
        </div>
      </div>
    );
  }

  if (monitorsQuery.isError) {
    return (
      <ErrorState
        title={t("overview.loadFailed")}
        retryLabel={t("common.retry")}
        onRetry={() => void monitorsQuery.refetch()}
      />
    );
  }

  const monitors = monitorsQuery.data?.items ?? [];
  const counts = statuses.map((status) => ({
    status,
    count: monitors.filter((monitor) => monitorState(monitor) === status).length,
  }));
  const countFor = (status: string) => counts.find((item) => item.status === status)?.count ?? 0;
  const problems = monitors.filter(isAttention);
  const recentChanges = monitors
    .filter((monitor) => monitor.state?.last_status_change_at)
    .sort(
      (a, b) =>
        new Date(b.state?.last_status_change_at ?? 0).getTime() -
        new Date(a.state?.last_status_change_at ?? 0).getTime(),
    )
    .slice(0, 6);
  const activity = [...monitors]
    .sort(
      (a, b) =>
        new Date(b.state?.last_checked_at ?? 0).getTime() -
        new Date(a.state?.last_checked_at ?? 0).getTime(),
    )
    .slice(0, 8);
  const latencySamples: LatencySample[] = monitors
    .filter((monitor): monitor is Monitor & { state: NonNullable<Monitor["state"]> } =>
      typeof monitor.state?.last_latency_ms === "number",
    )
    .map((monitor) => ({ monitor, latency: monitor.state.last_latency_ms as number }))
    .sort((a, b) => b.latency - a.latency)
    .slice(0, 8);
  const healthyShare = monitors.length === 0 ? 0 : (countFor("up") / monitors.length) * 100;
  const fleetStatus =
    countFor("down") > 0 ? "down" : countFor("degraded") > 0 ? "degraded" : "up";
  const uptimeRows = uptimeTargets.map((monitor, index) => {
    const days = uptimeQueries[index]?.data?.items ?? [];
    const total = days.reduce((sum, day) => sum + day.total_checks, 0);
    const up = days.reduce((sum, day) => sum + day.up_checks, 0);
    return { monitor, days: days.slice(-7), pct: total > 0 ? (up / total) * 100 : null, total };
  });

  if (monitors.length === 0) {
    return (
      <div>
        <PageHeader title={t("overview.title")} description={t("overview.subtitle")} />
        <Card>
          <EmptyState
            title={t("monitors.empty")}
            description={t("monitors.emptyHint")}
            action={
              <Link to="/monitors/new" className={buttonVariants({ variant: "primary" })}>
                {t("monitors.new")}
              </Link>
            }
          />
        </Card>
      </div>
    );
  }

  return (
    <div>
      <PageHeader
        title={t("overview.title")}
        description={t("overview.subtitle")}
        actions={
          <Link to="/monitors" className={buttonVariants({ variant: "outline" })}>
            {t("overview.viewMonitors")}
          </Link>
        }
      />

      <section className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4" aria-label={t("overview.statusDistribution")}>
        <StatCard label={t("overview.fleetHealth")}>
          <p className="mt-1.5">
            <StatusText status={fleetStatus} label={t(statusKey(fleetStatus))} />
          </p>
          <div className="mt-2 flex h-1.5 gap-0.5" aria-hidden="true">
            {counts.map(({ status, count }) =>
              count > 0 ? (
                <span
                  key={status}
                  className={cn("h-full rounded-[1px]", statusBar[status])}
                  style={{ width: `${(count / monitors.length) * 100}%` }}
                />
              ) : null,
            )}
          </div>
        </StatCard>
        <StatCard label={t("overview.total")} value={formatNumber(monitors.length, localeTag)}>
          <p className="meta-text mt-1">
            {formatNumber(monitors.filter((monitor) => monitor.enabled).length, localeTag)} {t("monitors.enabled")}
          </p>
        </StatCard>
        <StatCard value={formatPercent(healthyShare, localeTag)} label={t("overview.healthyShare")}>
          <p className="meta-text mt-1">{t("overview.statusDistribution")}</p>
        </StatCard>
        <StatCard label={t("overview.attention")} value={formatNumber(problems.length, localeTag)}>
          <p className="meta-text mt-1">
            {countFor("down")} {t("overview.down")} · {countFor("degraded")} {t("overview.degraded")}
          </p>
        </StatCard>
      </section>

      <div className="grid gap-4 xl:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("overview.uptimeTitle")}</CardTitle>
            <span className="meta-text">{t("overview.uptimeWindow")}</span>
          </CardHeader>
          <CardContent className="p-0">
            {uptimeRows.every((row) => row.days.length === 0) ? (
              <p className="px-4 py-8 text-center text-[13px] text-slate-500">{t("overview.noUptime")}</p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {uptimeRows.map(({ monitor, days, pct, total }) => (
                  <li key={monitor.id} className="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-4 px-4 py-2.5">
                    <Link
                      to={`/monitors/${monitor.id}`}
                      className="truncate text-[13px] font-medium text-slate-900 hover:text-sky-700"
                    >
                      {monitor.name}
                    </Link>
                    <div
                      className="grid h-3.5 w-24 gap-px"
                      style={{ gridTemplateColumns: `repeat(${days.length}, minmax(0, 1fr))` }}
                      aria-hidden="true"
                    >
                      {days.map((day) => (
                        <span key={day.day} className={cn("h-full min-w-0", uptimeBarClass(day))} />
                      ))}
                    </div>
                    <span className={cn("w-14 text-right text-xs font-medium tabular-nums", pct === null ? "text-slate-500" : uptimeTextTone(pct, total))}>
                      {formatPercent(pct, localeTag)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("overview.responseTitle")}</CardTitle>
            <span className="inline-flex items-center gap-1.5 text-xs text-slate-500">
              <span className="size-2 bg-sky-600" aria-hidden="true" />
              {t("overview.responseLegend")}
            </span>
          </CardHeader>
          <CardContent className="p-4">
            {latencySamples.length === 0 ? (
              <p className="py-8 text-center text-[13px] text-slate-500">{t("overview.noLatency")}</p>
            ) : (
              <ResponseChart samples={latencySamples} localeTag={localeTag} />
            )}
          </CardContent>
        </Card>
      </div>

      <div className="mt-4 grid gap-4 lg:grid-cols-2 xl:grid-cols-3">
        <Card>
          <CardHeader>
            <CardTitle>{t("overview.problemsTitle")}</CardTitle>
            <span className="meta-text">{problems.length}</span>
          </CardHeader>
          <CardContent className="p-0">
            {problems.length === 0 ? (
              <p className="px-4 py-8 text-center text-[13px] text-slate-500">{t("overview.noProblems")}</p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {problems.map((monitor) => {
                  const status = monitorState(monitor);
                  return (
                    <li key={monitor.id}>
                      <Link
                        to={`/monitors/${monitor.id}`}
                        className="flex items-center justify-between gap-3 px-4 py-2.5 hover:bg-slate-50"
                      >
                        <span className="min-w-0">
                          <span className="block truncate text-[13px] font-medium text-slate-900">{monitor.name}</span>
                          <span className="meta-text mt-0.5 block">
                            <span className="font-mono">{monitor.type}</span> · {formatLatency(monitor.state?.last_latency_ms, localeTag)}
                          </span>
                        </span>
                        <StatusText status={status} label={t(statusKey(status))} />
                      </Link>
                    </li>
                  );
                })}
              </ul>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("overview.incidentsTitle")}</CardTitle>
            <span className="meta-text">0</span>
          </CardHeader>
          <CardContent className="px-4 py-8 text-center">
            <p className="text-[13px] font-medium text-slate-700">{t("overview.noIncidents")}</p>
            <p className="mx-auto mt-1 max-w-sm text-xs text-slate-500">{t("overview.incidentsHint")}</p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("overview.recentTitle")}</CardTitle>
            <span className="meta-text">{recentChanges.length}</span>
          </CardHeader>
          <CardContent className="p-0">
            {recentChanges.length === 0 ? (
              <p className="px-4 py-8 text-center text-[13px] text-slate-500">{t("overview.noChanges")}</p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {recentChanges.map((monitor) => {
                  const status = monitorState(monitor);
                  return (
                    <li key={monitor.id} className="flex items-center justify-between gap-3 px-4 py-2.5">
                      <span className="min-w-0">
                        <Link
                          to={`/monitors/${monitor.id}`}
                          className="block truncate text-[13px] font-medium text-slate-900 hover:text-sky-700"
                        >
                          {monitor.name}
                        </Link>
                        <span className="meta-text mt-0.5 block">
                          {formatDateTime(monitor.state?.last_status_change_at, localeTag)}
                        </span>
                      </span>
                      <StatusText status={status} label={t(statusKey(status))} />
                    </li>
                  );
                })}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>

      <Card className="mt-4">
        <CardHeader>
          <CardTitle>{t("overview.activityTitle")}</CardTitle>
          <span className="meta-text">{activity.length}</span>
        </CardHeader>
        <CardContent className="p-0">
          <ul className="divide-y divide-slate-200">
            {activity.map((monitor) => (
              <li
                key={monitor.id}
                className="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-4 px-4 py-2"
              >
                <Link
                  to={`/monitors/${monitor.id}`}
                  className="truncate text-[13px] font-medium text-slate-900 hover:text-sky-700"
                >
                  {monitor.name}
                </Link>
                <span className="font-mono text-[11px] text-slate-500">{monitor.type}</span>
                <span className="w-40 text-right">
                  {monitor.state?.last_checked_at ? (
                    <span className="meta-text">{formatDateTime(monitor.state.last_checked_at, localeTag)}</span>
                  ) : (
                    <span className="text-xs text-slate-500">{t("overview.never")}</span>
                  )}
                </span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      <p className="mt-3 flex items-center gap-2 text-xs text-slate-500">
        <span className="size-1.5 rounded-full bg-emerald-500" aria-hidden="true" />
        {t("overview.updatedEvery")}
      </p>
    </div>
  );
}

function StatCard({ label, value, children }: { label: string; value?: string; children?: ReactNode }) {
  return (
    <div className="panel px-4 py-3">
      <p className="label-ui">{label}</p>
      {value ? <p className="metric-value mt-1">{value}</p> : null}
      {children}
    </div>
  );
}

function StatusText({ status, label }: { status: string; label: string }) {
  return (
    <span className="inline-flex shrink-0 items-center gap-1.5 text-xs text-slate-700">
      <span className={cn("size-1.5 rounded-full", statusDot[status] ?? "bg-slate-400")} aria-hidden="true" />
      {label}
    </span>
  );
}

function ResponseChart({ samples, localeTag }: { samples: LatencySample[]; localeTag: string }) {
  const max = Math.max(1, ...samples.map((sample) => sample.latency));
  return (
    <div>
      <div className="flex gap-3">
        <div className="flex h-32 w-16 flex-col justify-between py-1 text-right text-[10px] tabular-nums text-slate-500">
          <span>{formatLatency(max, localeTag)}</span>
          <span>{formatLatency(max / 2, localeTag)}</span>
          <span>0 ms</span>
        </div>
        <div className="relative h-32 min-w-0 flex-1 border-b border-l border-slate-200">
          <div className="pointer-events-none absolute inset-x-0 top-1/2 border-t border-dashed border-slate-200" />
          <div className="flex h-full items-end gap-2 px-2">
            {samples.map(({ monitor, latency }) => (
              <div
                key={monitor.id}
                role="img"
                aria-label={`${monitor.name}: ${formatLatency(latency, localeTag)}`}
                title={`${monitor.name}: ${formatLatency(latency, localeTag)}`}
                className={cn(
                  "min-w-2 flex-1 rounded-[1px]",
                  monitorState(monitor) === "down"
                    ? "bg-rose-500"
                    : monitorState(monitor) === "degraded"
                      ? "bg-amber-500"
                      : "bg-sky-600",
                )}
                style={{ height: `${Math.max(4, (latency / max) * 100)}%` }}
              />
            ))}
          </div>
        </div>
      </div>
      <div className="ml-[4.75rem] mt-2 flex gap-2">
        {samples.map(({ monitor }) => (
          <span
            key={monitor.id}
            className="min-w-0 flex-1 truncate text-center text-[10px] text-slate-500"
            title={monitor.name}
          >
            {monitor.name}
          </span>
        ))}
      </div>
    </div>
  );
}

function uptimeBarClass(day: UptimeDay): string {
  if (day.total_checks === 0) return "bg-slate-200";
  const pct = (day.up_checks / day.total_checks) * 100;
  if (pct >= 99.9) return "bg-emerald-500";
  if (pct >= 95) return "bg-amber-500";
  return "bg-rose-500";
}

function isAttention(monitor: Monitor): boolean {
  const status = monitorState(monitor);
  return status === "down" || status === "degraded";
}

function monitorState(monitor: Monitor): string {
  return monitor.state?.status ?? "unknown";
}
