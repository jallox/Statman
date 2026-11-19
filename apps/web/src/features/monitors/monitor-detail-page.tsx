import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Pencil, Play, Trash2 } from "lucide-react";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { Badge, StatusBadge } from "@/components/ui/badge";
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
  formatDate,
  formatDateTime,
  formatLatency,
  formatPercent,
  joinTags,
  uptimeTone,
} from "@/lib/utils";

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
        <Skeleton className="h-28 w-full" />
        <Skeleton className="h-48 w-full" />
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

  return (
    <div>
      <PageHeader
        title={monitor.name}
        description={monitor.description || undefined}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link to="/monitors" className={buttonVariants({ variant: "outline" })}>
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
              <Button variant="danger" onClick={() => setConfirmDelete(true)} aria-label={t("common.delete")}>
                <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
              </Button>
            ) : null}
          </div>
        }
      />

      <div className="grid gap-px border border-slate-200 bg-slate-200 sm:grid-cols-2 xl:grid-cols-4">
        <div className="bg-white p-4">
          <p className="label-mono">{t("monitorDetail.currentState")}</p>
          <div className="mt-2">
            <StatusBadge status={status} label={t(statusKey(status))} />
          </div>
        </div>
        <StatCard label={t("monitorDetail.latency")} value={formatLatency(monitor.state?.last_latency_ms, localeTag)} />
        <StatCard
          label={t("monitorDetail.lastChecked")}
          value={
            monitor.state?.last_checked_at
              ? formatDateTime(monitor.state.last_checked_at, localeTag)
              : t("monitorDetail.notChecked")
          }
        />
        <StatCard
          label={t("monitorDetail.lastChange")}
          value={formatDateTime(monitor.state?.last_status_change_at, localeTag)}
        />
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-x-6 gap-y-2 border border-slate-200 bg-white px-4 py-3">
        <Meta label="TYPE" value={monitor.type.toUpperCase()} />
        <Meta label={t("monitorDetail.region").toUpperCase()} value="LOCAL" />
        <Meta label={t("monitorDetail.interval").toUpperCase()} value={`${monitor.interval_seconds}S`} />
        <Meta label={t("monitorDetail.timeout").toUpperCase()} value={`${monitor.timeout_ms}MS`} />
        {monitor.tags?.length ? <Meta label="TAGS" value={joinTags(monitor.tags)} /> : null}
        {monitor.enabled ? null : <Badge variant="outline">{t("common.disabled")}</Badge>}
      </div>

      <div className="mt-6 grid gap-4 xl:grid-cols-[1.4fr_1fr]">
        <Card>
          <CardHeader>
            <CardTitle>{t("monitorDetail.responseHistory")}</CardTitle>
            <span className="tech-meta">{results.length} SAMPLES</span>
          </CardHeader>
          <CardContent>
            {resultsQuery.isLoading ? (
              <Skeleton className="h-40 w-full" />
            ) : results.length === 0 ? (
              <p className="py-12 text-center text-sm text-slate-600">{t("monitorDetail.noChartData")}</p>
            ) : (
              <LatencyChart results={results} label={t("monitorDetail.responseHistory")} localeTag={localeTag} />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("monitorDetail.uptimeTitle")}</CardTitle>
            <span className="tech-meta">90D</span>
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
              <p className="text-sm text-slate-600">{t("monitorDetail.uptimeNoData")}</p>
            ) : (
              <>
                <div className="flex h-20 items-end gap-px bg-slate-100 p-px" role="img" aria-label={t("monitorDetail.uptimeTitle")}>
                  {uptime.map((day) => {
                    const dayValue = day.day;
                    const label = t("monitorDetail.uptimeDay", {
                      date: formatDate(dayValue, localeTag),
                      pct: formatPercent(day.uptime_pct, localeTag),
                      up: day.up_checks,
                      total: day.total_checks,
                    });
                    return (
                      <div key={dayValue} title={label} className="flex h-full flex-1 items-end">
                        <div
                          className={`w-full ${uptimeTone(day.uptime_pct, day.total_checks)}`}
                          style={{ height: `${Math.max(2, day.uptime_pct)}%` }}
                        />
                      </div>
                    );
                  })}
                </div>
                <div className="tech-meta mt-2 flex items-center justify-between">
                  <span>{formatDate(uptime[0]?.day, localeTag)}</span>
                  <span>{formatDate(uptime[uptime.length - 1]?.day, localeTag)}</span>
                </div>
                <p className="tech-meta mt-4">{t("monitorDetail.uptimeSubtitle")}</p>
              </>
            )}
          </CardContent>
        </Card>
      </div>

      <Card className="mt-4">
        <CardHeader>
          <CardTitle>{t("monitorDetail.transitions")}</CardTitle>
          <span className="tech-meta">{String(transitions.length).padStart(2, "0")}</span>
        </CardHeader>
        <CardContent className="p-0">
          {transitions.length === 0 ? (
            <p className="px-4 py-8 text-center text-sm text-slate-600">{t("monitorDetail.noChartData")}</p>
          ) : (
            <ul className="divide-y divide-slate-200">
              {transitions.map((result) => (
                <li key={result.id} className="grid grid-cols-[auto_1fr_auto] items-center gap-4 px-4 py-2.5">
                  <span className="tech-meta w-20">{formatDateTime(result.checked_at, localeTag)}</span>
                  <span className="font-mono text-xs uppercase text-slate-800">
                    {result.status === "up" ? "→ STABLE" : result.status.toUpperCase()}
                  </span>
                  <span className="tech-meta">{formatLatency(result.latency_ms, localeTag)}</span>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      <Card className="mt-4">
        <CardHeader>
          <CardTitle>{t("monitorDetail.resultsTitle")}</CardTitle>
          <span className="tech-meta">{results.length}</span>
        </CardHeader>
        {resultsQuery.isLoading ? (
          <TableSkeleton label={t("common.loading")} />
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
                  <TableCell className="whitespace-nowrap font-mono text-xs tabular-nums">
                    {formatDateTime(result.checked_at, localeTag)}
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={result.status} label={t(statusKey(result.status))} />
                  </TableCell>
                  <TableCell className="font-mono text-xs tabular-nums">
                    {httpCode(result) ?? "—"}
                  </TableCell>
                  <TableCell className="font-mono text-xs tabular-nums">
                    {formatLatency(result.latency_ms, localeTag)}
                  </TableCell>
                  <TableCell className="max-w-md text-xs text-slate-600">
                    {result.error ? <span className="break-words text-rose-700">{result.error}</span> : "—"}
                    {result.metadata && Object.keys(result.metadata).length > 0 ? (
                      <details className="mt-1">
                        <summary className="cursor-pointer text-slate-500">
                          {t("monitorDetail.metadata")}
                        </summary>
                        <pre className="mt-1 max-h-32 overflow-auto border border-slate-200 bg-slate-50 p-2 text-[11px]">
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
      </Card>

      <Card className="mt-4">
        <CardHeader>
          <CardTitle>{t("monitorDetail.configuration")}</CardTitle>
          <span className="tech-meta">JSON</span>
        </CardHeader>
        <CardContent>
          <pre className="max-h-72 overflow-auto border border-slate-200 bg-slate-50 p-3 text-xs">
            {JSON.stringify(monitor.config, null, 2)}
          </pre>
        </CardContent>
      </Card>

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

function Meta({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="label-mono">{label}</p>
      <p className="mt-0.5 font-mono text-xs text-slate-900">{value}</p>
    </div>
  );
}

function StatCard({ label, value }: { label: string; value: string }) {
  return (
    <div className="bg-white p-4">
      <p className="label-mono">{label}</p>
      <p className="mt-2 font-mono text-sm font-semibold tabular-nums text-slate-900">{value}</p>
    </div>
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
          <line key={y} x1="0" x2="100" y1={y} y2={y} stroke="#E2E8F0" strokeWidth="0.3" vectorEffect="non-scaling-stroke" />
        ))}
        <polygon points={area} fill="#2F5BEA" fillOpacity="0.08" />
        <polyline
          points={points}
          fill="none"
          stroke="#2456E6"
          strokeWidth="1.2"
          strokeLinejoin="miter"
          vectorEffect="non-scaling-stroke"
        />
      </svg>
      <div className="tech-meta mt-2 flex items-center justify-between">
        <span>{formatDate(results[0]?.checked_at, localeTag)}</span>
        <span>MIN {min}MS / MAX {max}MS</span>
        <span>{formatDate(results[results.length - 1]?.checked_at, localeTag)}</span>
      </div>
    </div>
  );
}
