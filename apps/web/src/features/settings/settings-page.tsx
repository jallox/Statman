import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, KeyRound, Plus, ShieldOff } from "lucide-react";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { ErrorState, PageHeader, Skeleton } from "@/components/ui/feedback";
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
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }

  if (settingsQuery.isError) {
    return (
      <ErrorState
        title={t("settings.loadFailed")}
        detail={settingsQuery.error instanceof ApiError ? settingsQuery.error.detail : undefined}
        retryLabel={t("common.retry")}
        onRetry={() => void settingsQuery.refetch()}
      />
    );
  }

  const brandingError = workspaceForm.formState.errors.branding;
  const tokens = tokensQuery.data?.items ?? [];

  return (
    <div>
      <PageHeader title={t("settings.title")} description={t("settings.subtitle")} />

      <div className="grid gap-6 xl:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("settings.workspace")}</CardTitle>
          </CardHeader>
          <CardContent>
            <form
              className="space-y-4"
              onSubmit={workspaceForm.handleSubmit((values) => {
                try {
                  parseBranding(values.branding);
                } catch {
                  workspaceForm.setError("branding", {
                    message: t("settings.brandingInvalid"),
                  });
                  return;
                }
                settingsMutation.mutate(values);
              })}
              noValidate
            >
              <div>
                <Label htmlFor="settings-name">{t("settings.name")}</Label>
                <Input
                  id="settings-name"
                  className="mt-1"
                  aria-invalid={Boolean(workspaceForm.formState.errors.name)}
                  {...workspaceForm.register("name")}
                />
                <FieldError>{workspaceForm.formState.errors.name?.message}</FieldError>
              </div>
              <div>
                <Label htmlFor="settings-timezone">{t("settings.timezone")}</Label>
                <Input
                  id="settings-timezone"
                  className="mt-1"
                  placeholder="Europe/Madrid"
                  {...workspaceForm.register("timezone")}
                />
                <FieldError>{workspaceForm.formState.errors.timezone?.message}</FieldError>
              </div>
              <div>
                <Label htmlFor="settings-url">{t("settings.publicUrl")}</Label>
                <Input
                  id="settings-url"
                  type="url"
                  className="mt-1"
                  placeholder="https://status.example.com"
                  aria-invalid={Boolean(workspaceForm.formState.errors.public_url)}
                  {...workspaceForm.register("public_url")}
                />
                <FieldHint>{t("settings.publicUrlHint")}</FieldHint>
                <FieldError>{workspaceForm.formState.errors.public_url?.message}</FieldError>
              </div>
              <div>
                <Label htmlFor="settings-branding">{t("settings.branding")}</Label>
                <Textarea
                  id="settings-branding"
                  className="mt-1 min-h-32 font-mono text-xs"
                  aria-invalid={Boolean(brandingError)}
                  {...workspaceForm.register("branding")}
                />
                <FieldHint>{t("settings.brandingHint")}</FieldHint>
                <FieldError>{brandingError?.message}</FieldError>
              </div>
              <div className="flex justify-end">
                <Button type="submit" disabled={!canWrite || settingsMutation.isPending}>
                  {settingsMutation.isPending ? t("common.saving") : t("common.save")}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("settings.changePassword")}</CardTitle>
          </CardHeader>
          <CardContent>
            <form
              className="space-y-4"
              onSubmit={passwordForm.handleSubmit((values) => passwordMutation.mutate(values))}
              noValidate
            >
              <div>
                <Label htmlFor="current-password">{t("settings.currentPassword")}</Label>
                <Input
                  id="current-password"
                  type="password"
                  autoComplete="current-password"
                  className="mt-1"
                  {...passwordForm.register("current_password")}
                />
                <FieldError>{passwordForm.formState.errors.current_password?.message}</FieldError>
              </div>
              <div>
                <Label htmlFor="new-password">{t("settings.newPassword")}</Label>
                <Input
                  id="new-password"
                  type="password"
                  autoComplete="new-password"
                  className="mt-1"
                  {...passwordForm.register("new_password")}
                />
                <FieldError>{passwordForm.formState.errors.new_password?.message}</FieldError>
              </div>
              <div>
                <Label htmlFor="confirm-password">{t("settings.confirmPassword")}</Label>
                <Input
                  id="confirm-password"
                  type="password"
                  autoComplete="new-password"
                  className="mt-1"
                  {...passwordForm.register("confirm_password")}
                />
                <FieldError>{passwordForm.formState.errors.confirm_password?.message}</FieldError>
              </div>
              <div className="flex justify-end">
                <Button type="submit" disabled={passwordMutation.isPending}>
                  {passwordMutation.isPending ? t("common.saving") : t("settings.changePassword")}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      </div>

      <Card className="mt-6">
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <CardTitle>{t("settings.tokensTitle")}</CardTitle>
              <p className="mt-1 text-xs text-slate-500">{t("settings.tokensSubtitle")}</p>
            </div>
            <Button variant="outline" onClick={() => setTokenDialogOpen(true)}>
              <Plus aria-hidden="true" className="h-4 w-4" />
              {t("settings.createToken")}
            </Button>
          </div>
        </CardHeader>
        {tokensQuery.isLoading ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
          </div>
        ) : tokensQuery.isError ? (
          <div className="p-4">
            <ErrorState
              title={t("settings.tokenLoadFailed")}
              retryLabel={t("common.retry")}
              onRetry={() => void tokensQuery.refetch()}
            />
          </div>
        ) : tokens.length === 0 ? (
          <p className="p-6 text-sm text-slate-500">{t("settings.noTokens")}</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("settings.tokenName")}</TableHead>
                <TableHead>{t("settings.tokenScopes")}</TableHead>
                <TableHead>{t("settings.tokenLastUsed")}</TableHead>
                <TableHead>{t("settings.tokenExpires")}</TableHead>
                <TableHead className="text-right">{t("common.actions")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tokens.map((token) => (
                <TableRow key={token.id}>
                  <TableCell>
                    <p className="font-medium text-slate-900">{token.name}</p>
                    <p className="font-mono text-xs text-slate-500">{token.prefix}…</p>
                  </TableCell>
                  <TableCell className="text-xs text-slate-600">
                    {token.scopes.length > 0 ? token.scopes.join(", ") : t("settings.tokenAllScopes")}
                  </TableCell>
                  <TableCell className="text-xs text-slate-500">
                    {token.last_used_at ? formatDateTime(token.last_used_at, localeTag) : t("settings.never")}
                  </TableCell>
                  <TableCell className="text-xs text-slate-500">
                    {token.expires_at ? formatDateTime(token.expires_at, localeTag) : t("settings.never")}
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center justify-end gap-2">
                      {token.revoked_at ? (
                        <Badge variant="outline">{t("settings.revokedBadge")}</Badge>
                      ) : (
                        <Button variant="ghost" size="sm" onClick={() => setRevokeTarget(token)}>
                          <ShieldOff aria-hidden="true" className="h-4 w-4 text-rose-600" />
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
            <div className="space-y-4">
              <p className="rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
                {t("settings.tokenWarning")}
              </p>
              <div className="flex items-center gap-2">
                <code className="min-w-0 flex-1 break-all rounded-md bg-slate-900 px-3 py-2 font-mono text-xs text-slate-100">
                  {createdToken.token}
                </code>
                <Button variant="outline" size="sm" onClick={() => void copyToken(createdToken.token)}>
                  <Copy aria-hidden="true" className="h-4 w-4" />
                  {t("common.copy")}
                </Button>
              </div>
              <div className="flex justify-end">
                <Button onClick={closeTokenDialog}>{t("common.close")}</Button>
              </div>
            </div>
          ) : (
            <form
              className="space-y-4"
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
                  className="mt-1"
                  {...tokenForm.register("expires_at")}
                />
                <FieldHint>{t("settings.expiresHint")}</FieldHint>
              </div>
              <div className="flex justify-end gap-2">
                <Button variant="outline" onClick={closeTokenDialog}>
                  {t("common.cancel")}
                </Button>
                <Button type="submit" disabled={createTokenMutation.isPending}>
                  <KeyRound aria-hidden="true" className="h-4 w-4" />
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
