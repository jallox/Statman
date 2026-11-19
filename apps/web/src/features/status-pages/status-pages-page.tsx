import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, ExternalLink, Pencil, Trash2 } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { Link } from "react-router-dom";
import { z } from "zod";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ConfirmDialog, Dialog, DialogContent } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/ui/feedback";
import { FieldError, FieldHint, Input, Label } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type StatusPage } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { zodResolver } from "@/lib/form";
import { useI18n } from "@/lib/i18n";
import { cn, formatDateTime } from "@/lib/utils";

function buildSchema(t: (key: string, values?: Record<string, string | number>) => string) {
  return z.object({
    name: z
      .string()
      .trim()
      .min(1, t("validation.required"))
      .max(200, t("validation.maxLength", { max: 200 })),
    slug: z
      .string()
      .trim()
      .min(1, t("validation.required"))
      .max(63, t("validation.maxLength", { max: 63 }))
      .regex(/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/, t("validation.pattern")),
    is_public: z.boolean(),
  });
}

type StatusPageValues = z.infer<ReturnType<typeof buildSchema>>;

export function StatusPagesPage() {
  const { t, localeTag } = useI18n();
  const { hasPermission } = useAuth();
  const toast = useToast();
  const queryClient = useQueryClient();
  const canWrite = hasPermission("statuspage:write");

  const [dialogOpen, setDialogOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<StatusPage | null>(null);

  const pagesQuery = useQuery({
    queryKey: ["status-pages"],
    queryFn: () => api.statusPages.list(),
  });

  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<StatusPageValues>({
    resolver: zodResolver(buildSchema(t)),
    defaultValues: { name: "", slug: "", is_public: false },
  });

  const createMutation = useMutation({
    mutationFn: (values: StatusPageValues) => api.statusPages.create(values),
    onSuccess: () => {
      toast.success(t("statusPages.created"));
      setDialogOpen(false);
      reset();
      queryClient.invalidateQueries({ queryKey: ["status-pages"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.statusPages.remove(id),
    onSuccess: () => {
      toast.success(t("statusPages.deleted"));
      setDeleteTarget(null);
      queryClient.invalidateQueries({ queryKey: ["status-pages"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const copyLink = async (page: StatusPage) => {
    const url = `${window.location.origin}/status/${page.slug}`;
    try {
      await navigator.clipboard.writeText(url);
      toast.success(t("common.copied"), url);
    } catch {
      toast.error(t("common.error"), url);
    }
  };

  const openCreateDialog = () => {
    reset({ name: "", slug: "", is_public: false });
    setDialogOpen(true);
  };
  const pages = pagesQuery.data?.items ?? [];

  return (
    <div>
      <PageHeader title={t("statusPages.title")} description={t("statusPages.subtitle")} />

      <Card>
        <div className="panel-header">
          <h2 className="text-xs font-semibold text-slate-700">{t("nav.statusPages")}</h2>
          <div className="flex items-center gap-3">
            {canWrite ? (
              <Button size="sm" variant="secondary" onClick={openCreateDialog}>
                {t("statusPages.new")}
              </Button>
            ) : null}
          </div>
        </div>

        {pagesQuery.isLoading ? (
          <TableSkeleton label={t("common.loading")} columns={5} />
        ) : pagesQuery.isError ? (
          <div className="p-4">
            <ErrorState
              title={t("statusPages.loadFailed")}
              detail={pagesQuery.error instanceof ApiError ? pagesQuery.error.detail : undefined}
              retryLabel={t("common.retry")}
              onRetry={() => void pagesQuery.refetch()}
            />
          </div>
        ) : pages.length === 0 ? (
          <EmptyState
            title={t("statusPages.empty")}
            description={t("statusPages.emptyHint")}
            action={
              canWrite ? (
                <Button size="sm" variant="secondary" onClick={openCreateDialog}>
                  {t("statusPages.new")}
                </Button>
              ) : null
            }
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("statusPages.name")}</TableHead>
                <TableHead>{t("statusPages.slug")}</TableHead>
                <TableHead>{t("common.status")}</TableHead>
                <TableHead>{t("common.updatedAt")}</TableHead>
                <TableHead className="w-32 text-right">{t("common.actions")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {pages.map((page) => (
                <TableRow key={page.id}>
                  <TableCell>
                    <Link
                      to={`/status-pages/${page.id}`}
                      className="font-medium text-slate-900 hover:text-sky-700"
                    >
                      {page.name}
                    </Link>
                  </TableCell>
                  <TableCell className="font-mono text-xs text-slate-600">{page.slug}</TableCell>
                  <TableCell>
                    <span className="inline-flex items-center gap-1.5 text-xs text-slate-600">
                      <span
                        aria-hidden="true"
                        className={cn(
                          "size-1.5 rounded-full",
                          page.is_public ? "bg-emerald-500" : "bg-slate-400",
                        )}
                      />
                      {page.is_public ? t("statusPages.public") : t("statusPages.private")}
                    </span>
                  </TableCell>
                  <TableCell className="meta-text">
                    {formatDateTime(page.updated_at, localeTag)}
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center justify-end gap-1">
                      {page.is_public ? (
                        <a
                          href={`/status/${page.slug}`}
                          target="_blank"
                          rel="noreferrer"
                          className={buttonVariants({ variant: "ghost", size: "icon" })}
                          aria-label={t("statusPages.viewPublic")}
                        >
                          <ExternalLink aria-hidden="true" className="h-3.5 w-3.5" />
                        </a>
                      ) : null}
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={t("statusPages.copyLink")}
                        onClick={() => void copyLink(page)}
                      >
                        <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                      </Button>
                      {canWrite ? (
                        <Link
                          to={`/status-pages/${page.id}`}
                          className={buttonVariants({ variant: "ghost", size: "icon" })}
                          aria-label={t("statusPages.openEditor")}
                        >
                          <Pencil aria-hidden="true" className="h-3.5 w-3.5" />
                        </Link>
                      ) : null}
                      {canWrite ? (
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={t("common.delete")}
                          className="hover:text-rose-600"
                          onClick={() => setDeleteTarget(page)}
                        >
                          <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
                        </Button>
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
        <DialogContent title={t("statusPages.new")}>
          <form
            className="space-y-3"
            onSubmit={handleSubmit((values) => createMutation.mutate(values))}
            noValidate
          >
            <div>
              <Label htmlFor="status-page-name">{t("statusPages.name")}</Label>
              <Input
                id="status-page-name"
                className="mt-1"
                aria-invalid={Boolean(errors.name)}
                {...register("name")}
              />
              <FieldError>{errors.name?.message}</FieldError>
            </div>
            <div>
              <Label htmlFor="status-page-slug">{t("statusPages.slug")}</Label>
              <Input
                id="status-page-slug"
                className="mt-1 font-mono"
                aria-invalid={Boolean(errors.slug)}
                {...register("slug")}
              />
              <FieldHint>{t("statusPages.slugHint")}</FieldHint>
              <FieldError>{errors.slug?.message}</FieldError>
            </div>
            <label className="flex items-center gap-2 text-sm font-medium text-slate-700">
              <input type="checkbox" className="size-4 accent-sky-600" {...register("is_public")} />
              {t("statusPages.isPublic")}
            </label>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setDialogOpen(false)}>
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={createMutation.isPending}>
                {createMutation.isPending ? t("common.creating") : t("common.create")}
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
        title={t("statusPages.deleteTitle")}
        description={t("statusPages.deleteBody", { name: deleteTarget?.name ?? "" })}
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
