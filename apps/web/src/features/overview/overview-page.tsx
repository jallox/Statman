import { useQuery } from "@tanstack/react-query";
import { ArrowRight } from "lucide-react";
import { Link } from "react-router-dom";
import { StatusBadge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState, ErrorState, PageHeader, Skeleton } from "@/components/ui/feedback";
import { api, type Monitor } from "@/lib/api";
import { statusKey, useI18n } from "@/lib/i18n";
import { formatDateTime, formatLatency, formatNumber } from "@/lib/utils";

const statuses = ["up", "degraded", "down", "unknown"] as const;

export function OverviewPage() {
  const { t, localeTag } = useI18n();
  const monitorsQuery = useQuery({
    queryKey: ["monitors", "overview"],
    queryFn: () => api.monitors.list({ limit: 200 }),
    refetchInterval: 30_000,
  });

  if (monitorsQuery.isLoading) {
    return (
      <div>
        <PageHeader title={t("overview.title")} description={t("overview.subtitle")} />
        <div className="grid gap-px border border-slate-200 bg-slate-200 sm:grid-cols-2 xl:grid-cols-5">
          {Array.from({ length: 5 }).map((_, index) => (
            <Skeleton key={index} className="h-24 bg-white" />
          ))}
        </div>
        <Skeleton className="mt-6 h-64 bg-white" />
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
  const problems = monitors.filter((monitor) => {
    const status = monitorState(monitor);
    return status === "down" || status === "degraded";
  });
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
  const latencySamples = monitors
    .filter((monitor) => typeof monitor.state?.last_latency_ms === "number")
    .sort(
      (a, b) => (b.state?.last_latency_ms ?? 0) - (a.state?.last_latency_ms ?? 0),
    )
    .slice(0, 8);
  const maxLatency = Math.max(1, ...latencySamples.map((monitor) => monitor.state?.last_latency_ms ?? 0));
  const healthyShare = monitors.length === 0 ? 0 : (countFor("up") / monitors.length) * 100;
  const fleetStatus =
    countFor("down") > 0 ? "down" : countFor("degraded") > 0 ? "degraded" : "up";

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
            <ArrowRight aria-hidden="true" className="h-3.5 w-3.5" />
          </Link>
        }
      />

      <section className="panel mb-4 grid gap-px bg-slate-200 md:grid-cols-[1.4fr_1fr_1fr]">
        <div className="bg-white p-5">
          <p className="label-mono">{t("overview.fleetHealth")}</p>
          <div className="mt-3 flex items-end gap-4">
            <p
              className={`font-mono text-4xl font-semibold leading-none tracking-tight ${
                fleetStatus === "down"
                  ? "text-rose-600"
                  : fleetStatus === "degraded"
                    ? "text-amber-600"
                    : "text-emerald-600"
              }`}
            >
              {t(statusKey(fleetStatus))}
            </p>
            <span className="h-8 w-px bg-slate-200" aria-hidden="true" />
            <div>
              <p className="metric-value">{formatNumber(Math.round(healthyShare), localeTag)}%</p>
              <p className="tech-meta">{t("overview.healthyShare")}</p>
            </div>
          </div>
        </div>
        <HeatCell label={t("overview.problemsTitle")} value={problems.length} tone="text-rose-600" />
        <HeatCell label={t("overview.activityTitle")} value={activity.length} tone="text-sky-600" />
      </section>

      <div className="grid gap-px border border-slate-200 bg-slate-200 sm:grid-cols-2 xl:grid-cols-5">
        <SummaryCard label={t("overview.total")} value={monitors.length} tone="text-slate-900" />
        {counts.map(({ status, count }) => (
          <SummaryCard
            key={status}
            label={t(statusKey(status))}
            value={count}
            tone={
              status === "up"
                ? "text-emerald-600"
                : status === "down"
                  ? "text-rose-600"
                  : status === "degraded"
                    ? "text-amber-600"
                    : "text-slate-500"
            }
          />
        ))}
      </div>

      <div className="mt-6 grid gap-4 lg:grid-cols-2 xl:grid-cols-3">
        <Card>
          <CardHeader>
            <CardTitle>{t("overview.problemsTitle")}</CardTitle>
            <span className="tech-meta">{String(problems.length).padStart(2, "0")}</span>
          </CardHeader>
          <CardContent className="p-0">
            {problems.length === 0 ? (
              <p className="px-4 py-10 text-center text-sm text-slate-600">
                {t("overview.noProblems")}
              </p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {problems.map((monitor) => (
                  <li key={monitor.id}>
                    <Link
                      to={`/monitors/${monitor.id}`}
                      className="flex items-center justify-between gap-3 px-4 py-3 hover:bg-slate-50"
                    >
                      <div className="min-w-0">
                        <p className="truncate text-sm font-medium text-slate-900">{monitor.name}</p>
                        <p className="tech-meta mt-0.5">
                          {monitor.type.toUpperCase()} · {formatLatency(monitor.state?.last_latency_ms, localeTag)}
                        </p>
                      </div>
                      <StatusBadge
                        status={monitorState(monitor)}
                        label={t(statusKey(monitorState(monitor)))}
                      />
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("overview.responseTitle")}</CardTitle>
            <span className="tech-meta">MS</span>
          </CardHeader>
          <CardContent className="p-0">
            {latencySamples.length === 0 ? (
              <p className="px-4 py-10 text-center text-sm text-slate-600">
                {t("overview.noLatency")}
              </p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {latencySamples.map((monitor) => {
                  const latency = monitor.state?.last_latency_ms ?? 0;
                  return (
                    <li key={monitor.id} className="px-4 py-2.5">
                      <div className="flex items-center justify-between gap-3">
                        <Link
                          to={`/monitors/${monitor.id}`}
                          className="truncate font-mono text-xs text-slate-800 hover:text-sky-700"
                        >
                          {monitor.name}
                        </Link>
                        <span className="font-mono text-xs tabular-nums text-slate-900">
                          {formatLatency(latency, localeTag)}
                        </span>
                      </div>
                      <div className="mt-1.5 h-1 w-full bg-slate-100">
                        <div
                          className={`h-full ${
                            monitorState(monitor) === "down"
                              ? "bg-rose-500"
                              : monitorState(monitor) === "degraded"
                                ? "bg-amber-500"
                                : "bg-sky-600"
                          }`}
                          style={{ width: `${Math.max(2, (latency / maxLatency) * 100)}%` }}
                        />
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("overview.recentTitle")}</CardTitle>
            <span className="tech-meta">06</span>
          </CardHeader>
          <CardContent className="p-0">
            {recentChanges.length === 0 ? (
              <p className="px-4 py-10 text-center text-sm text-slate-600">
                {t("overview.noChanges")}
              </p>
            ) : (
              <ul className="divide-y divide-slate-200">
                {recentChanges.map((monitor) => (
                  <li key={monitor.id} className="flex items-center justify-between gap-3 px-4 py-3">
                    <div className="min-w-0">
                      <Link
                        to={`/monitors/${monitor.id}`}
                        className="truncate text-sm font-medium text-slate-900 hover:text-sky-700"
                      >
                        {monitor.name}
                      </Link>
                      <p className="tech-meta mt-0.5">
                        {formatDateTime(monitor.state?.last_status_change_at, localeTag)}
                      </p>
                    </div>
                    <StatusBadge
                      status={monitorState(monitor)}
                      label={t(statusKey(monitorState(monitor)))}
                    />
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>

      <Card className="mt-4">
        <CardHeader>
          <CardTitle>{t("overview.activityTitle")}</CardTitle>
          <span className="tech-meta">UTC</span>
        </CardHeader>
        <CardContent className="p-0">
          <ul className="divide-y divide-slate-200">
            {activity.map((monitor) => (
              <li
                key={monitor.id}
                className="grid grid-cols-[minmax(0,1fr)_auto_auto_auto] items-center gap-4 px-4 py-2.5"
              >
                <Link
                  to={`/monitors/${monitor.id}`}
                  className="truncate text-sm font-medium text-slate-900 hover:text-sky-700"
                >
                  {monitor.name}
                </Link>
                <span className="tech-meta hidden sm:block">{monitor.type.toUpperCase()}</span>
                <span className="tech-meta">LOCAL</span>
                <span className="tech-meta w-20 text-right">
                  {monitor.state?.last_checked_at
                    ? formatDateTime(monitor.state.last_checked_at, localeTag)
                    : t("overview.never")}
                </span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      <p className="tech-meta mt-4 flex items-center gap-2">
        <span className="h-1.5 w-1.5 bg-emerald-500" aria-hidden="true" />
        {t("overview.updatedEvery")}
      </p>
    </div>
  );
}

function HeatCell({ label, value, tone }: { label: string; value: number; tone: string }) {
  return (
    <div className="bg-white p-5">
      <p className="label-mono">{label}</p>
      <p className={`metric-value mt-3 ${tone}`}>{String(value).padStart(2, "0")}</p>
    </div>
  );
}

function SummaryCard({ label, value, tone }: { label: string; value: number; tone: string }) {
  const { localeTag } = useI18n();
  return (
    <div className="bg-white p-4">
      <p className="label-mono">{label}</p>
      <p className={`metric-value mt-2 ${tone}`}>{formatNumber(value, localeTag)}</p>
    </div>
  );
}

function monitorState(monitor: Monitor): string {
  return monitor.state?.status ?? "unknown";
}
