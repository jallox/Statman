import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy } from "lucide-react";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, Skeleton, TableSkeleton } from "@/components/ui/feedback";
import { FieldError, FieldHint, Input, Label, Textarea } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type APIToken, type APITokenCreated } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { zodResolver } from "@/lib/form";
import { useI18n } from "@/lib/i18n";
import { formatDateTime } from "@/lib/utils";

function buildWorkspaceSchema(t: (key: string, values?: Record<string, string | number>) => string) {
  return z.object({
    name: z
      .string()
      .trim()
      .min(1, t("validation.required"))
      .max(200, t("validation.maxLength", { max: 200 })),
    timezone: z.string().trim().min(1, t("validation.required")),
    public_url: z.string().trim().url(t("validation.url")),
    branding: z.string(),
  });
}

type WorkspaceValues = z.infer<ReturnType<typeof buildWorkspaceSchema>>;

function buildPasswordSchema(t: (key: string, values?: Record<string, string | number>) => string) {
  return z.object({
    current_password: z.string().min(1, t("validation.required")),
    new_password: z
      .string()
      .min(8, t("validation.minLength", { min: 8 }))
      .max(128, t("validation.maxLength", { max: 128 })),
    confirm_password: z.string(),
  }).superRefine((values, ctx) => {
    if (values.new_password !== values.confirm_password) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["confirm_password"],
        message: t("settings.passwordMismatch"),
      });
    }
  });
}

type PasswordValues = z.infer<ReturnType<typeof buildPasswordSchema>>;

