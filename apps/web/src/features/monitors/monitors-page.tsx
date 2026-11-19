import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { useDeferredValue, useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { Badge, StatusBadge } from "@/components/ui/badge";
import { buttonVariants, Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/ui/feedback";
import { Input, Label, Select } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type Monitor, type MonitorType } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { statusKey, useI18n } from "@/lib/i18n";
import { usePaginatedQuery } from "@/lib/query";
import { cn, formatDateTime, formatLatency, joinTags } from "@/lib/utils";

const monitorTypes: MonitorType[] = ["http", "tcp", "icmp"];
const monitorStatuses = ["up", "degraded", "down", "unknown"] as const;
const statusTone: Record<string, string> = {
  up: "text-emerald-600",
  degraded: "text-amber-600",
  down: "text-rose-600",
  unknown: "text-slate-500",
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
              <Plus aria-hidden="true" className="h-3.5 w-3.5" />
              {t("monitors.new")}
            </Link>
          ) : null
        }
      />

      {!pagination.isLoading && !pagination.isError ? (
        <section className="mb-4 grid gap-px border border-slate-200 bg-slate-200 sm:grid-cols-2 xl:grid-cols-5">
          <div className="bg-white p-3">
            <p className="label-ui">{t("overview.total")}</p>
            <p className="metric-value mt-2 text-slate-900">
              {String(monitors.length).padStart(2, "0")}
            </p>
          </div>
          {monitorStatuses.map((status) => (
            <div key={status} className="bg-white p-3">
              <p className="label-ui">{t(statusKey(status))}</p>
              <p className={cn("metric-value mt-2", statusTone[status])}>
                {String(monitors.filter((monitor) => (monitor.state?.status ?? "unknown") === status).length).padStart(2, "0")}
              </p>
            </div>
          ))}
        </section>
      ) : null}

      <Card className="mb-4">
        <CardHeader>
          <CardTitle>{t("monitors.filters")}</CardTitle>
          <span className="meta-text">
            {String(monitors.length).padStart(2, "0")} / {String(pagination.items.length).padStart(2, "0")}
          </span>
        </CardHeader>
        <CardContent className="p-0">
          <div className="grid gap-px bg-slate-200 sm:grid-cols-2 xl:grid-cols-5">
            <FilterField label={t("common.search")} htmlFor="monitor-search" className="sm:col-span-2">
              <Input
                id="monitor-search"
                type="search"
                className="text-xs"
                placeholder={t("monitors.searchPlaceholder")}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
              />
            </FilterField>
            <FilterField label={t("monitors.filterGroup")} htmlFor="filter-group">
              <Select
                id="filter-group"
                className="text-xs"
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
                className="text-xs"
                value={typeFilter}
                onChange={(event) => setTypeFilter(event.target.value)}
              >
                <option value="">{t("monitors.allTypes")}</option>
                {monitorTypes.map((type) => (
                  <option key={type} value={type}>
                    {type.toUpperCase()}
                  </option>
                ))}
              </Select>
            </FilterField>
            <FilterField label={t("monitors.filterStatus")} htmlFor="filter-status">
              <Select
                id="filter-status"
                className="text-xs"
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
            <FilterField label={t("monitors.tags")} htmlFor="filter-tags" className="sm:col-span-2">
              <Input
                id="filter-tags"
                className="text-xs"
                value={tagFilter}
                onChange={(event) => setTagFilter(event.target.value)}
              />
            </FilterField>
          </div>
        </CardContent>
      </Card>

      <Card>
        {pagination.isLoading ? (
          <TableSkeleton label={t("common.loading")} rows={6} columns={7} />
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
                        className="text-xs font-semibold text-slate-900 hover:text-sky-700"
                      >
                        {monitor.name}
                      </Link>
                      <div className="meta-text mt-1 flex flex-wrap gap-x-3 gap-y-1">
                        <span>{t("monitors.intervalValue", { seconds: monitor.interval_seconds })}</span>
                        {monitor.tags?.length ? <span>{joinTags(monitor.tags)}</span> : null}
                      </div>
                      {monitor.enabled ? null : (
                        <Badge variant="outline" className="mt-1">
                          {t("common.disabled")}
                        </Badge>
                      )}
                    </TableCell>
                    <TableCell>
                      <Badge variant="info">{monitor.type.toUpperCase()}</Badge>
                    </TableCell>
                    <TableCell className="text-xs text-slate-600">
                      {monitor.group_id ? (groupsById.get(monitor.group_id) ?? "—") : "—"}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={status} label={t(statusKey(status))} />
                    </TableCell>
                    <TableCell className="text-xs tabular-nums">
                      {formatLatency(monitor.state?.last_latency_ms, localeTag)}
                    </TableCell>
                    <TableCell className="meta-text">
                      {monitor.state?.last_checked_at
                        ? formatDateTime(monitor.state.last_checked_at, localeTag)
                        : t("monitorDetail.notChecked")}
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center justify-end gap-1">
                        {canWrite ? (
                          <Button
                            variant="ghost"
                            size="icon"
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
                            className={buttonVariants({ variant: "ghost", size: "icon" })}
                            aria-label={t("monitors.edit")}
                          >
                            <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
                          </Link>
                        ) : null}
                        {canWrite ? (
                          <Button
                            variant="ghost"
                            size="icon"
                            onClick={() => setDeleteTarget(monitor)}
                            aria-label={t("common.delete")}
                          >
                            <Trash2 aria-hidden="true" className="h-3.5 w-3.5 text-rose-600" />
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
          <div className="flex items-center justify-between border-t border-slate-200 bg-slate-50 px-4 py-3">
            <span className="meta-text">
              PAGE {pagination.pageIndex + 1} · {String(monitors.length).padStart(2, "0")} ROWS
            </span>
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                onClick={pagination.previousPage}
                disabled={!pagination.hasPrevious || pagination.isFetching}
              >
                {t("common.previous")}
              </Button>
              <Button
                variant="outline"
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
    <div className={cn("bg-white p-3", className)}>
      <Label htmlFor={htmlFor}>{label}</Label>
      {children}
    </div>
  );
}
