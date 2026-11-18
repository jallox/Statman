import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Pencil, Play, Trash2 } from "lucide-react";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { Badge, StatusBadge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, Skeleton, TableSkeleton } from "@/components/ui/feedback";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useI18n, statusKey } from "@/lib/i18n";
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
      toast.success(
        t("monitorDetail.checkDone", { status: t(statusKey(result.status)) }),
      );
      queryClient.invalidateQueries({ queryKey: ["monitors"] });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409) {
        toast.error(t("monitorDetail.checkAlreadyRunning"));
        return;
      }
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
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
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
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

  return (
    <div>
      <PageHeader
        title={monitor.name}
        description={monitor.description || undefined}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link
              to="/monitors"
              className="inline-flex items-center gap-2 rounded-md border border-slate-300 px-3 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-100"
            >
              <ArrowLeft aria-hidden="true" className="h-4 w-4" />
              {t("monitorDetail.backToList")}
            </Link>
            {canWrite ? (
              <Button
                variant="outline"
                onClick={() => checkMutation.mutate()}
                disabled={checkMutation.isPending}
              >
                <Play aria-hidden="true" className="h-4 w-4" />
                {checkMutation.isPending ? t("monitorDetail.runningCheck") : t("monitorDetail.runCheck")}
              </Button>
            ) : null}
            {canWrite ? (
              <Link
                to={`/monitors/${monitor.id}/edit`}
                className="inline-flex items-center gap-2 rounded-md border border-slate-300 px-3 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-100"
              >
                <Pencil aria-hidden="true" className="h-4 w-4" />
                {t("common.edit")}
              </Link>
            ) : null}
            {canWrite ? (
              <Button variant="danger" onClick={() => setConfirmDelete(true)} aria-label={t("common.delete")}>
                <Trash2 aria-hidden="true" className="h-4 w-4" />
              </Button>
            ) : null}
          </div>
        }
      />

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Card>
          <CardContent>
            <p className="text-xs font-medium uppercase tracking-wide text-slate-500">
              {t("monitorDetail.currentState")}
            </p>
            <div className="mt-2">
              <StatusBadge status={status} label={t(statusKey(status))} />
            </div>
          </CardContent>
        </Card>
        <StatCard
          label={t("monitorDetail.latency")}
          value={formatLatency(monitor.state?.last_latency_ms, localeTag)}
        />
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

      <div className="mt-4 flex flex-wrap items-center gap-2 text-xs text-slate-500">
        <Badge variant="info">{monitor.type.toUpperCase()}</Badge>
        <span>
          {t("monitorDetail.interval")}: {monitor.interval_seconds}s
        </span>
        <span>
          {t("monitorDetail.timeout")}: {monitor.timeout_ms} ms
        </span>
        {monitor.tags?.length ? <span>{joinTags(monitor.tags)}</span> : null}
        {monitor.enabled ? null : <Badge variant="outline">{t("common.disabled")}</Badge>}
      </div>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>{t("monitorDetail.uptimeTitle")}</CardTitle>
          <p className="mt-1 text-sm text-slate-500">{t("monitorDetail.uptimeSubtitle")}</p>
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
            <p className="text-sm text-slate-500">{t("monitorDetail.uptimeNoData")}</p>
          ) : (
            <>
              <div className="flex h-16 items-end gap-[3px]" role="img" aria-label={t("monitorDetail.uptimeTitle")}>
                {uptime.map((day) => {
                  const dayValue = day.day;
                  const label = t("monitorDetail.uptimeDay", {
                    date: formatDate(dayValue, localeTag),
                    pct: formatPercent(day.uptime_pct, localeTag),
                    up: day.up_checks,
                    total: day.total_checks,
                  });
                  return (
                    <div
                      key={dayValue}
                      title={label}
                      className={`h-full flex-1 rounded-sm ${uptimeTone(day.uptime_pct, day.total_checks)}`}
                    />
                  );
                })}
              </div>
              <div className="mt-2 flex items-center justify-between text-xs text-slate-500">
                <span>{formatDate(uptime[0]?.day, localeTag)}</span>
                <span>{formatDate(uptime[uptime.length - 1]?.day, localeTag)}</span>
              </div>
            </>
          )}
        </CardContent>
      </Card>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>{t("monitorDetail.resultsTitle")}</CardTitle>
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
        ) : (resultsQuery.data?.items ?? []).length === 0 ? (
          <EmptyState title={t("monitorDetail.resultsEmpty")} />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("monitorDetail.checkedAt")}</TableHead>
                <TableHead>{t("monitorDetail.resultStatus")}</TableHead>
                <TableHead>{t("monitorDetail.duration")}</TableHead>
                <TableHead>{t("monitorDetail.error")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {(resultsQuery.data?.items ?? []).map((result) => (
                <TableRow key={result.id}>
                  <TableCell className="whitespace-nowrap text-xs">
                    {formatDateTime(result.checked_at, localeTag)}
                  </TableCell>
                  <TableCell>
                    <StatusBadge
                      status={result.status}
                      label={t(statusKey(result.status))}
                    />
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatLatency(result.latency_ms, localeTag)}
                  </TableCell>
                  <TableCell className="max-w-md text-xs text-slate-600">
                    {result.error ? (
                      <span className="break-words text-rose-700">{result.error}</span>
                    ) : (
                      "—"
                    )}
                    {result.metadata && Object.keys(result.metadata).length > 0 ? (
                      <details className="mt-1">
                        <summary className="cursor-pointer text-slate-500">
                          {t("monitorDetail.metadata")}
                        </summary>
                        <pre className="mt-1 max-h-32 overflow-auto rounded bg-slate-50 p-2 text-[11px]">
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

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>{t("monitorDetail.configuration")}</CardTitle>
        </CardHeader>
        <CardContent>
          <pre className="max-h-72 overflow-auto rounded bg-slate-50 p-3 text-xs">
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

function StatCard({ label, value }: { label: string; value: string }) {
  return (
    <Card>
      <CardContent>
        <p className="text-xs font-medium uppercase tracking-wide text-slate-500">{label}</p>
        <p className="mt-2 text-sm font-semibold text-slate-900">{value}</p>
      </CardContent>
    </Card>
  );
}