export function SettingsPage() {
  const { t, localeTag } = useI18n();
  const { hasPermission } = useAuth();
  const canWrite = hasPermission("settings:write");
  const toast = useToast();
  const queryClient = useQueryClient();

  const [tokenDialogOpen, setTokenDialogOpen] = useState(false);
  const [createdToken, setCreatedToken] = useState<APITokenCreated | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<APIToken | null>(null);

  const settingsQuery = useQuery({
    queryKey: ["settings"],
    queryFn: () => api.settings.get(),
  });
  const tokensQuery = useQuery({
    queryKey: ["api-tokens"],
    queryFn: () => api.tokens.list(),
  });

  const workspaceForm = useForm<WorkspaceValues>({
    resolver: zodResolver(buildWorkspaceSchema(t)),
    defaultValues: { name: "", timezone: "UTC", public_url: "", branding: "{}" },
  });

  const passwordForm = useForm<PasswordValues>({
    resolver: zodResolver(buildPasswordSchema(t)),
    defaultValues: { current_password: "", new_password: "", confirm_password: "" },
  });

  const tokenForm = useForm<{ name: string; expires_at: string }>({
    resolver: zodResolver(
      z.object({
        name: z
          .string()
          .trim()
          .min(1, t("validation.required"))
          .max(200, t("validation.maxLength", { max: 200 })),
        expires_at: z
          .string()
          .refine((value) => !value || !Number.isNaN(new Date(value).getTime()), t("settings.invalidDate")),
      }),
    ),
    defaultValues: { name: "", expires_at: "" },
  });

  const resetWorkspaceForm = workspaceForm.reset;
  useEffect(() => {
    const settings = settingsQuery.data;
    if (!settings) return;
    resetWorkspaceForm({
      name: settings.name,
      timezone: settings.timezone,
      public_url: settings.public_url,
      branding: JSON.stringify(settings.branding ?? {}, null, 2),
    });
  }, [settingsQuery.data, resetWorkspaceForm]);

  const settingsMutation = useMutation({
    mutationFn: (values: WorkspaceValues) =>
      api.settings.update({
        name: values.name,
        timezone: values.timezone,
        public_url: values.public_url,
        branding: parseBranding(values.branding),
      }),
    onSuccess: (settings) => {
      toast.success(t("settings.saved"));
      queryClient.setQueryData(["settings"], settings);
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const passwordMutation = useMutation({
    mutationFn: (values: PasswordValues) =>
      api.auth.changePassword({
        current_password: values.current_password,
        new_password: values.new_password,
      }),
    onSuccess: () => {
      toast.success(t("settings.passwordChanged"));
      passwordForm.reset();
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const createTokenMutation = useMutation({
    mutationFn: (values: { name: string; expires_at: string }) =>
      api.tokens.create({
        name: values.name,
        scopes: [],
        expires_at: values.expires_at ? new Date(values.expires_at).toISOString() : null,
      }),
    onSuccess: (token) => {
      setCreatedToken(token);
      queryClient.invalidateQueries({ queryKey: ["api-tokens"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const revokeTokenMutation = useMutation({
    mutationFn: (id: string) => api.tokens.revoke(id),
    onSuccess: () => {
      toast.success(t("settings.revoked"));
      setRevokeTarget(null);
      queryClient.invalidateQueries({ queryKey: ["api-tokens"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const copyToken = async (value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      toast.success(t("settings.copied"));
    } catch {
      toast.error(t("settings.copyFailed"));
    }
  };

  const closeTokenDialog = () => {
    setTokenDialogOpen(false);
    setCreatedToken(null);
    tokenForm.reset();
  };

  if (settingsQuery.isLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-8 w-64" />
        <Card>
          <TableSkeleton label={t("common.loading")} columns={2} rows={4} />
        </Card>
      </div>
    );
  }

  if (settingsQuery.isError) {
    return (
      <div>
        <PageHeader title={t("settings.title")} description={t("settings.subtitle")} />
        <Card className="p-4">
          <ErrorState
            title={t("settings.loadFailed")}
            detail={settingsQuery.error instanceof ApiError ? settingsQuery.error.detail : undefined}
            retryLabel={t("common.retry")}
            onRetry={() => void settingsQuery.refetch()}
          />
        </Card>
      </div>
    );
  }

  const brandingError = workspaceForm.formState.errors.branding;
  const tokens = tokensQuery.data?.items ?? [];

  return (
    <div>
      <PageHeader title={t("settings.title")} description={t("settings.subtitle")} />

      <div className="grid items-start gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("settings.workspace")}</CardTitle>
            <Button
              type="submit"
              form="workspace-form"
              size="sm"
              disabled={!canWrite || settingsMutation.isPending}
            >
              {settingsMutation.isPending ? t("common.saving") : t("common.save")}
            </Button>
          </CardHeader>
          <CardContent>
            <form
              id="workspace-form"
              className="grid gap-x-4 gap-y-3 sm:grid-cols-[140px_minmax(0,1fr)] sm:items-start"
              onSubmit={workspaceForm.handleSubmit((values) => {
                try {
                  parseBranding(values.branding);
                } catch {
                  workspaceForm.setError("branding", {
                    message: t("settings.brandingInvalid"),
                  });
                  workspaceForm.setFocus("branding");
                  return;
                }
                settingsMutation.mutate(values);
              })}
              noValidate
            >
              <Label htmlFor="settings-name" className="mb-0 sm:pt-2">{t("settings.name")}</Label>
              <div>
                <Input
                  id="settings-name"
                  aria-invalid={Boolean(workspaceForm.formState.errors.name)}
                  {...workspaceForm.register("name")}
                />
                <FieldError>{workspaceForm.formState.errors.name?.message}</FieldError>
              </div>

              <Label htmlFor="settings-timezone" className="mb-0 sm:pt-2">{t("settings.timezone")}</Label>
              <div>
                <Input
                  id="settings-timezone"
                  placeholder="Europe/Madrid"
                  {...workspaceForm.register("timezone")}
                />
                <FieldError>{workspaceForm.formState.errors.timezone?.message}</FieldError>
              </div>

              <Label htmlFor="settings-url" className="mb-0 sm:pt-2">{t("settings.publicUrl")}</Label>
              <div>
                <Input
                  id="settings-url"
                  type="url"
                  placeholder="https://status.example.com"
                  aria-invalid={Boolean(workspaceForm.formState.errors.public_url)}
                  {...workspaceForm.register("public_url")}
                />
                <FieldHint>{t("settings.publicUrlHint")}</FieldHint>
                <FieldError>{workspaceForm.formState.errors.public_url?.message}</FieldError>
              </div>

              <Label htmlFor="settings-branding" className="mb-0 sm:pt-2">{t("settings.branding")}</Label>
              <div>
                <Textarea
                  id="settings-branding"
                  className="min-h-32 font-mono text-xs"
                  aria-invalid={Boolean(brandingError)}
                  {...workspaceForm.register("branding")}
                />
                <FieldHint>{t("settings.brandingHint")}</FieldHint>
                <FieldError>{brandingError?.message}</FieldError>
              </div>
            </form>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("settings.changePassword")}</CardTitle>
            <Button
              type="submit"
              form="password-form"
              size="sm"
              disabled={passwordMutation.isPending}
            >
              {passwordMutation.isPending ? t("common.saving") : t("settings.changePassword")}
            </Button>
          </CardHeader>
          <CardContent>
            <form
              id="password-form"
              className="grid gap-x-4 gap-y-3 sm:grid-cols-[140px_minmax(0,1fr)] sm:items-start"
              onSubmit={passwordForm.handleSubmit((values) => passwordMutation.mutate(values))}
              noValidate
            >
              <Label htmlFor="current-password" className="mb-0 sm:pt-2">
                {t("settings.currentPassword")}
              </Label>
              <div>
                <Input
                  id="current-password"
                  type="password"
                  autoComplete="current-password"
                  {...passwordForm.register("current_password")}
                />
                <FieldError>{passwordForm.formState.errors.current_password?.message}</FieldError>
              </div>

              <Label htmlFor="new-password" className="mb-0 sm:pt-2">{t("settings.newPassword")}</Label>
              <div>
                <Input
                  id="new-password"
                  type="password"
                  autoComplete="new-password"
                  {...passwordForm.register("new_password")}
                />
                <FieldError>{passwordForm.formState.errors.new_password?.message}</FieldError>
              </div>

              <Label htmlFor="confirm-password" className="mb-0 sm:pt-2">
                {t("settings.confirmPassword")}
              </Label>
              <div>
                <Input
                  id="confirm-password"
                  type="password"
                  autoComplete="new-password"
                  {...passwordForm.register("confirm_password")}
                />
                <FieldError>{passwordForm.formState.errors.confirm_password?.message}</FieldError>
              </div>
            </form>
          </CardContent>
        </Card>
      </div>

      <Card className="mt-4">
        <CardHeader>
          <div>
            <CardTitle>{t("settings.tokensTitle")}</CardTitle>
            <p className="mt-0.5 text-xs text-slate-500">{t("settings.tokensSubtitle")}</p>
          </div>
          <Button size="sm" variant="secondary" onClick={() => setTokenDialogOpen(true)}>
            {t("settings.createToken")}
          </Button>
        </CardHeader>
        {tokensQuery.isLoading ? (
          <TableSkeleton label={t("common.loading")} columns={5} rows={3} />
        ) : tokensQuery.isError ? (
          <div className="p-4">
            <ErrorState
              title={t("settings.tokenLoadFailed")}
              retryLabel={t("common.retry")}
              onRetry={() => void tokensQuery.refetch()}
            />
          </div>
        ) : tokens.length === 0 ? (
          <EmptyState
            title={t("settings.noTokens")}
            action={
              <Button size="sm" variant="secondary" onClick={() => setTokenDialogOpen(true)}>
                {t("settings.createToken")}
              </Button>
            }
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("settings.tokenName")}</TableHead>
                <TableHead>{t("settings.tokenScopes")}</TableHead>
                <TableHead>{t("settings.tokenLastUsed")}</TableHead>
                <TableHead>{t("settings.tokenExpires")}</TableHead>
                <TableHead className="w-24 text-right">{t("common.actions")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tokens.map((token) => (
                <TableRow key={token.id}>
                  <TableCell>
                    <span className="block font-medium text-slate-900">{token.name}</span>
                    <span className="mt-0.5 block font-mono text-[11px] text-slate-500">{token.prefix}</span>
                  </TableCell>
                  <TableCell className="text-xs text-slate-600">
                    {token.scopes.length > 0 ? token.scopes.join(", ") : t("settings.tokenAllScopes")}
                  </TableCell>
                  <TableCell className={token.last_used_at ? "meta-text" : "text-xs text-slate-500"}>
                    {token.last_used_at ? formatDateTime(token.last_used_at, localeTag) : t("settings.never")}
                  </TableCell>
                  <TableCell className={token.expires_at ? "meta-text" : "text-xs text-slate-500"}>
                    {token.expires_at ? formatDateTime(token.expires_at, localeTag) : t("settings.never")}
                  </TableCell>
                  <TableCell>
                    <div className="flex justify-end">
                      {token.revoked_at ? (
                        <span className="text-xs text-slate-500">{t("settings.revokedBadge")}</span>
                      ) : (
                        <Button
                          variant="ghost"
                          size="sm"
                          className="hover:text-rose-600"
                          onClick={() => setRevokeTarget(token)}
                        >
                          {t("settings.revoke")}
                        </Button>
                      )}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>

      <Dialog
        open={tokenDialogOpen}
        onOpenChange={(open) => {
          if (!open) closeTokenDialog();
        }}
      >
        <DialogContent title={createdToken ? t("settings.tokenCreated") : t("settings.createToken")}>
          {createdToken ? (
            <div className="space-y-3">
              <p className="border-l-2 border-l-amber-500 bg-amber-50 px-3 py-2 text-xs text-amber-800">
                {t("settings.tokenWarning")}
              </p>
              <div className="flex items-center gap-2">
                <code className="min-w-0 flex-1 break-all border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-xs text-slate-800">
                  {createdToken.token}
                </code>
                <Button variant="outline" size="sm" onClick={() => void copyToken(createdToken.token)}>
                  <Copy aria-hidden="true" className="h-3.5 w-3.5" />
                  {t("common.copy")}
                </Button>
              </div>
              <div className="flex justify-end">
                <Button onClick={closeTokenDialog}>{t("common.close")}</Button>
              </div>
            </div>
          ) : (
            <form
              className="space-y-3"
              onSubmit={tokenForm.handleSubmit((values) => createTokenMutation.mutate(values))}
              noValidate
            >
              <div>
                <Label htmlFor="token-name">{t("settings.tokenName")}</Label>
                <Input
                  id="token-name"
                  className="mt-1"
                  aria-invalid={Boolean(tokenForm.formState.errors.name)}
                  {...tokenForm.register("name")}
                />
                <FieldError>{tokenForm.formState.errors.name?.message}</FieldError>
              </div>
              <div>
                <Label htmlFor="token-expires">{t("settings.tokenExpires")}</Label>
                <Input
                  id="token-expires"
                  type="datetime-local"
                  className="mt-1 tabular-nums"
                  {...tokenForm.register("expires_at")}
                />
                <FieldHint>{t("settings.expiresHint")}</FieldHint>
              </div>
              <div className="flex justify-end gap-2">
                <Button variant="outline" onClick={closeTokenDialog}>
                  {t("common.cancel")}
                </Button>
                <Button type="submit" disabled={createTokenMutation.isPending}>
                  {createTokenMutation.isPending ? t("common.creating") : t("common.create")}
                </Button>
              </div>
            </form>
          )}
        </DialogContent>
      </Dialog>

      <Dialog
        open={Boolean(revokeTarget)}
        onOpenChange={(open) => {
          if (!open) setRevokeTarget(null);
        }}
      >
        <DialogContent title={t("settings.revoke")}>
          <p className="text-sm text-slate-600">
            {t("settings.revokeBody", { name: revokeTarget?.name ?? "" })}
          </p>
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="outline" onClick={() => setRevokeTarget(null)}>
              {t("common.cancel")}
            </Button>
            <Button
              variant="danger"
              disabled={revokeTokenMutation.isPending}
              onClick={() => {
                if (revokeTarget) revokeTokenMutation.mutate(revokeTarget.id);
              }}
            >
              {revokeTokenMutation.isPending ? t("common.deleting") : t("settings.revoke")}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function parseBranding(raw: string): Record<string, unknown> {
  const trimmed = raw.trim();
  if (!trimmed) return {};
  const parsed: unknown = JSON.parse(trimmed);
  if (parsed === null || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error("branding must be an object");
  }
  return parsed as Record<string, unknown>;
}
