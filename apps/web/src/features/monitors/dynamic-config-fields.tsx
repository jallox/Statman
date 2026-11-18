import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { FieldError, FieldHint, Input, Label, Select } from "@/components/ui/input";
import { useI18n } from "@/lib/i18n";
import type { ConfigField, ConfigSchemaModel, ConfigValue } from "./config-schema";

interface DynamicConfigFieldsProps {
  model: ConfigSchemaModel;
  values: Record<string, ConfigValue>;
  errors: Record<string, string>;
  onChange: (name: string, value: ConfigValue) => void;
  idPrefix?: string;
}

function fieldId(prefix: string, name: string): string {
  return `${prefix}-${name}`;
}

export function DynamicConfigFields({
  model,
  values,
  errors,
  onChange,
  idPrefix = "config",
}: DynamicConfigFieldsProps) {
  const { t } = useI18n();

  return (
    <div className="space-y-4">
      {model.fields.map((field) => {
        const id = fieldId(idPrefix, field.name);
        const errorId = `${id}-error`;
        const hintId = field.description ? `${id}-hint` : undefined;
        const describedBy = [hintId, errors[field.name] ? errorId : undefined]
          .filter(Boolean)
          .join(" ");
        return (
          <div key={field.name}>
            {field.kind === "boolean" ? (
              <BooleanField
                field={field}
                id={id}
                checked={Boolean(values[field.name])}
                error={errors[field.name]}
                hintId={hintId}
                errorId={errorId}
                onChange={onChange}
              />
            ) : (
              <>
                <Label htmlFor={id}>
                  {field.title}
                  {field.required ? (
                    <>
                      <span aria-hidden="true" className="ml-0.5 text-rose-600">
                        *
                      </span>
                      <span className="sr-only"> ({t("common.required")})</span>
                    </>
                  ) : null}
                </Label>
                <div className="mt-1">
                  <FieldControl
                    field={field}
                    id={id}
                    value={values[field.name]}
                    invalid={Boolean(errors[field.name])}
                    ariaDescribedBy={describedBy || undefined}
                    onChange={onChange}
                  />
                </div>
              </>
            )}
            {field.description ? <FieldHint id={hintId}>{field.description}</FieldHint> : null}
            <FieldError id={errorId}>{errors[field.name]}</FieldError>
          </div>
        );
      })}
    </div>
  );
}

function BooleanField({
  field,
  id,
  checked,
  error,
  hintId,
  errorId,
  onChange,
}: {
  field: ConfigField;
  id: string;
  checked: boolean;
  error?: string;
  hintId?: string;
  errorId: string;
  onChange: (name: string, value: ConfigValue) => void;
}) {
  const { t } = useI18n();
  return (
    <div>
      <label htmlFor={id} className="flex items-center gap-2 text-sm font-medium text-slate-700">
        <input
          id={id}
          type="checkbox"
          className="h-4 w-4 rounded border-slate-300 text-slate-900 focus:ring-slate-500"
          checked={checked}
          aria-invalid={Boolean(error)}
          aria-describedby={[hintId, error ? errorId : undefined].filter(Boolean).join(" ")}
          onChange={(event) => onChange(field.name, event.target.checked)}
        />
        {field.title}
        {field.required ? (
          <span className="sr-only"> ({t("common.required")})</span>
        ) : null}
      </label>
      {field.description ? <FieldHint id={hintId}>{field.description}</FieldHint> : null}
      <FieldError id={errorId}>{error}</FieldError>
    </div>
  );
}

