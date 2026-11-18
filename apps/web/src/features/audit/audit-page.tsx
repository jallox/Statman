import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/ui/feedback";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, api, type AuditLog } from "@/lib/api";
import { useI18n } from "@/lib/i18n";
import { usePaginatedQuery } from "@/lib/query";
import { formatDateTime } from "@/lib/utils";

export function AuditPage() {
  const { t, localeTag } = useI18n();
  const pagination = usePaginatedQuery<AuditLog>(["audit-logs"], (cursor) =>
    api.audit.list({ limit: 50, cursor }),
  );

  return (
    <div>
      <PageHeader title={t("audit.title")} description={t("audit.subtitle")} />

      <Card>
        {pagination.isLoading ? (
          <TableSkeleton label={t("common.loading")} />
        ) : pagination.isError ? (
          <div className="p-4">
            <ErrorState
              title={t("audit.loadFailed")}
              detail={pagination.error instanceof ApiError ? pagination.error.detail : undefined}
              retryLabel={t("common.retry")}
              onRetry={pagination.refetch}
            />
          </div>
        ) : pagination.items.length === 0 ? (
          <EmptyState title={t("audit.empty")} />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("audit.date")}</TableHead>
                <TableHead>{t("audit.actor")}</TableHead>
                <TableHead>{t("audit.action")}</TableHead>
                <TableHead>{t("audit.resource")}</TableHead>
                <TableHead>{t("audit.ip")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {pagination.items.map((entry) => (
                <TableRow key={entry.id}>
                  <TableCell className="whitespace-nowrap text-xs text-slate-500">
                    {formatDateTime(entry.created_at, localeTag)}
                  </TableCell>
                  <TableCell className="font-mono text-xs text-slate-600">
                    {entry.actor_user_id ?? t("audit.system")}
                  </TableCell>
                  <TableCell>
                    <Badge variant="outline">{entry.action}</Badge>
                  </TableCell>
                  <TableCell className="text-xs text-slate-600">
                    <span className="font-medium text-slate-800">{entry.resource_type}</span>
                    {entry.resource_id ? <span className="font-mono"> · {entry.resource_id}</span> : null}
                  </TableCell>
                  <TableCell className="font-mono text-xs text-slate-500">{entry.ip}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}

        {!pagination.isLoading && !pagination.isError && pagination.items.length > 0 ? (
          <div className="flex items-center justify-between border-t border-slate-100 px-4 py-3">
            <div className="flex gap-2">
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
            <span className="text-xs text-slate-500">{pagination.pageIndex + 1}</span>
          </div>
        ) : null}
      </Card>
    </div>
  );
}
