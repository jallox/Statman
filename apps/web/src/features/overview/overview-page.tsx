import { useQuery } from "@tanstack/react-query";
import { Activity, ArrowRight } from "lucide-react";
import { Link } from "react-router-dom";
import { StatusBadge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import { EmptyState, ErrorState, PageHeader, Skeleton } from "@/components/ui/feedback";
import { api, type Monitor } from "@/lib/api";
import { useI18n, statusKey } from "@/lib/i18n";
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
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, index) => (
            <Skeleton key={index} className="h-24" />
          ))}
        </div>
        <Skeleton className="mt-6 h-64" />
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

  if (monitors.length === 0) {
    return (
      <div>
        <PageHeader title={t("overview.title")} description={t("overview.subtitle")} />
        <Card>
          <EmptyState
            title={t("monitors.empty")}
            description={t("monitors.emptyHint")}
            action={
              <Link
                to="/monitors/new"
                className="inline-flex items-center gap-2 rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800"
              >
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
          <Link
            to="/monitors"
            className="inline-flex items-center gap-2 rounded-md border border-slate-300 px-3 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-100"
          >
            {t("overview.viewMonitors")}
            <ArrowRight aria-hidden="true" className="h-4 w-4" />
          </Link>
        }
      />

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-5">
        <SummaryCard label={t("overview.total")} value={monitors.length} accent="text-slate-900" />
        {counts.map(({ status, count }) => (
          <SummaryCard
            key={status}
            label={t(statusKey(status))}
            value={count}
            accent={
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

      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <Card>
          <CardContent className="p-0">
            <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4">
              <h2 className="text-base font-semibold text-slate-900">
                {t("overview.problemsTitle")}
              </h2>
              <span className="text-xs font-medium text-slate-500">{problems.length}</span>
            </div>
            {problems.length === 0 ? (
              <p className="px-5 py-10 text-center text-sm text-slate-500">
                {t("overview.noProblems")}
              </p>
            ) : (
              <ul className="divide-y divide-slate-100">
                {problems.map((monitor) => (
                  <li key={monitor.id}>
                    <Link
                      to={`/monitors/${monitor.id}`}
                      className="flex items-center justify-between gap-3 px-5 py-3 hover:bg-slate-50"
                    >
                      <div className="min-w-0">
                        <p className="truncate text-sm font-medium text-slate-900">{monitor.name}</p>
                        <p className="text-xs text-slate-500">
                          {formatLatency(monitor.state?.last_latency_ms, localeTag)} ·{" "}
                          {monitor.state?.last_checked_at
                            ? formatDateTime(monitor.state.last_checked_at, localeTag)
                            : t("overview.never")}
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
          <CardContent className="p-0">
            <div className="border-b border-slate-100 px-5 py-4">
              <h2 className="text-base font-semibold text-slate-900">{t("overview.recentTitle")}</h2>
            </div>
            {recentChanges.length === 0 ? (
              <p className="px-5 py-10 text-center text-sm text-slate-500">
                {t("overview.noChanges")}
              </p>
            ) : (
              <ul className="divide-y divide-slate-100">
                {recentChanges.map((monitor) => (
                  <li
                    key={monitor.id}
                    className="flex items-center justify-between gap-3 px-5 py-3"
                  >
                    <div className="min-w-0">
                      <Link
                        to={`/monitors/${monitor.id}`}
                        className="truncate text-sm font-medium text-slate-900 hover:underline"
                      >
                        {monitor.name}
                      </Link>
                      <p className="text-xs text-slate-500">
                        {t("overview.lastChange", {
                          time: formatDateTime(monitor.state?.last_status_change_at, localeTag),
                        })}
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

      <p className="mt-6 flex items-center gap-2 text-xs text-slate-500">
        <Activity aria-hidden="true" className="h-3.5 w-3.5" />
        {t("overview.updatedEvery")}
      </p>
    </div>
  );
}

function SummaryCard({
  label,
  value,
  accent,
}: {
  label: string;
  value: number;
  accent: string;
}) {
  const { localeTag } = useI18n();
  return (
    <Card>
      <CardContent>
        <p className="text-xs font-medium uppercase tracking-wide text-slate-500">{label}</p>
        <p className={`mt-2 text-3xl font-semibold tabular-nums ${accent}`}>
          {formatNumber(value, localeTag)}
        </p>
      </CardContent>
    </Card>
  );
}

function monitorState(monitor: Monitor): string {
  return monitor.state?.status ?? "unknown";
}
