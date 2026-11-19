import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Loader2 } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { Link, useNavigate, useParams } from "react-router-dom";
import { z } from "zod";
import { buttonVariants, Button } from "@/components/ui/button";
import { EmptyState, ErrorState, PageHeader, Skeleton } from "@/components/ui/feedback";
import {
  FieldError,
  FieldHint,
  Input,
  Label,
  Select,
  Textarea,
} from "@/components/ui/input";
import { useToast } from "@/components/ui/toast";
import { ApiError, api, type Descriptor, type MonitorCreate, type MonitorType } from "@/lib/api";
import { zodResolver } from "@/lib/form";
import { useI18n } from "@/lib/i18n";
import { cn, joinTags, parseTags } from "@/lib/utils";
import {
  configToPayload,
  createDefaultConfig,
  hydrateConfig,
  parseConfigSchema,
  validateConfig,
  type ConfigValue,
} from "./config-schema";
import { DynamicConfigFields } from "./dynamic-config-fields";

function buildFormSchema(t: (key: string, values?: Record<string, string | number>) => string) {
  return z.object({
    name: z
      .string()
      .trim()
      .min(1, t("validation.required"))
      .max(200, t("validation.maxLength", { max: 200 })),
    description: z.string().max(2000, t("validation.maxLength", { max: 2000 })),
    type: z.string().min(1, t("validation.required")),
    group_id: z.string(),
    interval_seconds: z.coerce
      .number({ invalid_type_error: t("validation.integer") })
      .int(t("validation.integer"))
      .min(10, t("validation.min", { min: 10 })),
    timeout_ms: z.coerce
      .number({ invalid_type_error: t("validation.integer") })
      .int(t("validation.integer"))
      .min(1, t("validation.min", { min: 1 })),
    failure_threshold: z.coerce
      .number({ invalid_type_error: t("validation.integer") })
      .int(t("validation.integer"))
      .min(1, t("validation.min", { min: 1 })),
    recovery_threshold: z.coerce
      .number({ invalid_type_error: t("validation.integer") })
      .int(t("validation.integer"))
      .min(1, t("validation.min", { min: 1 })),
    degraded_latency_ms: z.union([
      z.literal(""),
      z.coerce
        .number({ invalid_type_error: t("validation.integer") })
        .int(t("validation.integer"))
        .min(0, t("validation.min", { min: 0 })),
    ]),
    enabled: z.boolean(),
    tags: z.string(),
  });
}

type MonitorFormValues = z.infer<ReturnType<typeof buildFormSchema>>;

const defaults: MonitorFormValues = {
  name: "",
  description: "",
  type: "",
  group_id: "",
  interval_seconds: 60,
  timeout_ms: 10000,
  failure_threshold: 3,
  recovery_threshold: 1,
  degraded_latency_ms: "",
  enabled: true,
  tags: "",
};

