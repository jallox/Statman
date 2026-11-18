import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { useDeferredValue, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Badge, StatusBadge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/ui/feedback";
import { Input, Label, Select } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type Monitor, type MonitorType } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useI18n, statusKey } from "@/lib/i18n";
import { usePaginatedQuery } from "@/lib/query";
import { formatDateTime, formatLatency, joinTags } from "@/lib/utils";

const monitorTypes: MonitorType[] = ["http", "tcp", "icmp"];
const monitorStatuses = ["up", "degraded", "down", "unknown"] as const;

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
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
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
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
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
            <Link
              to="/monitors/new"
              className="inline-flex items-center gap-2 rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800"
            >
              <Plus aria-hidden="true" className="h-4 w-4" />
              {t("monitors.new")}
            </Link>
          ) : null
        }
      />

      <Card className="mb-4">
        <div className="grid gap-3 p-4 sm:grid-cols-2 xl:grid-cols-5">
          <div className="xl:col-span-2">
            <Label htmlFor="monitor-search">{t("common.search")}</Label>
            <Input
              id="monitor-search"
              type="search"
              className="mt-1"
              placeholder={t("monitors.searchPlaceholder")}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="filter-group">{t("monitors.filterGroup")}</Label>
            <Select
              id="filter-group"
              className="mt-1"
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
          </div>
          <div>
            <Label htmlFor="filter-type">{t("monitors.filterType")}</Label>
            <Select
              id="filter-type"
              className="mt-1"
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
          </div>
          <div>
            <Label htmlFor="filter-status">{t("monitors.filterStatus")}</Label>
            <Select
              id="filter-status"
              className="mt-1"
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
          </div>
          <div className="xl:col-span-2">
            <Label htmlFor="filter-tags">{t("monitors.tags")}</Label>
            <Input
              id="filter-tags"
              className="mt-1"
              value={tagFilter}
              onChange={(event) => setTagFilter(event.target.value)}
            />
          </div>
        </div>
      </Card>

      <Card>
        {pagination.isLoading ? (
          <TableSkeleton label={t("common.loading")} />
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
                <Link
                  to="/monitors/new"
                  className="inline-flex items-center gap-2 rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800"
                >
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
                        className="font-medium text-slate-900 hover:underline"
                      >
                        {monitor.name}
                      </Link>
                      <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs text-slate-500">
                        <span>{t("monitors.intervalValue", { seconds: monitor.interval_seconds })}</span>
                        {monitor.enabled ? null : (
                          <Badge variant="outline">{t("common.disabled")}</Badge>
                        )}
                        {monitor.tags?.length ? <span>{joinTags(monitor.tags)}</span> : null}
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant="info">{monitor.type.toUpperCase()}</Badge>
                    </TableCell>
                    <TableCell>
                      {monitor.group_id ? (groupsById.get(monitor.group_id) ?? "—") : "—"}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={status} label={t(statusKey(status))} />
                    </TableCell>
                    <TableCell className="tabular-nums">
                      {formatLatency(monitor.state?.last_latency_ms, localeTag)}
                    </TableCell>
                    <TableCell className="text-xs text-slate-500">
                      {monitor.state?.last_checked_at
                        ? formatDateTime(monitor.state.last_checked_at, localeTag)
                        : t("monitorDetail.notChecked")}
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center justify-end gap-1">
                        {canWrite ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => checkMutation.mutate(monitor.id)}
                            disabled={isChecking}
                            aria-label={t("monitors.runCheck")}
                          >
                            {isChecking ? (
                              <Loader2 aria-hidden="true" className="h-4 w-4 animate-spin" />
                            ) : (
                              <Check aria-hidden="true" className="h-4 w-4" />
                            )}
                          </Button>
                        ) : null}
                        {canWrite ? (
                          <Link
                            to={`/monitors/${monitor.id}/edit`}
                            className="inline-flex h-8 w-8 items-center justify-center rounded-md text-slate-600 hover:bg-slate-100"
                            aria-label={t("monitors.edit")}
                          >
                            <Pencil aria-hidden="true" className="h-4 w-4" />
                          </Link>
                        ) : null}
                        {canWrite ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => setDeleteTarget(monitor)}
                            aria-label={t("common.delete")}
                          >
                            <Trash2 aria-hidden="true" className="h-4 w-4 text-rose-600" />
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
          <div className="flex items-center justify-between border-t border-slate-100 px-4 py-3 text-sm">
            <span className="text-xs text-slate-500">{pagination.pageIndex + 1}</span>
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
