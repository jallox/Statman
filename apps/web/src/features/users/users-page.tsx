import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Pencil, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ConfirmDialog, Dialog, DialogContent } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/ui/feedback";
import { FieldError, FieldHint, Input, Label, Select } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type User } from "@/lib/api";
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
    email: z.string().trim().min(1, t("validation.required")).email(t("validation.email")),
    role_id: z.string().min(1, t("validation.required")),
    is_active: z.boolean(),
    password: z.union([
      z.literal(""),
      z
        .string()
        .min(8, t("validation.minLength", { min: 8 }))
        .max(128, t("validation.maxLength", { max: 128 })),
    ]),
  });
}

type UserValues = z.infer<ReturnType<typeof buildSchema>>;

export function UsersPage() {
  const { t, localeTag } = useI18n();
  const { hasPermission } = useAuth();
  const toast = useToast();
  const queryClient = useQueryClient();
  const canWrite = hasPermission("user:write");

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<User | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<User | null>(null);

  const usersQuery = useQuery({
    queryKey: ["users"],
    queryFn: () => api.users.list({ limit: 100 }),
  });
  const rolesQuery = useQuery({
    queryKey: ["roles"],
    queryFn: () => api.roles.list(),
  });

  const {
    register,
    handleSubmit,
    reset,
    setError,
    setFocus,
    formState: { errors },
  } = useForm<UserValues>({
    resolver: zodResolver(buildSchema(t)),
    defaultValues: { name: "", email: "", role_id: "", is_active: true, password: "" },
  });

  useEffect(() => {
    if (!dialogOpen) return;
    reset({
      name: editing?.name ?? "",
      email: editing?.email ?? "",
      role_id: editing?.role_id ?? rolesQuery.data?.items[0]?.id ?? "",
      is_active: editing?.is_active ?? true,
      password: "",
    });
  }, [dialogOpen, editing, reset, rolesQuery.data]);

  const saveMutation = useMutation({
    mutationFn: (values: UserValues) =>
      editing
        ? api.users.update(editing.id, {
            name: values.name,
            email: values.email,
            role_id: values.role_id,
            is_active: values.is_active,
            ...(values.password ? { password: values.password } : {}),
          })
        : api.users.create({
            name: values.name,
            email: values.email,
            role_id: values.role_id,
            is_active: values.is_active,
            password: values.password,
          }),
    onSuccess: () => {
      toast.success(editing ? t("users.updated") : t("users.created"));
      setDialogOpen(false);
      setEditing(null);
      queryClient.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.users.remove(id),
    onSuccess: () => {
      toast.success(t("users.deleted"));
      setDeleteTarget(null);
      queryClient.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const openCreateDialog = () => {
    setEditing(null);
    setDialogOpen(true);
  };
  const roles = rolesQuery.data?.items ?? [];
  const rolesById = new Map(roles.map((role) => [role.id, role.name]));
  const users = usersQuery.data?.items ?? [];

  return (
    <div>
      <PageHeader title={t("users.title")} description={t("users.subtitle")} />

      <Card>
        <div className="panel-header">
          <h2 className="text-xs font-semibold text-slate-700">{t("nav.users")}</h2>
          <div className="flex items-center gap-3">
            {canWrite ? (
              <Button size="sm" variant="secondary" onClick={openCreateDialog}>
                {t("users.new")}
              </Button>
            ) : null}
          </div>
        </div>

        {usersQuery.isLoading ? (
          <TableSkeleton label={t("common.loading")} columns={6} />
        ) : usersQuery.isError ? (
          <div className="p-4">
            <ErrorState
              title={t("users.loadFailed")}
              detail={usersQuery.error instanceof ApiError ? usersQuery.error.detail : undefined}
              retryLabel={t("common.retry")}
              onRetry={() => void usersQuery.refetch()}
            />
          </div>
        ) : users.length === 0 ? (
          <EmptyState
            title={t("users.empty")}
            description={t("users.emptyHint")}
            action={
              canWrite ? (
                <Button size="sm" variant="secondary" onClick={openCreateDialog}>
                  {t("users.new")}
                </Button>
              ) : null
            }
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("users.name")}</TableHead>
                <TableHead>{t("users.email")}</TableHead>
                <TableHead>{t("users.role")}</TableHead>
                <TableHead>{t("users.status")}</TableHead>
                <TableHead>{t("users.lastLogin")}</TableHead>
                <TableHead className="w-20 text-right">{t("common.actions")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {users.map((user) => (
                <TableRow key={user.id}>
                  <TableCell className="font-medium text-slate-900">{user.name}</TableCell>
                  <TableCell className="text-slate-600">{user.email}</TableCell>
                  <TableCell className="text-slate-600">{rolesById.get(user.role_id) ?? user.role_id}</TableCell>
                  <TableCell>
                    <span className="inline-flex items-center gap-1.5 text-xs text-slate-600">
                      <span
                        aria-hidden="true"
                        className={cn(
                          "size-1.5 rounded-full",
                          user.is_active ? "bg-emerald-500" : "bg-slate-400",
                        )}
                      />
                      {user.is_active ? t("users.active") : t("users.inactive")}
                    </span>
                  </TableCell>
                  <TableCell className="meta-text">
                    {formatDateTime(user.last_login_at, localeTag)}
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center justify-end gap-1">
                      {canWrite ? (
                        <>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={t("common.edit")}
                            onClick={() => {
                              setEditing(user);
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
                            onClick={() => setDeleteTarget(user)}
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
        <DialogContent title={editing ? t("common.edit") : t("users.new")}>
          <form
            className="space-y-3"
            onSubmit={handleSubmit((values) => {
              if (!editing && !values.password) {
                setError("password", { message: t("validation.required") });
                setFocus("password");
                return;
              }
              saveMutation.mutate(values);
            })}
            noValidate
          >
            <div>
              <Label htmlFor="user-name">{t("users.name")}</Label>
              <Input
                id="user-name"
                className="mt-1"
                aria-invalid={Boolean(errors.name)}
                {...register("name")}
              />
              <FieldError>{errors.name?.message}</FieldError>
            </div>
            <div>
              <Label htmlFor="user-email">{t("users.email")}</Label>
              <Input
                id="user-email"
                type="email"
                className="mt-1"
                autoComplete="email"
                spellCheck={false}
                aria-invalid={Boolean(errors.email)}
                {...register("email")}
              />
              <FieldError>{errors.email?.message}</FieldError>
            </div>
            <div>
              <Label htmlFor="user-role">{t("users.role")}</Label>
              <Select
                id="user-role"
                className="mt-1"
                aria-invalid={Boolean(errors.role_id || rolesQuery.isError)}
                {...register("role_id")}
              >
                <option value="">—</option>
                {roles.map((role) => (
                  <option key={role.id} value={role.id}>
                    {role.name}
                  </option>
                ))}
              </Select>
              <FieldError>
                {rolesQuery.isError
                  ? t("users.rolesLoadFailed")
                  : errors.role_id?.message}
              </FieldError>
            </div>
            <div>
              <Label htmlFor="user-password">{t("users.password")}</Label>
              <Input
                id="user-password"
                type="password"
                className="mt-1"
                autoComplete="new-password"
                aria-invalid={Boolean(errors.password)}
                {...register("password")}
              />
              <FieldHint>
                {editing ? t("common.optional") : t("users.passwordHint")}
              </FieldHint>
              <FieldError>{errors.password?.message}</FieldError>
            </div>
            <label className="flex items-center gap-2 text-sm font-medium text-slate-700">
              <input type="checkbox" className="size-4 accent-sky-600" {...register("is_active")} />
              {t("users.active")}
            </label>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setDialogOpen(false)}>
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={saveMutation.isPending}>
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
        title={t("users.deleteTitle")}
        description={t("users.deleteBody", { name: deleteTarget?.name ?? "" })}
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
