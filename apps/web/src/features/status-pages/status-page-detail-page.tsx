import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { useForm } from "react-hook-form";
import { Link, useParams } from "react-router-dom";
import { z } from "zod";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ConfirmDialog, Dialog, DialogContent } from "@/components/ui/dialog";
import { EmptyState, ErrorState, PageHeader, Skeleton, TableSkeleton } from "@/components/ui/feedback";
import { FieldError, FieldHint, Input, Label, Select, Textarea } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type StatusPage, type StatusPageComponent } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { zodResolver } from "@/lib/form";
import { useI18n } from "@/lib/i18n";
import { formatDateTime } from "@/lib/utils";

function buildPageSchema(t: (key: string, values?: Record<string, string | number>) => string) {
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
    config_title: z.string(),
    config_description: z.string(),
    logo_url: z.string(),
    primary_color: z.string().regex(/^#[0-9a-fA-F]{6}$/, t("validation.pattern")),
    show_uptime: z.boolean(),
    uptime_days: z.coerce
      .number({ invalid_type_error: t("validation.integer") })
      .int(t("validation.integer"))
      .min(1, t("validation.min", { min: 1 }))
      .max(365, t("validation.max", { max: 365 })),
    default_monitor_id: z.string(),
  });
}

type PageValues = z.infer<ReturnType<typeof buildPageSchema>>;

function buildComponentSchema(t: (key: string, values?: Record<string, string | number>) => string) {
  return z.object({
    name: z
      .string()
      .trim()
      .min(1, t("validation.required"))
      .max(200, t("validation.maxLength", { max: 200 })),
    description: z.string().max(2000, t("validation.maxLength", { max: 2000 })),
    monitor_id: z.string(),
    monitor_group_id: z.string(),
    sort_order: z.coerce.number({ invalid_type_error: t("validation.integer") }).int(),
    show_uptime: z.boolean(),
    default_open: z.enum(["open", "closed"]),
  });
}

type ComponentValues = z.infer<ReturnType<typeof buildComponentSchema>>;

