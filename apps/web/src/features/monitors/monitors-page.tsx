import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Loader2, Pencil, Trash2 } from "lucide-react";
import { useDeferredValue, useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { buttonVariants, Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/ui/feedback";
import { Input, Label, Select } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type Monitor, type MonitorType } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { statusKey, useI18n } from "@/lib/i18n";
import { usePaginatedQuery } from "@/lib/query";
import { cn, formatDateTime, formatLatency, formatPercent, joinTags } from "@/lib/utils";

const monitorTypes: MonitorType[] = ["http", "tcp", "icmp"];
const monitorStatuses = ["up", "degraded", "down", "unknown"] as const;
const statusTone: Record<string, string> = {
  up: "text-emerald-700",
  degraded: "text-amber-700",
  down: "text-rose-700",
  unknown: "text-slate-500",
};
const statusDot: Record<string, string> = {
  up: "bg-emerald-500",
  degraded: "bg-amber-500",
  down: "bg-rose-500",
  unknown: "bg-slate-400",
};

export function MonitorsPage() {
  const { t, localeTag } = useI18n();
  const { hasPermission } = useAuth();
  const toast = useToast();
  const queryClient = useQueryClient();

  const [search, setSearch] = useState("");
  const [groupFilter, setGroupFilter] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [tagFilter, setTagFilter] = useState("");
  const [deleteTarget, setDeleteTarget] = useState<Monitor | null>(null);
  const deferredSearch = useDeferredValue(search.trim());

  const groupsQuery = useQuery({
    queryKey: ["monitor-groups"],
    queryFn: () => api.groups.list(),
  });

  const pagination = usePaginatedQuery<Monitor>(
    ["monitors", "list", groupFilter, typeFilter, deferredSearch],
    (cursor) =>
      api.monitors.list({
        group_id: groupFilter || undefined,
        type: (typeFilter || undefined) as MonitorType | undefined,
        q: deferredSearch || undefined,
        limit: 50,
        cursor,
      }),
  );

  const uptimeQueries = useQueries({
    queries: pagination.items.map((monitor) => ({
      queryKey: ["monitors", monitor.id, "uptime", 7],
      queryFn: () => api.monitors.uptime(monitor.id, 7),
      staleTime: 60_000,
      enabled: !pagination.isLoading && !pagination.isError,
    })),
  });

  const uptimeById = new Map<string, number | null>();
  pagination.items.forEach((monitor, index) => {
    const days = uptimeQueries[index]?.data?.items ?? [];
    const total = days.reduce((sum, day) => sum + day.total_checks, 0);
    const up = days.reduce((sum, day) => sum + day.up_checks, 0);
    uptimeById.set(monitor.id, total > 0 ? (up / total) * 100 : null);
  });

  const { reset } = pagination;
  useEffect(() => {
    reset();
  }, [groupFilter, typeFilter, deferredSearch, reset]);

  const checkMutation = useMutation({
    mutationFn: (id: string) => api.monitors.check(id),
    onSuccess: () => {
      toast.success(t("monitors.checkDone"));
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
    mutationFn: (id: string) => api.monitors.remove(id),
    onSuccess: () => {
      toast.success(t("monitors.deleted"));
      setDeleteTarget(null);
      queryClient.invalidateQueries({ queryKey: ["monitors"] });
    },
    onError: (error) => {
      toast.error(
        error instanceof ApiError ? error.title : t("common.error"),
        error instanceof ApiError ? error.detail : undefined,
      );
    },
  });

  const groupsById = new Map((groupsQuery.data?.items ?? []).map((group) => [group.id, group.name]));
  const monitors = pagination.items.filter((monitor) => {
    if (statusFilter && (monitor.state?.status ?? "unknown") !== statusFilter) return false;
    if (tagFilter) {
      const needle = tagFilter.trim().toLowerCase();
      const tags = monitor.tags ?? [];
      if (!tags.some((tag) => tag.toLowerCase().includes(needle))) return false;
    }
    return true;
  });
  const canWrite = hasPermission("monitor:write");

  return (
    <div>
      <PageHeader
        title={t("monitors.title")}
        description={t("monitors.subtitle")}
        actions={
          canWrite ? (
            <Link to="/monitors/new" className={buttonVariants({ variant: "primary" })}>
              {t("monitors.new")}
            </Link>
          ) : null
        }
      />

      {!pagination.isLoading && !pagination.isError ? (
        <div className="mb-3 grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
          <SummaryCard label={t("overview.total")} value={monitors.length} />
          {monitorStatuses.map((status) => (
            <SummaryCard
              key={status}
              label={t(statusKey(status))}
              value={monitors.filter((monitor) => (monitor.state?.status ?? "unknown") === status).length}
              tone={statusTone[status]}
            />
          ))}
        </div>
      ) : null}

      <div className="panel mb-3 flex flex-wrap items-end gap-3 p-3">
        <FilterField label={t("common.search")} htmlFor="monitor-search" className="min-w-[220px] flex-1">
          <Input
            id="monitor-search"
            type="search"
            className="h-8 text-xs"
            placeholder={t("monitors.searchPlaceholder")}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
        </FilterField>
        <FilterField label={t("monitors.filterGroup")} htmlFor="filter-group">
          <Select
            id="filter-group"
            className="h-8 text-xs"
            value={groupFilter}
            onChange={(event) => setGroupFilter(event.target.value)}
          >
            <option value="">{t("monitors.allGroups")}</option>
            {(groupsQuery.data?.items ?? []).map((group) => (
              <option key={group.id} value={group.id}>
                {group.name}
              </option>
            ))}
          </Select>
        </FilterField>
        <FilterField label={t("monitors.filterType")} htmlFor="filter-type">
          <Select
            id="filter-type"
            className="h-8 text-xs"
            value={typeFilter}
            onChange={(event) => setTypeFilter(event.target.value)}
          >
            <option value="">{t("monitors.allTypes")}</option>
            {monitorTypes.map((type) => (
              <option key={type} value={type}>
                {type}
              </option>
            ))}
          </Select>
        </FilterField>
        <FilterField label={t("monitors.filterStatus")} htmlFor="filter-status">
          <Select
            id="filter-status"
            className="h-16 text-xs"
            value={statusFilter}
            onChange={(event) => setStatusFilter(event.target.value)}
          >
            <option value="">{t("monitors.allStatuses")}</option>
            {monitorStatuses.map((status) => (
              <option key={status} value={status}>
                {t(statusKey(status))}
              </option>
            ))}
          </Select>
        </FilterField>
        <FilterField label={t("monitors.tags")} htmlFor="filter-tags" className="min-w-[160px] flex-1">
          <Input
            id="filter-tags"
            className="h-8 text-xs"
            value={tagFilter}
            onChange={(event) => setTagFilter(event.target.value)}
          />
        </FilterField>
      </div>

      <Card>
        {pagination.isLoading ? (
          <TableSkeleton label={t("common.loading")} rows={6} columns={8} />
        ) : pagination.isError ? (
          <div className="p-4">
            <ErrorState
              title={t("monitors.loadFailed")}
              detail={pagination.error instanceof ApiError ? pagination.error.detail : undefined}
              retryLabel={t("common.retry")}
              onRetry={pagination.refetch}
            />
          </div>
        ) : monitors.length === 0 ? (
          <EmptyState
            title={t("monitors.empty")}
            description={t("monitors.emptyHint")}
            action={
              canWrite ? (
                <Link to="/monitors/new" className={buttonVariants({ variant: "primary" })}>
                  {t("monitors.new")}
                </Link>
              ) : null
            }
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("monitors.name")}</TableHead>
                <TableHead>{t("common.type")}</TableHead>
                <TableHead>{t("common.group")}</TableHead>
                <TableHead>{t("monitors.state")}</TableHead>
                <TableHead>{t("monitors.latency")}</TableHead>
                <TableHead>{t("monitors.uptime")}</TableHead>
                <TableHead>{t("monitors.lastCheck")}</TableHead>
                <TableHead className="text-right">{t("common.actions")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {monitors.map((monitor) => {
                const status = monitor.state?.status ?? "unknown";
                const isChecking = checkMutation.isPending && checkMutation.variables === monitor.id;
                return (
                  <TableRow key={monitor.id}>
                    <TableCell>
                      <Link
                        to={`/monitors/${monitor.id}`}
                        className="text-[13px] font-medium text-slate-900 hover:text-sky-700"
                      >
                        {monitor.name}
                      </Link>
                      <div className="meta-text mt-1 flex flex-wrap gap-x-3 gap-y-1">
                        <span>{t("monitors.intervalValue", { seconds: monitor.interval_seconds })}</span>
                        {monitor.tags?.length ? <span>{joinTags(monitor.tags)}</span> : null}
                        {monitor.enabled ? null : <span>{t("common.disabled")}</span>}
                      </div>
                    </TableCell>
                    <TableCell>
                      <span className="font-mono text-xs text-slate-600">{monitor.type}</span>
                    </TableCell>
                    <TableCell className="text-xs text-slate-600">
                      {monitor.group_id ? (groupsById.get(monitor.group_id) ?? "—") : "—"}
                    </TableCell>
                    <TableCell>
                      <StatusText status={status} label={t(statusKey(status))} />
                    </TableCell>
                    <TableCell className="text-xs tabular-nums">
                      {formatLatency(monitor.state?.last_latency_ms, localeTag)}
                    </TableCell>
                    <TableCell className="text-xs tabular-nums">
                      {formatPercent(uptimeById.get(monitor.id) ?? null, localeTag)}
                    </TableCell>
                    <TableCell>
                      {monitor.state?.last_checked_at ? (
                        <span className="meta-text">{formatDateTime(monitor.state.last_checked_at, localeTag)}</span>
                      ) : (
                        <span className="text-xs text-slate-500">{t("monitorDetail.notChecked")}</span>
                      )}
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center justify-end gap-0.5">
                        {canWrite ? (
                          <Button
                            variant="ghost"
                            size="icon"
                            className="size-7 hover:text-emerald-700"
                            onClick={() => checkMutation.mutate(monitor.id)}
                            disabled={isChecking}
                            aria-label={t("monitors.runCheck")}
                          >
                            {isChecking ? (
                              <Loader2 aria-hidden="true" className="h-3.5 w-3.5 animate-spin" />
                            ) : (
                              <Check aria-hidden="true" className="h-3.5 w-3.5" />
                            )}
                          </Button>
                        ) : null}
                        {canWrite ? (
                          <Link
                            to={`/monitors/${monitor.id}/edit`}
                            className={cn(buttonVariants({ variant: "ghost", size: "icon" }), "size-7")}
                            aria-label={t("monitors.edit")}
                          >
                            <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
                          </Link>
                        ) : null}
                        {canWrite ? (
                          <Button
                            variant="ghost"
                            size="icon"
                            className="size-7 hover:text-rose-700"
                            onClick={() => setDeleteTarget(monitor)}
                            aria-label={t("common.delete")}
                          >
                            <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
                          </Button>
                        ) : null}
                      </div>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}

        {!pagination.isLoading && !pagination.isError && monitors.length > 0 ? (
          <div className="flex items-center justify-between border-t border-slate-200 px-4 py-2">
            <span className="meta-text">
              {t("monitors.pageSummary", {
                page: pagination.pageIndex + 1,
                visible: monitors.length,
                total: pagination.items.length,
              })}
            </span>
            <div className="flex items-center gap-1">
              <Button
                variant="ghost"
                size="sm"
                onClick={pagination.previousPage}
                disabled={!pagination.hasPrevious || pagination.isFetching}
              >
                {t("common.previous")}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={pagination.nextPage}
                disabled={!pagination.hasNext || pagination.isFetching}
              >
                {t("common.next")}
              </Button>
            </div>
          </div>
        ) : null}
      </Card>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null);
        }}
        title={t("monitors.deleteTitle")}
        description={t("monitors.deleteBody", { name: deleteTarget?.name ?? "" })}
        confirmLabel={deleteMutation.isPending ? t("common.deleting") : t("common.delete")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => {
          if (deleteTarget) deleteMutation.mutate(deleteTarget.id);
        }}
        isPending={deleteMutation.isPending}
      />
    </div>
  );
}

function SummaryCard({ label, value, tone }: { label: string; value: number; tone?: string }) {
  return (
    <div className="panel px-4 py-3">
      <p className="label-ui">{label}</p>
      <p className={cn("metric-value mt-1", tone)}>{value}</p>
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

function FilterField({
  label,
  htmlFor,
  className,
  children,
}: {
  label: string;
  htmlFor: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={cn("min-w-[150px]", className)}>
      <Label htmlFor={htmlFor}>{label}</Label>
      {children}
    </div>
  );
}
