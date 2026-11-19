import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Pencil, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ConfirmDialog, Dialog, DialogContent } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/ui/feedback";
import { FieldError, Input, Label, Textarea } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type MonitorGroup } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { zodResolver } from "@/lib/form";
import { useI18n } from "@/lib/i18n";
import { formatDateTime } from "@/lib/utils";

function buildSchema(t: (key: string, values?: Record<string, string | number>) => string) {
  return z.object({
    name: z
      .string()
      .trim()
      .min(1, t("validation.required"))
      .max(200, t("validation.maxLength", { max: 200 })),
    description: z.string().max(2000, t("validation.maxLength", { max: 2000 })),
    sort_order: z.coerce
      .number({ invalid_type_error: t("validation.integer") })
      .int(t("validation.integer")),
  });
}

type GroupValues = z.infer<ReturnType<typeof buildSchema>>;

export function GroupsPage() {
  const { t, localeTag } = useI18n();
  const { hasPermission } = useAuth();
  const toast = useToast();
  const queryClient = useQueryClient();
  const canWrite = hasPermission("group:write");

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<MonitorGroup | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MonitorGroup | null>(null);

  const groupsQuery = useQuery({
    queryKey: ["monitor-groups"],
    queryFn: () => api.groups.list(),
  });

  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<GroupValues>({
    resolver: zodResolver(buildSchema(t)),
    defaultValues: { name: "", description: "", sort_order: 0 },
  });

  useEffect(() => {
    if (!dialogOpen) return;
    reset({
      name: editing?.name ?? "",
      description: editing?.description ?? "",
      sort_order: editing?.sort_order ?? 0,
    });
  }, [dialogOpen, editing, reset]);

  const saveMutation = useMutation({
    mutationFn: (values: GroupValues) =>
      editing
        ? api.groups.update(editing.id, values)
        : api.groups.create(values),
    onSuccess: () => {
      toast.success(editing ? t("groups.updated") : t("groups.created"));
      setDialogOpen(false);
      setEditing(null);
      queryClient.invalidateQueries({ queryKey: ["monitor-groups"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.groups.remove(id),
    onSuccess: () => {
      toast.success(t("groups.deleted"));
      setDeleteTarget(null);
      queryClient.invalidateQueries({ queryKey: ["monitor-groups"] });
      queryClient.invalidateQueries({ queryKey: ["monitors"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const openCreateDialog = () => {
    setEditing(null);
    setDialogOpen(true);
  };
  const groups = groupsQuery.data?.items ?? [];

  return (
    <div>
      <PageHeader title={t("groups.title")} description={t("groups.subtitle")} />

      <Card>
        <div className="panel-header">
          <h2 className="text-xs font-semibold text-slate-700">{t("nav.groups")}</h2>
          <div className="flex items-center gap-3">
            {canWrite ? (
              <Button size="sm" variant="secondary" onClick={openCreateDialog}>
                {t("groups.new")}
              </Button>
            ) : null}
          </div>
        </div>

        {groupsQuery.isLoading ? (
          <TableSkeleton label={t("common.loading")} columns={5} />
        ) : groupsQuery.isError ? (
          <div className="p-4">
            <ErrorState
              title={t("groups.loadFailed")}
              detail={groupsQuery.error instanceof ApiError ? groupsQuery.error.detail : undefined}
              retryLabel={t("common.retry")}
              onRetry={() => void groupsQuery.refetch()}
            />
          </div>
        ) : groups.length === 0 ? (
          <EmptyState
            title={t("groups.empty")}
            description={t("groups.emptyHint")}
            action={
              canWrite ? (
                <Button size="sm" variant="secondary" onClick={openCreateDialog}>
                  {t("groups.new")}
                </Button>
              ) : null
            }
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("groups.name")}</TableHead>
                <TableHead>{t("groups.description")}</TableHead>
                <TableHead>{t("groups.sortOrder")}</TableHead>
                <TableHead>{t("common.updatedAt")}</TableHead>
                <TableHead className="w-20 text-right">{t("common.actions")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {groups.map((group) => (
                <TableRow key={group.id}>
                  <TableCell className="font-medium text-slate-900">{group.name}</TableCell>
                  <TableCell className="text-slate-600">{group.description || "—"}</TableCell>
                  <TableCell className="tabular-nums text-slate-600">{group.sort_order}</TableCell>
                  <TableCell className="meta-text">
                    {formatDateTime(group.updated_at, localeTag)}
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center justify-end gap-1">
                      {canWrite ? (
                        <>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={t("groups.edit")}
                            onClick={() => {
                              setEditing(group);
                              setDialogOpen(true);
                            }}
                          >
                            <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={t("common.delete")}
                            className="hover:text-rose-600"
                            onClick={() => setDeleteTarget(group)}
                          >
                            <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
                          </Button>
                        </>
                      ) : null}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent title={editing ? t("groups.edit") : t("groups.new")}>
          <form
            className="space-y-3"
            onSubmit={handleSubmit((values) => saveMutation.mutate(values))}
            noValidate
          >
            <div>
              <Label htmlFor="group-name">{t("groups.name")}</Label>
              <Input
                id="group-name"
                className="mt-1"
                aria-invalid={Boolean(errors.name)}
                {...register("name")}
              />
              <FieldError>{errors.name?.message}</FieldError>
            </div>
            <div>
              <Label htmlFor="group-description">{t("groups.description")}</Label>
              <Textarea
                id="group-description"
                className="mt-1 min-h-20"
                {...register("description")}
              />
              <FieldError>{errors.description?.message}</FieldError>
            </div>
            <div>
              <Label htmlFor="group-sort">{t("groups.sortOrder")}</Label>
              <Input
                id="group-sort"
                type="number"
                step={1}
                className="mt-1 tabular-nums"
                aria-invalid={Boolean(errors.sort_order)}
                {...register("sort_order")}
              />
              <FieldError>{errors.sort_order?.message}</FieldError>
            </div>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setDialogOpen(false)} disabled={isSubmitting}>
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={isSubmitting || saveMutation.isPending}>
                {saveMutation.isPending ? t("common.saving") : t("common.save")}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null);
        }}
        title={t("groups.deleteTitle")}
        description={t("groups.deleteBody", { name: deleteTarget?.name ?? "" })}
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