export function StatusPageDetailPage() {
  const { id = "" } = useParams<{ id: string }>();
  const { t, localeTag } = useI18n();
  const { hasPermission } = useAuth();
  const toast = useToast();
  const queryClient = useQueryClient();
  const canWrite = hasPermission("statuspage:write");

  const [componentOpen, setComponentOpen] = useState(false);
  const [deleteComponent, setDeleteComponent] = useState<StatusPageComponent | null>(null);

  const pageQuery = useQuery({
    queryKey: ["status-pages", id],
    queryFn: () => api.statusPages.get(id),
    enabled: Boolean(id),
  });
  const componentsQuery = useQuery({
    queryKey: ["status-pages", id, "components"],
    queryFn: () => api.statusPages.components(id),
    enabled: Boolean(id),
  });
  const monitorsQuery = useQuery({
    queryKey: ["monitors", "options"],
    queryFn: () => api.monitors.list({ limit: 200 }),
  });
  const groupsQuery = useQuery({
    queryKey: ["monitor-groups"],
    queryFn: () => api.groups.list(),
  });
  const settingsQuery = useQuery({
    queryKey: ["settings"],
    queryFn: () => api.settings.get(),
  });

  const brandingMutation = useMutation({
    mutationFn: (branding: Record<string, unknown>) => api.settings.update({ branding }),
    onSuccess: (settings) => {
      queryClient.setQueryData(["settings"], settings);
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const pageSchema = useMemo(() => buildPageSchema(t), [t]);
  const componentSchema = useMemo(() => buildComponentSchema(t), [t]);

  const pageForm = useForm<PageValues>({
    resolver: zodResolver(pageSchema),
    defaultValues: {
      name: "",
      slug: "",
      is_public: false,
      config_title: "",
      config_description: "",
      logo_url: "",
      primary_color: "#2563eb",
      show_uptime: true,
      uptime_days: 90,
      default_monitor_id: "",
    },
  });

  const componentForm = useForm<ComponentValues>({
    resolver: zodResolver(componentSchema),
    defaultValues: {
      name: "",
      description: "",
      monitor_id: "",
      monitor_group_id: "",
      sort_order: 0,
      show_uptime: true,
      default_open: "open",
    },
  });

  const resetPageForm = pageForm.reset;
  useEffect(() => {
    const page = pageQuery.data;
    if (!page) return;
    resetPageForm(toFormValues(page, settingsQuery.data?.branding));
  }, [pageQuery.data, settingsQuery.data, resetPageForm]);

  const saveMutation = useMutation({
    mutationFn: async (values: PageValues) => {
      const updated = await api.statusPages.update(id, {
        name: values.name,
        slug: values.slug,
        is_public: values.is_public,
        config: {
          title: values.config_title,
          description: values.config_description,
          logo_url: values.logo_url,
          primary_color: values.primary_color,
          show_uptime: values.show_uptime,
          uptime_days: values.uptime_days,
        },
      });
      const current = settingsQuery.data ?? (await api.settings.get());
      const previous = brandingDefaultMonitor(current.branding, updated.slug);
      if (values.default_monitor_id !== previous) {
        const branding = withBrandingDefaultMonitor(current.branding, updated.slug, values.default_monitor_id);
        const settings = await api.settings.update({ branding });
        queryClient.setQueryData(["settings"], settings);
      }
      return updated;
    },
    onSuccess: (page) => {
      toast.success(t("statusPages.saved"));
      queryClient.setQueryData(["status-pages", id], page);
      queryClient.invalidateQueries({ queryKey: ["status-pages"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const createComponentMutation = useMutation({
    mutationFn: async (values: ComponentValues) => {
      const component = await api.statusPages.createComponent(id, {
        name: values.name,
        description: values.description,
        monitor_id: values.monitor_id || null,
        monitor_group_id: values.monitor_group_id || null,
        sort_order: values.sort_order,
        show_uptime: values.show_uptime,
      });
      if (values.monitor_group_id) {
        const current = settingsQuery.data ?? (await api.settings.get());
        const branding = withBrandingGroupDefault(current.branding, component.id, values.default_open);
        const settings = await api.settings.update({ branding });
        queryClient.setQueryData(["settings"], settings);
      }
      return component;
    },
    onSuccess: () => {
      toast.success(t("statusPages.componentCreated"));
      setComponentOpen(false);
      componentForm.reset();
      queryClient.invalidateQueries({ queryKey: ["status-pages", id, "components"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  const deleteComponentMutation = useMutation({
    mutationFn: (componentId: string) => api.statusPages.removeComponent(id, componentId),
    onSuccess: () => {
      toast.success(t("statusPages.componentDeleted"));
      setDeleteComponent(null);
      queryClient.invalidateQueries({ queryKey: ["status-pages", id, "components"] });
    },
    onError: (error) => {
      toast.error(error instanceof ApiError ? error.title : t("common.error"), error instanceof ApiError ? error.detail : undefined);
    },
  });

  if (pageQuery.isLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-8 w-64" />
        <Card>
          <TableSkeleton label={t("common.loading")} columns={4} />
        </Card>
      </div>
    );
  }

  if (pageQuery.isError) {
    return (
      <Card className="p-4">
        <ErrorState
          title={t("statusPages.loadFailedDetail")}
          detail={pageQuery.error instanceof ApiError ? pageQuery.error.detail : undefined}
          retryLabel={t("common.retry")}
          onRetry={() => void pageQuery.refetch()}
        />
      </Card>
    );
  }

  const page = pageQuery.data;
  if (!page) return null;

  const componentErrors = componentForm.formState.errors;
  const selectedGroupID = componentForm.watch("monitor_group_id");
  const monitorNames = new Map((monitorsQuery.data?.items ?? []).map((monitor) => [monitor.id, monitor.name]));
  const groupNames = new Map((groupsQuery.data?.items ?? []).map((group) => [group.id, group.name]));
  const components = componentsQuery.data?.items ?? [];
  const monitors = monitorsQuery.data?.items ?? [];
  const eligibleMonitorIDs = new Set<string>();
  for (const component of components) {
    if (component.monitor_id) eligibleMonitorIDs.add(component.monitor_id);
    if (component.monitor_group_id) {
      for (const monitor of monitors) {
        if (monitor.group_id === component.monitor_group_id) eligibleMonitorIDs.add(monitor.id);
      }
    }
  }
  const eligibleMonitors = monitors.filter((monitor) => eligibleMonitorIDs.has(monitor.id));
  const branding = settingsQuery.data?.branding ?? {};
  const openComponentDialog = () => {
    componentForm.reset();
    setComponentOpen(true);
  };

  return (
    <div>
      <PageHeader
        title={page.name}
        description={`/${page.slug}`}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link to="/status-pages" className={buttonVariants({ variant: "secondary", size: "sm" })}>
              {t("common.back")}
            </Link>
            <a
              href={`/status/${page.slug}`}
              target="_blank"
              rel="noreferrer"
              className={buttonVariants({ variant: "secondary", size: "sm" })}
            >
              {t("statusPages.viewPublic")}
            </a>
            {canWrite ? (
              <Button
                type="submit"
                form="status-page-form"
                size="sm"
                disabled={saveMutation.isPending}
              >
                {saveMutation.isPending ? t("common.saving") : t("common.save")}
              </Button>
            ) : null}
          </div>
        }
      />

      <form
        id="status-page-form"
        className="grid items-start gap-4 lg:grid-cols-2"
        onSubmit={pageForm.handleSubmit((values) => saveMutation.mutate(values))}
        noValidate
      >
        <div className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>{t("statusPages.editTitle")}</CardTitle>
              <span className="meta-text">
                {t("common.updatedAt")}: {formatDateTime(page.updated_at, localeTag)}
              </span>
            </CardHeader>
            <CardContent>
              <div className="grid gap-x-4 gap-y-3 sm:grid-cols-2">
                <div>
                  <Label htmlFor="page-name">{t("statusPages.name")}</Label>
                  <Input
                    id="page-name"
                    className="mt-1"
                    aria-invalid={Boolean(pageForm.formState.errors.name)}
                    {...pageForm.register("name")}
                  />
                  <FieldError>{pageForm.formState.errors.name?.message}</FieldError>
                </div>
                <div>
                  <Label htmlFor="page-slug">{t("statusPages.slug")}</Label>
                  <Input
                    id="page-slug"
                    className="mt-1 font-mono"
                    aria-invalid={Boolean(pageForm.formState.errors.slug)}
                    {...pageForm.register("slug")}
                  />
                  <FieldHint>{t("statusPages.slugHint")}</FieldHint>
                  <FieldError>{pageForm.formState.errors.slug?.message}</FieldError>
                </div>
              </div>

              <label className="mt-3 flex items-center gap-2 text-sm font-medium text-slate-700">
                <input
                  type="checkbox"
                  className="size-4 accent-sky-600"
                  {...pageForm.register("is_public")}
                />
                {t("statusPages.isPublic")}
              </label>

              <div className="mt-4 border-t border-slate-200 pt-4">
                <Label htmlFor="page-default-monitor">{t("statusPages.defaultMonitor")}</Label>
                <Select
                  id="page-default-monitor"
                  className="mt-1"
                  disabled={!canWrite}
                  {...pageForm.register("default_monitor_id")}
                >
                  <option value="">{t("statusPages.noDefaultMonitor")}</option>
                  {eligibleMonitors.map((monitor) => (
                    <option key={monitor.id} value={monitor.id}>
                      {monitor.name}
                    </option>
                  ))}
                </Select>
                <FieldHint>{t("statusPages.defaultMonitorHint")}</FieldHint>
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>{t("statusPages.branding")}</CardTitle>
            </CardHeader>
            <CardContent>
              <div className="grid gap-x-4 gap-y-3 sm:grid-cols-2">
                <div>
                  <Label htmlFor="page-config-title">{t("statusPages.configTitle")}</Label>
                  <Input
                    id="page-config-title"
                    className="mt-1"
                    {...pageForm.register("config_title")}
                  />
                </div>
                <div>
                  <Label htmlFor="page-logo">{t("statusPages.logoUrl")}</Label>
                  <Input id="page-logo" className="mt-1" {...pageForm.register("logo_url")} />
                </div>
                <div className="sm:col-span-2">
                  <Label htmlFor="page-config-description">
                    {t("statusPages.configDescription")}
                  </Label>
                  <Textarea
                    id="page-config-description"
                    className="mt-1 min-h-20"
                    {...pageForm.register("config_description")}
                  />
                </div>
                <div>
                  <Label htmlFor="page-color">{t("statusPages.primaryColor")}</Label>
                  <input
                    id="page-color"
                    type="color"
                    className="mt-1 h-9 w-full border border-slate-300 bg-white p-1"
                    {...pageForm.register("primary_color")}
                  />
                  <FieldError>{pageForm.formState.errors.primary_color?.message}</FieldError>
                </div>
                <div>
                  <Label htmlFor="page-days">{t("statusPages.uptimeDays")}</Label>
                  <Input
                    id="page-days"
                    type="number"
                    min={1}
                    max={365}
                    className="mt-1 tabular-nums"
                    {...pageForm.register("uptime_days")}
                  />
                  <FieldError>{pageForm.formState.errors.uptime_days?.message}</FieldError>
                </div>
                <label className="flex items-center gap-2 text-sm font-medium text-slate-700 sm:col-span-2">
                  <input
                    type="checkbox"
                    className="size-4 accent-sky-600"
                    {...pageForm.register("show_uptime")}
                  />
                  {t("statusPages.showUptime")}
                </label>
              </div>
            </CardContent>
          </Card>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>{t("statusPages.components")}</CardTitle>
            {canWrite ? (
              <Button size="sm" variant="secondary" onClick={openComponentDialog}>
                {t("statusPages.newComponent")}
              </Button>
            ) : null}
          </CardHeader>
          {componentsQuery.isLoading ? (
            <TableSkeleton label={t("common.loading")} columns={5} />
          ) : componentsQuery.isError ? (
            <div className="p-4">
              <ErrorState
                title={t("statusPages.componentsLoadFailed")}
                retryLabel={t("common.retry")}
                onRetry={() => void componentsQuery.refetch()}
              />
            </div>
          ) : components.length === 0 ? (
            <EmptyState
              title={t("statusPages.noComponents")}
              action={
                canWrite ? (
                  <Button size="sm" variant="secondary" onClick={openComponentDialog}>
                    {t("statusPages.newComponent")}
                  </Button>
                ) : null
              }
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("statusPages.componentName")}</TableHead>
                  <TableHead>{t("statusPages.componentSource")}</TableHead>
                  <TableHead>{t("statusPages.showUptimeShort")}</TableHead>
                  <TableHead>{t("statusPages.groupDefault")}</TableHead>
                  <TableHead className="w-10">
                    <span className="sr-only">{t("common.actions")}</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {components.map((component) => (
                  <TableRow key={component.id}>
                    <TableCell className="font-medium text-slate-900">{component.name}</TableCell>
                    <TableCell className="text-xs text-slate-600">
                      {component.monitor_id
                        ? (monitorNames.get(component.monitor_id) ?? component.monitor_id)
                        : component.monitor_group_id
                          ? (groupNames.get(component.monitor_group_id) ?? component.monitor_group_id)
                          : "—"}
                    </TableCell>
                    <TableCell className="text-xs text-slate-600">
                      {t(component.show_uptime ? "common.yes" : "common.no")}
                    </TableCell>
                    <TableCell>
                      {component.monitor_group_id ? (
                        <Select
                          aria-label={t("statusPages.groupDefault")}
                          className="h-7 w-20 px-2 text-xs"
                          disabled={!canWrite || brandingMutation.isPending}
                          value={brandingGroupDefault(branding, component.id)}
                          onChange={(event) =>
                            brandingMutation.mutate(
                              withBrandingGroupDefault(
                                branding,
                                component.id,
                                event.target.value as "open" | "closed",
                              ),
                            )
                          }
                        >
                          <option value="open">{t("statusPages.groupOpen")}</option>
                          <option value="closed">{t("statusPages.groupClosed")}</option>
                        </Select>
                      ) : (
                        <span className="text-xs text-slate-400">—</span>
                      )}
                    </TableCell>
                    <TableCell>
                      {canWrite ? (
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={t("common.delete")}
                          className="hover:text-rose-600"
                          onClick={() => setDeleteComponent(component)}
                        >
                          <Trash2 aria-hidden="true" className="h-3.5 w-3.5" />
                        </Button>
                      ) : null}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Card>
      </form>

      <Dialog open={componentOpen} onOpenChange={setComponentOpen}>
        <DialogContent title={t("statusPages.newComponent")}>
          <form
            className="space-y-3"
            onSubmit={componentForm.handleSubmit((values) =>
              createComponentMutation.mutate(values),
            )}
            noValidate
          >
            <div>
              <Label htmlFor="component-name">{t("statusPages.componentName")}</Label>
              <Input
                id="component-name"
                className="mt-1"
                aria-invalid={Boolean(componentErrors.name)}
                {...componentForm.register("name")}
              />
              <FieldError>{componentErrors.name?.message}</FieldError>
            </div>
            <div>
              <Label htmlFor="component-description">
                {t("statusPages.componentDescription")}
              </Label>
              <Textarea
                id="component-description"
                className="mt-1 min-h-16"
                {...componentForm.register("description")}
              />
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <Label htmlFor="component-monitor">{t("statusPages.componentMonitor")}</Label>
                <Select id="component-monitor" className="mt-1" {...componentForm.register("monitor_id")}>
                  <option value="">{t("common.none")}</option>
                  {(monitorsQuery.data?.items ?? []).map((monitor) => (
                    <option key={monitor.id} value={monitor.id}>
                      {monitor.name}
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label htmlFor="component-group">{t("statusPages.componentGroup")}</Label>
                <Select
                  id="component-group"
                  className="mt-1"
                  {...componentForm.register("monitor_group_id")}
                >
                  <option value="">{t("common.none")}</option>
                  {(groupsQuery.data?.items ?? []).map((group) => (
                    <option key={group.id} value={group.id}>
                      {group.name}
                    </option>
                  ))}
                </Select>
              </div>
            </div>
            {selectedGroupID ? (
              <div>
                <Label htmlFor="component-default-open">{t("statusPages.groupDefault")}</Label>
                <Select
                  id="component-default-open"
                  className="mt-1"
                  {...componentForm.register("default_open")}
                >
                  <option value="open">{t("statusPages.groupOpen")}</option>
                  <option value="closed">{t("statusPages.groupClosed")}</option>
                </Select>
              </div>
            ) : null}
            <div className="grid grid-cols-2 gap-4">
              <div>
                <Label htmlFor="component-sort">{t("groups.sortOrder")}</Label>
                <Input
                  id="component-sort"
                  type="number"
                  step={1}
                  className="mt-1 tabular-nums"
                  {...componentForm.register("sort_order")}
                />
                <FieldError>{componentErrors.sort_order?.message}</FieldError>
              </div>
              <label className="mt-6 flex items-center gap-2 text-sm font-medium text-slate-700">
                <input
                  type="checkbox"
                  className="size-4 accent-sky-600"
                  {...componentForm.register("show_uptime")}
                />
                {t("statusPages.showUptimeShort")}
              </label>
            </div>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setComponentOpen(false)}>
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={createComponentMutation.isPending}>
                {createComponentMutation.isPending ? t("common.creating") : t("common.create")}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={Boolean(deleteComponent)}
        onOpenChange={(open) => {
          if (!open) setDeleteComponent(null);
        }}
        title={t("common.delete")}
        description={deleteComponent?.name ?? ""}
        confirmLabel={deleteComponentMutation.isPending ? t("common.deleting") : t("common.delete")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => {
          if (deleteComponent) deleteComponentMutation.mutate(deleteComponent.id);
        }}
        isPending={deleteComponentMutation.isPending}
      />
    </div>
  );
}

function toFormValues(page: StatusPage, branding?: Record<string, unknown>): PageValues {
  return {
    name: page.name,
    slug: page.slug,
    is_public: page.is_public,
    config_title: page.config.title,
    config_description: page.config.description,
    logo_url: page.config.logo_url,
    primary_color: page.config.primary_color,
    show_uptime: page.config.show_uptime,
    uptime_days: page.config.uptime_days,
    default_monitor_id: brandingDefaultMonitor(branding, page.slug),
  };
}

function brandingDefaultMonitor(branding: Record<string, unknown> | undefined, slug: string): string {
  if (!branding || branding.default_status_page_slug !== slug) return "";
  return typeof branding.default_monitor_id === "string" ? branding.default_monitor_id : "";
}

function withBrandingDefaultMonitor(
  branding: Record<string, unknown>,
  slug: string,
  monitorID: string,
): Record<string, unknown> {
  const next = { ...branding };
  if (!monitorID) {
    delete next.default_monitor_id;
    if (next.default_status_page_slug === slug) delete next.default_status_page_slug;
    return next;
  }
  next.default_monitor_id = monitorID;
  next.default_status_page_slug = slug;
  return next;
}

function brandingGroupDefault(
  branding: Record<string, unknown> | undefined,
  componentID: string,
): "open" | "closed" {
  const defaults = branding?.status_page_group_defaults;
  if (!defaults || typeof defaults !== "object") return "open";
  const value = (defaults as Record<string, unknown>)[componentID];
  return value === "closed" || value === false ? "closed" : "open";
}

function withBrandingGroupDefault(
  branding: Record<string, unknown>,
  componentID: string,
  state: "open" | "closed",
): Record<string, unknown> {
  const defaults = branding.status_page_group_defaults;
  const nextDefaults =
    defaults && typeof defaults === "object" ? { ...(defaults as Record<string, unknown>) } : {};
  nextDefaults[componentID] = state;
  return { ...branding, status_page_group_defaults: nextDefaults };
}