export function MonitorFormPage() {
  const { id } = useParams<{ id: string }>();
  const isEdit = Boolean(id);
  const { t } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const schema = useMemo(() => buildFormSchema(t), [t]);
  const {
    register,
    handleSubmit,
    reset,
    watch,
    setValue,
    setError,
    setFocus,
    formState: { errors, isSubmitting },
  } = useForm<MonitorFormValues>({
    resolver: zodResolver(schema),
    defaultValues: defaults,
  });

  const [config, setConfig] = useState<Record<string, ConfigValue>>({});
  const [configErrors, setConfigErrors] = useState<Record<string, string>>({});
  const [jsonMode, setJsonMode] = useState(false);
  const [jsonText, setJsonText] = useState("{}");
  const [jsonError, setJsonError] = useState<string | null>(null);
  const hydratedKey = useRef<string | null>(null);

  const focusConfigField = (field: string) => {
    requestAnimationFrame(() => document.getElementById(`config-${field}`)?.focus());
  };

  const typesQuery = useQuery({
    queryKey: ["monitor-types"],
    queryFn: () => api.monitors.types(),
    staleTime: Number.POSITIVE_INFINITY,
  });
  const groupsQuery = useQuery({
    queryKey: ["monitor-groups"],
    queryFn: () => api.groups.list(),
  });
  const monitorQuery = useQuery({
    queryKey: ["monitors", id],
    queryFn: () => api.monitors.get(id as string),
    enabled: isEdit,
  });

  const descriptors: Descriptor[] = typesQuery.data?.items ?? [];
  const groups = groupsQuery.data?.items ?? [];
  const monitor = monitorQuery.data;
  const selectedType = watch("type");

  const descriptor = descriptors.find((item) => item.type === selectedType);
  const model = useMemo(
    () => (descriptor ? parseConfigSchema(descriptor.schema) : null),
    [descriptor],
  );

  useEffect(() => {
    const items = typesQuery.data?.items ?? [];
    if (!isEdit && !selectedType && items.length > 0) {
      const first = items[0];
      if (first) setValue("type", first.type);
    }
  }, [isEdit, selectedType, typesQuery.data, setValue]);

  useEffect(() => {
    if (!monitor) return;
    reset({
      name: monitor.name,
      description: monitor.description ?? "",
      type: monitor.type,
      group_id: monitor.group_id ?? "",
      interval_seconds: monitor.interval_seconds,
      timeout_ms: monitor.timeout_ms,
      failure_threshold: monitor.failure_threshold,
      recovery_threshold: monitor.recovery_threshold,
      degraded_latency_ms: monitor.degraded_latency_ms ?? "",
      enabled: monitor.enabled,
      tags: joinTags(monitor.tags),
    });
  }, [monitor, reset]);

  useEffect(() => {
    if (!model) return;
    if (isEdit && !monitor) return;
    if (isEdit && monitor && monitor.type !== selectedType) return;

    const key = `${selectedType}:${isEdit ? monitor?.id ?? "edit" : "new"}`;
    if (hydratedKey.current === key) return;

    const next = isEdit
      ? hydrateConfig(model, monitor?.config as Record<string, unknown> | undefined)
      : createDefaultConfig(model);
    setConfig(next);
    setJsonText(JSON.stringify(configToPayload(next), null, 2));
    setConfigErrors({});
    setJsonError(null);
    hydratedKey.current = key;
    if (!model.supported) setJsonMode(true);
  }, [model, selectedType, isEdit, monitor]);

  const mutation = useMutation({
    mutationFn: (payload: MonitorCreate) =>
      isEdit ? api.monitors.update(id as string, payload) : api.monitors.create(payload),
    onSuccess: (saved) => {
      toast.success(isEdit ? t("monitorForm.saved") : t("monitorForm.created"));
      queryClient.invalidateQueries({ queryKey: ["monitors"] });
      queryClient.setQueryData(["monitors", saved.id], saved);
      navigate(`/monitors/${saved.id}`, { replace: true });
    },
    onError: (error) => {
      if (error instanceof ApiError) {
        if (error.status === 422) {
          const fieldErrors = error.fieldErrors;
          let firstConfigField: string | null = null;
          for (const [field, message] of Object.entries(fieldErrors)) {
            if (field.startsWith("config.")) {
              const configField = field.slice("config.".length);
              setConfigErrors((current) => ({ ...current, [configField]: message }));
              if (!firstConfigField) firstConfigField = configField;
            } else if (isFormField(field)) {
              setError(field, { message });
              setFocus(field);
            }
          }
          if (firstConfigField) {
            setJsonMode(false);
            focusConfigField(firstConfigField);
          }
          toast.error(t("monitorForm.fixErrors"), error.detail);
          return;
        }
        toast.error(error.title, error.detail);
        return;
      }
      toast.error(t("common.unexpected"));
    },
  });

  const onSubmit = handleSubmit(async (values) => {
    let payloadConfig: Record<string, unknown>;

    if (jsonMode) {
      const parsed = parseJsonObject(jsonText);
      if (!parsed) {
        setJsonError(t("monitorForm.jsonInvalid"));
        requestAnimationFrame(() => document.getElementById("monitor-config-json")?.focus());
        toast.error(t("monitorForm.jsonInvalid"));
        return;
      }
      setJsonError(null);
      payloadConfig = parsed;
    } else {
      if (!model) {
        toast.error(t("monitorForm.typesLoadFailed"));
        return;
      }
      const validation = validateConfig(model, config, t);
      if (!validation.success) {
        setConfigErrors(validation.errors);
        const firstField = Object.keys(validation.errors)[0];
        if (firstField) focusConfigField(firstField);
        toast.error(t("monitorForm.fixErrors"));
        return;
      }
      setConfigErrors({});
      payloadConfig = configToPayload(validation.data);
    }

    const payload = {
      name: values.name.trim(),
      description: values.description.trim(),
      type: values.type as MonitorType,
      config: payloadConfig as MonitorCreate["config"],
      group_id: values.group_id ? values.group_id : null,
      interval_seconds: values.interval_seconds,
      timeout_ms: values.timeout_ms,
      failure_threshold: values.failure_threshold,
      recovery_threshold: values.recovery_threshold,
      degraded_latency_ms: values.degraded_latency_ms === "" ? null : values.degraded_latency_ms,
      enabled: values.enabled,
      tags: parseTags(values.tags),
    };

    try {
      await mutation.mutateAsync(payload);
    } catch {
      return;
    }
  });

  const switchToJson = () => {
    setJsonText(JSON.stringify(configToPayload(config), null, 2));
    setJsonError(null);
    setJsonMode(true);
  };

  const switchToForm = () => {
    if (!model) return;
    const parsed = parseJsonObject(jsonText);
    if (!parsed) {
      setJsonError(t("monitorForm.jsonInvalid"));
      return;
    }
    setConfig(hydrateConfig(model, parsed));
    setConfigErrors({});
    setJsonError(null);
    setJsonMode(false);
  };

  if (isEdit && monitorQuery.isLoading) {
    return <Skeleton className="h-72 w-full" />;
  }

  if (isEdit && monitorQuery.isError) {
    const notFound = monitorQuery.error instanceof ApiError && monitorQuery.error.status === 404;
    return (
      <ErrorState
        title={notFound ? t("monitorDetail.notFound") : t("monitorForm.loadFailed")}
        detail={monitorQuery.error instanceof ApiError ? monitorQuery.error.detail : undefined}
        retryLabel={t("common.retry")}
        onRetry={() => void monitorQuery.refetch()}
      />
    );
  }

  if (typesQuery.isError) {
    return (
      <ErrorState
        title={t("monitorForm.typesLoadFailed")}
        retryLabel={t("common.retry")}
        onRetry={() => void typesQuery.refetch()}
      />
    );
  }

  if (typesQuery.isLoading) {
    return (
      <div className="space-y-3">
        <Skeleton className="h-8 w-56" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }

  if (descriptors.length === 0) {
    return (
      <EmptyState
        title={t("monitorForm.typesEmpty")}
        action={
          <Button variant="outline" onClick={() => navigate("/monitors")}>
            {t("common.back")}
          </Button>
        }
      />
    );
  }

  const backTo = isEdit && id ? `/monitors/${id}` : "/monitors";

  return (
    <form onSubmit={onSubmit} noValidate>
      <PageHeader
        title={isEdit ? t("monitorForm.editTitle") : t("monitorForm.createTitle")}
        description={isEdit ? t("monitorForm.editSubtitle") : t("monitorForm.createSubtitle")}
        actions={
          <Link to={backTo} className={buttonVariants({ variant: "outline" })}>
            <ArrowLeft aria-hidden="true" className="h-3.5 w-3.5" />
            {t("common.back")}
          </Link>
        }
      />

      <div className="space-y-5">
        <section>
          <h2 className="mb-2 text-sm font-semibold text-slate-900">{t("common.details")}</h2>
          <div className="panel grid gap-4 p-4 sm:grid-cols-2">
            <div className="sm:col-span-2">
              <Label htmlFor="monitor-name">{t("monitorForm.name")}</Label>
              <Input
                id="monitor-name"
                className="mt-1"
                placeholder={t("monitorForm.namePlaceholder")}
                aria-invalid={Boolean(errors.name)}
                aria-describedby={errors.name ? "monitor-name-error" : undefined}
                {...register("name")}
              />
              <FieldError id="monitor-name-error">{errors.name?.message}</FieldError>
            </div>

            <div className="sm:col-span-2">
              <Label htmlFor="monitor-description">{t("monitorForm.description")}</Label>
              <Textarea
                id="monitor-description"
                className="mt-1 min-h-20"
                aria-invalid={Boolean(errors.description)}
                {...register("description")}
              />
              <FieldError>{errors.description?.message}</FieldError>
            </div>

            <div>
              <Label htmlFor="monitor-type">{t("monitorForm.type")}</Label>
              <Select
                id="monitor-type"
                className="mt-1"
                aria-invalid={Boolean(errors.type)}
                {...register("type")}
              >
                {descriptors.map((item) => (
                  <option key={item.type} value={item.type}>
                    {item.display_name || item.type}
                  </option>
                ))}
              </Select>
              <FieldHint>{t("monitorForm.typeHint")}</FieldHint>
              <FieldError>{errors.type?.message}</FieldError>
            </div>

            <div>
              <Label htmlFor="monitor-group">{t("monitorForm.group")}</Label>
              <Select id="monitor-group" className="mt-1" {...register("group_id")}>
                <option value="">{t("monitorForm.noGroup")}</option>
                {groups.map((group) => (
                  <option key={group.id} value={group.id}>
                    {group.name}
                  </option>
                ))}
              </Select>
            </div>

            <div>
              <Label htmlFor="monitor-tags">{t("monitorForm.tags")}</Label>
              <Input
                id="monitor-tags"
                className="mt-1"
                placeholder="web, production…"
                aria-describedby="monitor-tags-hint"
                {...register("tags")}
              />
              <FieldHint id="monitor-tags-hint">{t("monitorForm.tagsHint")}</FieldHint>
            </div>

            <div className="flex items-end">
              <label
                htmlFor="monitor-enabled"
                className="flex items-center gap-2 text-sm font-medium text-slate-700"
              >
                <input
                  id="monitor-enabled"
                  type="checkbox"
                  className="h-4 w-4 border-slate-300 text-slate-900 focus:ring-sky-600"
                  {...register("enabled")}
                />
                {t("monitorForm.enabled")}
              </label>
            </div>
          </div>
        </section>

        <section>
          <h2 className="mb-2 text-sm font-semibold text-slate-900">{t("monitors.interval")}</h2>
          <div className="panel grid gap-4 p-4 sm:grid-cols-2 lg:grid-cols-3">
            <div>
              <Label htmlFor="monitor-interval">{t("monitorForm.interval")}</Label>
              <Input
                id="monitor-interval"
                type="number"
                min={10}
                step={1}
                className="mt-1"
                aria-invalid={Boolean(errors.interval_seconds)}
                {...register("interval_seconds")}
              />
              <FieldHint>{t("monitorForm.intervalHint")}</FieldHint>
              <FieldError>{errors.interval_seconds?.message}</FieldError>
            </div>

            <div>
              <Label htmlFor="monitor-timeout">{t("monitorForm.timeout")}</Label>
              <Input
                id="monitor-timeout"
                type="number"
                min={1}
                step={1}
                className="mt-1"
                aria-invalid={Boolean(errors.timeout_ms)}
                {...register("timeout_ms")}
              />
              <FieldHint>{t("monitorForm.timeoutHint")}</FieldHint>
              <FieldError>{errors.timeout_ms?.message}</FieldError>
            </div>

            <div>
              <Label htmlFor="monitor-degraded">{t("monitorForm.degradedLatency")}</Label>
              <Input
                id="monitor-degraded"
                type="number"
                min={0}
                step={1}
                className="mt-1"
                aria-invalid={Boolean(errors.degraded_latency_ms)}
                {...register("degraded_latency_ms")}
              />
              <FieldHint>{t("monitorForm.degradedLatencyHint")}</FieldHint>
              <FieldError>{errors.degraded_latency_ms?.message}</FieldError>
            </div>

            <div>
              <Label htmlFor="monitor-failure">{t("monitorForm.failureThreshold")}</Label>
              <Input
                id="monitor-failure"
                type="number"
                min={1}
                step={1}
                className="mt-1"
                aria-invalid={Boolean(errors.failure_threshold)}
                {...register("failure_threshold")}
              />
              <FieldHint>{t("monitorForm.failureThresholdHint")}</FieldHint>
              <FieldError>{errors.failure_threshold?.message}</FieldError>
            </div>

            <div>
              <Label htmlFor="monitor-recovery">{t("monitorForm.recoveryThreshold")}</Label>
              <Input
                id="monitor-recovery"
                type="number"
                min={1}
                step={1}
                className="mt-1"
                aria-invalid={Boolean(errors.recovery_threshold)}
                {...register("recovery_threshold")}
              />
              <FieldHint>{t("monitorForm.recoveryThresholdHint")}</FieldHint>
              <FieldError>{errors.recovery_threshold?.message}</FieldError>
            </div>
          </div>
        </section>

        <section>
          <div className="mb-2 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-semibold text-slate-900">{t("monitorForm.configuration")}</h2>
              <p className="mt-0.5 text-xs text-slate-500">{t("monitorForm.configurationHint")}</p>
            </div>
            <div
              className="flex items-center border border-slate-200 p-0.5"
              role="tablist"
              aria-label={t("monitorForm.configuration")}
            >
              <button
                type="button"
                role="tab"
                aria-selected={!jsonMode}
                disabled={!model?.supported && Boolean(model)}
                onClick={switchToForm}
                className={cn(
                  "px-2.5 py-1 text-xs font-medium disabled:cursor-not-allowed disabled:opacity-40",
                  !jsonMode ? "bg-sky-600 text-white" : "text-slate-600 hover:bg-slate-100",
                )}
              >
                {t("monitorForm.visualEditor")}
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={jsonMode}
                onClick={switchToJson}
                className={cn(
                  "px-2.5 py-1 text-xs font-medium",
                  jsonMode ? "bg-sky-600 text-white" : "text-slate-600 hover:bg-slate-100",
                )}
              >
                {t("monitorForm.advancedJson")}
              </button>
            </div>
          </div>
          <div className="panel p-4">
            {model && !model.supported ? (
              <p className="mb-3 border-l-2 border-l-amber-500 bg-amber-50 px-3 py-2 text-xs text-amber-800">
                {t("monitorForm.unsupported")} {t("monitorForm.unsupportedHint")}
              </p>
            ) : null}

            {jsonMode ? (
              <div>
                <Label htmlFor="monitor-config-json">{t("monitorForm.advancedJson")}</Label>
                <Textarea
                  id="monitor-config-json"
                  className="mt-1 min-h-56 font-mono text-xs"
                  value={jsonText}
                  spellCheck={false}
                  aria-invalid={Boolean(jsonError)}
                  aria-describedby={jsonError ? "monitor-config-json-error" : undefined}
                  onChange={(event) => {
                    setJsonText(event.target.value);
                    setJsonError(null);
                  }}
                />
                <FieldHint id="monitor-config-json-hint">{t("monitorForm.jsonHint")}</FieldHint>
                <FieldError id="monitor-config-json-error">{jsonError}</FieldError>
              </div>
            ) : model ? (
              <DynamicConfigFields
                model={model}
                values={config}
                errors={configErrors}
                onChange={(name, value) => {
                  setConfig((current) => ({ ...current, [name]: value }));
                  setConfigErrors((current) => {
                    if (!(name in current)) return current;
                    const next = { ...current };
                    delete next[name];
                    return next;
                  });
                }}
              />
            ) : (
              <p className="text-[13px] text-slate-500">{t("monitorForm.typesEmpty")}</p>
            )}
          </div>
        </section>

        <div className="flex flex-wrap items-center justify-end gap-2 border-t border-slate-200 pt-4">
          <Link to={backTo} className={buttonVariants({ variant: "ghost" })}>
            {t("common.cancel")}
          </Link>
          <Button type="submit" disabled={isSubmitting || mutation.isPending}>
            {isSubmitting || mutation.isPending ? (
              <>
                <Loader2 aria-hidden="true" className="h-4 w-4 animate-spin" />
                {t("monitorForm.saving")}
              </>
            ) : (
              t("monitorForm.save")
            )}
          </Button>
        </div>
      </div>
    </form>
  );
}

function isFormField(field: string): field is keyof MonitorFormValues {
  return [
    "name",
    "description",
    "type",
    "group_id",
    "interval_seconds",
    "timeout_ms",
    "failure_threshold",
    "recovery_threshold",
    "degraded_latency_ms",
    "enabled",
    "tags",
  ].includes(field);
}

function parseJsonObject(text: string): Record<string, unknown> | null {
  try {
    const parsed: unknown = JSON.parse(text);
    if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return null;
    return parsed as Record<string, unknown>;
  } catch {
    return null;
  }
}
