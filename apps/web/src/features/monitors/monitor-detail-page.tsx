import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Pencil, Play, Trash2 } from "lucide-react";
import { useState, type ReactNode } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { buttonVariants, Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, Skeleton, TableSkeleton } from "@/components/ui/feedback";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type CheckResult } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { statusKey, useI18n } from "@/lib/i18n";
import {
  cn,
  formatDate,
  formatDateTime,
  formatLatency,
  formatPercent,
  joinTags,
  uptimeTone,
} from "@/lib/utils";

const statusDot: Record<string, string> = {
  up: "bg-emerald-500",
  degraded: "bg-amber-500",
  down: "bg-rose-500",
  unknown: "bg-slate-400",
};

export function MonitorDetailPage() {
  const { id = "" } = useParams<{ id: string }>();
  const { t, localeTag } = useI18n();
  const { hasPermission } = useAuth();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [confirmDelete, setConfirmDelete] = useState(false);

  const monitorQuery = useQuery({
    queryKey: ["monitors", id],
    queryFn: () => api.monitors.get(id),
    enabled: Boolean(id),
    refetchInterval: 30_000,
  });
  const uptimeQuery = useQuery({
    queryKey: ["monitors", id, "uptime"],
    queryFn: () => api.monitors.uptime(id, 90),
    enabled: Boolean(id),
  });
  const resultsQuery = useQuery({
    queryKey: ["monitors", id, "results"],
    queryFn: () => api.monitors.results(id, { limit: 50 }),
    enabled: Boolean(id),
  });

  const checkMutation = useMutation({
    mutationFn: () => api.monitors.check(id),
    onSuccess: (result) => {
      toast.success(t("monitorDetail.checkDone", { status: t(statusKey(result.status)) }));
      queryClient.invalidateQueries({ queryKey: ["monitors"] });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409) {
        toast.error(t("monitorDetail.checkAlreadyRunning"));
        return;
      }
      toast.error(
        error instanceof ApiError ? error.title : t("common.error"),
        error instanceof ApiError ? error.detail : undefined,
      );
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => api.monitors.remove(id),
    onSuccess: () => {
      toast.success(t("monitors.deleted"));
      queryClient.invalidateQueries({ queryKey: ["monitors"] });
      navigate("/monitors", { replace: true });
    },
    onError: (error) => {
      toast.error(
        error instanceof ApiError ? error.title : t("common.error"),
        error instanceof ApiError ? error.detail : undefined,
      );
    },
  });

  if (monitorQuery.isLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-40 w-full" />
      </div>
    );
  }

  if (monitorQuery.isError) {
    const notFound = monitorQuery.error instanceof ApiError && monitorQuery.error.status === 404;
    return (
      <ErrorState
        title={notFound ? t("monitorDetail.notFound") : t("monitorDetail.loadFailed")}
        detail={monitorQuery.error instanceof ApiError ? monitorQuery.error.detail : undefined}
        retryLabel={t("common.retry")}
        onRetry={() => void monitorQuery.refetch()}
      />
    );
  }

  const monitor = monitorQuery.data;
  if (!monitor) return null;

  const status = monitor.state?.status ?? "unknown";
  const canWrite = hasPermission("monitor:write");
  const uptime = uptimeQuery.data?.items ?? [];
  const results = [...(resultsQuery.data?.items ?? [])].reverse();
  const transitions = findTransitions(results);
  const region = results.find((result) => result.location_id)?.location_id;
  const uptimeChecks = uptime.reduce((total, day) => total + day.total_checks, 0);
  const uptimeSuccesses = uptime.reduce((total, day) => total + day.up_checks, 0);
  const uptimePercentageValue =
    uptimeChecks > 0 ? (uptimeSuccesses / uptimeChecks) * 100 : null;

  return (
    <div>
      <PageHeader
        title={monitor.name}
        description={monitor.description || undefined}
        actions={
          <>
            <Link to="/monitors" className={buttonVariants({ variant: "ghost" })}>
              <ArrowLeft aria-hidden="true" className="h-3.5 w-3.5" />
              {t("monitorDetail.backToList")}
            </Link>
            {canWrite ? (
              <Button
                variant="primary"
                onClick={() => checkMutation.mutate()}
                disabled={checkMutation.isPending}
              >
                <Play aria-hidden="true" className="h-3.5 w-3.5" />
                {checkMutation.isPending ? t("monitorDetail.runningCheck") : t("monitorDetail.runCheck")}
              </Button>
            ) : null}
            {canWrite ? (
              <Link
                to={`/monitors/${monitor.id}/edit`}
                className={buttonVariants({ variant: "outline" })}
              >
                <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
                {t("common.edit")}
              </Link>
            ) : null}
            {canWrite ? (
              <Button
                variant="ghost"
                size="icon"
                className="hover:text-rose-700"
                onClick={() => setConfirmDelete(true)}
                aria-label={t("common.delete")}
              >
                <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
              </Button>
            ) : null}
          </>
        }
      />

      <div className="mb-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <div className="panel px-4 py-3">
          <p className="label-ui">{t("monitorDetail.currentState")}</p>
          <div className="mt-1.5">
            <StatusText status={status} label={t(statusKey(status))} />
          </div>
        </div>
        <div className="panel px-4 py-3">
          <p className="label-ui">{t("monitorDetail.latency")}</p>
          <p className="metric-value mt-1">{formatLatency(monitor.state?.last_latency_ms, localeTag)}</p>
        </div>
        <div className="panel px-4 py-3">
          <p className="label-ui">{t("monitorDetail.uptimeTitle")}</p>
          <p className="metric-value mt-1">{formatPercent(uptimePercentageValue, localeTag)}</p>
          <p className="meta-text mt-0.5">
            {t("monitorDetail.checksWindow", { count: uptimeChecks })}
          </p>
        </div>
        <div className="panel px-4 py-3">
          <p className="label-ui">{t("monitorDetail.lastChecked")}</p>
          <p className="mt-1 text-[13px] font-medium text-slate-900">
            {monitor.state?.last_checked_at
              ? formatDateTime(monitor.state.last_checked_at, localeTag)
              : t("monitorDetail.notChecked")}
          </p>
          <p className="meta-text mt-0.5">
            {monitor.state?.last_status_change_at
              ? t("monitorDetail.lastChange")
              : t("monitorDetail.notChecked")}
          </p>
        </div>
      </div>

      <section className="mb-4">
        <h2 className="mb-2 text-sm font-semibold text-slate-900">{t("common.details")}</h2>
        <div className="panel px-4">
          <MetaRow label={t("common.type")} value={monitor.type} mono />
          {region ? <MetaRow label={t("monitorDetail.region")} value={region} mono /> : null}
          <MetaRow label={t("monitorDetail.interval")} value={`${monitor.interval_seconds} s`} mono />
          <MetaRow label={t("monitorDetail.timeout")} value={`${monitor.timeout_ms} ms`} mono />
          {monitor.tags?.length ? <MetaRow label={t("common.tags")} value={joinTags(monitor.tags)} /> : null}
          {monitor.enabled ? null : <MetaRow label={t("common.status")} value={t("common.disabled")} />}
        </div>
      </section>

      <div className="grid gap-4 xl:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("monitorDetail.responseHistory")}</CardTitle>
            <span className="meta-text">{t("monitorDetail.samples", { count: results.length })}</span>
          </CardHeader>
          <CardContent>
            {resultsQuery.isLoading ? (
              <Skeleton className="h-40 w-full" />
            ) : results.length === 0 ? (
              <p className="py-12 text-center text-[13px] text-slate-500">{t("monitorDetail.noChartData")}</p>
            ) : (
              <LatencyChart results={results} label={t("monitorDetail.responseHistory")} localeTag={localeTag} />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("monitorDetail.uptimeTitle")}</CardTitle>
          </CardHeader>
          <CardContent>
            {uptimeQuery.isLoading ? (
              <Skeleton className="h-20 w-full" />
            ) : uptimeQuery.isError ? (
              <ErrorState
                title={t("common.error")}
                retryLabel={t("common.retry")}
                onRetry={() => void uptimeQuery.refetch()}
              />
            ) : uptime.length === 0 ? (
              <p className="text-[13px] text-slate-500">{t("monitorDetail.uptimeNoData")}</p>
            ) : (
              <>
                <div
                  className="grid h-20 gap-px bg-slate-100 p-px"
                  style={{ gridTemplateColumns: `repeat(${uptime.length}, minmax(0, 1fr))` }}
                  role="img"
                  aria-label={t("monitorDetail.uptimeTitle")}
                >
                  {uptime.map((day) => {
                    const dayValue = day.day;
                    const label = t("monitorDetail.uptimeDay", {
                      date: formatDate(dayValue, localeTag),
                      pct: formatPercent(day.uptime_pct, localeTag),
                      up: day.up_checks,
                      total: day.total_checks,
                    });
                    return (
                      <div key={dayValue} title={label} className="flex h-full min-w-0 items-end">
                        <div
                          className={`w-full ${uptimeTone(day.uptime_pct, day.total_checks)}`}
                          style={{ height: `${Math.max(2, day.uptime_pct)}%` }}
                        />
                      </div>
                    );
                  })}
                </div>
                <div className="meta-text mt-2 flex items-center justify-between">
                  <span>{formatDate(uptime[0]?.day, localeTag)}</span>
                  <span>{formatDate(uptime[uptime.length - 1]?.day, localeTag)}</span>
                </div>
                <p className="mt-3 text-xs text-slate-500">{t("monitorDetail.uptimeSubtitle")}</p>
              </>
            )}
          </CardContent>
        </Card>
      </div>

      <DetailSection title={t("monitorDetail.transitions")} count={transitions.length}>
        {transitions.length === 0 ? (
          <p className="px-4 py-6 text-center text-[13px] text-slate-500">{t("monitorDetail.noChartData")}</p>
        ) : (
          <ul className="divide-y divide-slate-200">
            {transitions.map((result) => (
              <li key={result.id} className="grid grid-cols-[auto_1fr_auto] items-center gap-4 px-4 py-2">
                <span className="meta-text">{formatDateTime(result.checked_at, localeTag)}</span>
                <span className="text-[13px] text-slate-800">→ {t(statusKey(result.status))}</span>
                <span className="meta-text">{formatLatency(result.latency_ms, localeTag)}</span>
              </li>
            ))}
          </ul>
        )}
      </DetailSection>

      <DetailSection title={t("monitorDetail.resultsTitle")} count={results.length}>
        {resultsQuery.isLoading ? (
          <TableSkeleton label={t("common.loading")} columns={5} />
        ) : resultsQuery.isError ? (
          <div className="p-4">
            <ErrorState
              title={t("common.error")}
              retryLabel={t("common.retry")}
              onRetry={() => void resultsQuery.refetch()}
            />
          </div>
        ) : results.length === 0 ? (
          <EmptyState title={t("monitorDetail.resultsEmpty")} />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("monitorDetail.checkedAt")}</TableHead>
                <TableHead>{t("monitorDetail.resultStatus")}</TableHead>
                <TableHead>{t("monitorDetail.httpCode")}</TableHead>
                <TableHead>{t("monitorDetail.duration")}</TableHead>
                <TableHead>{t("monitorDetail.error")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {[...results].reverse().map((result) => (
                <TableRow key={result.id}>
                  <TableCell className="whitespace-nowrap text-xs tabular-nums">
                    {formatDateTime(result.checked_at, localeTag)}
                  </TableCell>
                  <TableCell>
                    <StatusText status={result.status} label={t(statusKey(result.status))} />
                  </TableCell>
                  <TableCell className="font-mono text-xs">{httpCode(result) ?? "—"}</TableCell>
                  <TableCell className="text-xs tabular-nums">
                    {formatLatency(result.latency_ms, localeTag)}
                  </TableCell>
                  <TableCell className="max-w-md text-xs text-slate-600">
                    {result.error ? <span className="break-words text-rose-700">{result.error}</span> : "—"}
                    {result.metadata && Object.keys(result.metadata).length > 0 ? (
                      <details className="mt-1">
                        <summary className="cursor-pointer text-slate-500">
                          {t("monitorDetail.metadata")}
                        </summary>
                        <pre className="mt-1 max-h-32 overflow-auto border border-slate-200 bg-slate-50 p-2 font-mono text-[11px]">
                          {JSON.stringify(result.metadata, null, 2)}
                        </pre>
                      </details>
                    ) : null}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </DetailSection>

      <DetailSection title={t("monitorDetail.configuration")}>
        <div className="p-4">
          <pre className="max-h-72 overflow-auto border border-slate-200 bg-slate-50 p-3 font-mono text-xs">
            {JSON.stringify(monitor.config, null, 2)}
          </pre>
        </div>
      </DetailSection>

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t("monitorDetail.deleteTitle")}
        description={t("monitorDetail.deleteBody", { name: monitor.name })}
        confirmLabel={deleteMutation.isPending ? t("common.deleting") : t("common.delete")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => deleteMutation.mutate()}
        isPending={deleteMutation.isPending}
      />
    </div>
  );
}

function DetailSection({
  title,
  count,
  children,
}: {
  title: string;
  count?: number;
  children: ReactNode;
}) {
  return (
    <section className="mt-5">
      <div className="mb-2 flex items-baseline justify-between gap-3">
        <h2 className="text-sm font-semibold text-slate-900">{title}</h2>
        {count === undefined ? null : <span className="meta-text">{count}</span>}
      </div>
      <div className="panel">{children}</div>
    </section>
  );
}

function MetaRow({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="grid grid-cols-[minmax(0,10rem)_1fr] gap-4 border-b border-slate-200 py-2 last:border-b-0">
      <span className="text-xs text-slate-500">{label}</span>
      <span className={cn("text-[13px] text-slate-900", mono && "font-mono")}>{value}</span>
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

function httpCode(result: CheckResult): string | null {
  const metadata = result.metadata as Record<string, unknown> | null;
  if (!metadata) return null;
  const value = metadata.status_code ?? metadata.http_status_code ?? metadata.status;
  if (typeof value === "number" || typeof value === "string") return String(value);
  return null;
}

function findTransitions(results: CheckResult[]): CheckResult[] {
  const transitions: CheckResult[] = [];
  let previous: string | null = null;
  for (const result of results) {
    if (previous !== null && result.status !== previous) transitions.push(result);
    previous = result.status;
  }
  return transitions;
}

function LatencyChart({ results, label, localeTag }: { results: CheckResult[]; label: string; localeTag: string }) {
  const { t } = useI18n();
  const values = results.map((result) => result.latency_ms);
  const max = Math.max(1, ...values);
  const min = Math.min(...values);
  const points = values
    .map((value, index) => {
      const x = values.length === 1 ? 50 : (index / (values.length - 1)) * 100;
      const y = 36 - (value / max) * 30;
      return `${x.toFixed(2)},${y.toFixed(2)}`;
    })
    .join(" ");
  const area = `0,40 ${points} 100,40`;

  return (
    <div>
      <svg
        viewBox="0 0 100 40"
        preserveAspectRatio="none"
        className="h-40 w-full"
        role="img"
        aria-label={label}
      >
        {[10, 20, 30].map((y) => (
          <line
            key={y}
            x1="0"
            x2="100"
            y1={y}
            y2={y}
            className="text-slate-200"
            stroke="currentColor"
            strokeWidth="0.3"
            vectorEffect="non-scaling-stroke"
          />
        ))}
        <polygon points={area} className="fill-sky-600" fillOpacity="0.08" />
        <polyline
          points={points}
          className="text-sky-600"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.2"
          strokeLinejoin="miter"
          vectorEffect="non-scaling-stroke"
        />
      </svg>
      <div className="meta-text mt-2 flex items-center justify-between gap-2">
        <span>{formatDate(results[0]?.checked_at, localeTag)}</span>
        <span className="whitespace-nowrap">
          {t("monitorDetail.minMax", {
            min: formatLatency(min, localeTag),
            max: formatLatency(max, localeTag),
          })}
        </span>
        <span>{formatDate(results[results.length - 1]?.checked_at, localeTag)}</span>
      </div>
    </div>
  );
}