function FieldControl({
  field,
  id,
  value,
  invalid,
  ariaDescribedBy,
  onChange,
}: {
  field: ConfigField;
  id: string;
  value: ConfigValue;
  invalid: boolean;
  ariaDescribedBy?: string;
  onChange: (name: string, value: ConfigValue) => void;
}) {
  const { t } = useI18n();

  switch (field.kind) {
    case "string":
      return (
        <Input
          id={id}
          type={field.format === "uri" ? "url" : "text"}
          value={typeof value === "string" ? value : ""}
          aria-invalid={invalid}
          aria-describedby={ariaDescribedBy}
          minLength={field.minLength}
          maxLength={field.maxLength}
          onChange={(event) => onChange(field.name, event.target.value)}
        />
      );
    case "integer":
    case "number":
      return (
        <Input
          id={id}
          type="number"
          step={field.kind === "integer" ? 1 : "any"}
          min={field.minimum}
          max={field.maximum}
          value={typeof value === "number" ? String(value) : ""}
          aria-invalid={invalid}
          aria-describedby={ariaDescribedBy}
          onChange={(event) => {
            const raw = event.target.value;
            onChange(field.name, raw === "" ? undefined : Number(raw));
          }}
        />
      );
    case "enum": {
      const current =
        value === undefined || value === null
          ? ""
          : typeof value === "number"
            ? String(value)
            : String(value);
      return (
        <Select
          id={id}
          value={current}
          aria-invalid={invalid}
          aria-describedby={ariaDescribedBy}
          onChange={(event) => {
            const raw = event.target.value;
            if (raw === "") {
              onChange(field.name, undefined);
              return;
            }
            onChange(field.name, field.enumType === "string" ? raw : Number(raw));
          }}
        >
          <option value="">—</option>
          {(field.enumValues ?? []).map((option) => (
            <option key={option} value={option}>
              {option}
            </option>
          ))}
        </Select>
      );
    }
    case "array": {
      const text = Array.isArray(value) ? value.join(", ") : "";
      return (
        <>
          <Input
            id={id}
            type="text"
            value={text}
            placeholder="a, b, c"
            aria-invalid={invalid}
            aria-describedby={ariaDescribedBy}
            onChange={(event) => {
              const parts = event.target.value
                .split(",")
                .map((part) => part.trim())
                .filter(Boolean);
              if (field.itemType === "string") {
                onChange(field.name, parts);
              } else {
                onChange(
                  field.name,
                  parts.map(Number).filter((item) => Number.isFinite(item)),
                );
              }
            }}
          />
          <FieldHint>{t("monitorForm.arrayHint")}</FieldHint>
        </>
      );
    }
    case "headers":
      return (
        <HeaderEditor
          id={id}
          value={isHeaders(value) ? value : {}}
          describedBy={ariaDescribedBy}
          onChange={(next) => onChange(field.name, next)}
        />
      );
    default:
      return null;
  }
}

function isHeaders(value: ConfigValue): value is Record<string, string> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function HeaderEditor({
  id,
  value,
  describedBy,
  onChange,
}: {
  id: string;
  value: Record<string, string>;
  describedBy?: string;
  onChange: (value: Record<string, string>) => void;
}) {
  const { t } = useI18n();
  const entries = Object.entries(value);

  const updateKey = (index: number, nextKey: string) => {
    const next: Record<string, string> = {};
    entries.forEach(([key, headerValue], currentIndex) => {
      next[currentIndex === index ? nextKey : key] = headerValue;
    });
    onChange(next);
  };

  const updateValue = (key: string, headerValue: string) => {
    onChange({ ...value, [key]: headerValue });
  };

  const remove = (key: string) => {
    const next = { ...value };
    delete next[key];
    onChange(next);
  };

  return (
    <div className="space-y-2" aria-describedby={describedBy}>
      {entries.length === 0 ? (
        <p className="text-xs text-slate-500">{t("monitorForm.noHeaders")}</p>
      ) : (
        entries.map(([key, headerValue], index) => (
          <div key={`${key}-${index}`} className="flex items-center gap-2">
            <Input
              aria-label={t("monitorForm.headerKey")}
              placeholder={t("monitorForm.headerKey")}
              value={key}
              onChange={(event) => updateKey(index, event.target.value)}
            />
            <Input
              aria-label={t("monitorForm.headerValue")}
              placeholder={t("monitorForm.headerValue")}
              value={headerValue}
              onChange={(event) => updateValue(key, event.target.value)}
            />
            <Button
              variant="ghost"
              size="icon"
              aria-label={t("common.remove")}
              onClick={() => remove(key)}
            >
              <Trash2 aria-hidden="true" className="h-4 w-4" />
            </Button>
          </div>
        ))
      )}
      <Button
        variant="outline"
        size="sm"
        id={`${id}-add`}
        onClick={() => onChange({ ...value, "": "" })}
      >
        <Plus aria-hidden="true" className="h-3.5 w-3.5" />
        {t("monitorForm.addHeader")}
      </Button>
    </div>
  );
}
