import { z } from "zod";
import type { TranslationKey } from "@/lib/i18n";

export interface JsonSchemaNode {
  type?: string | string[];
  title?: string;
  description?: string;
  default?: unknown;
  enum?: unknown[];
  minimum?: number;
  maximum?: number;
  minLength?: number;
  maxLength?: number;
  pattern?: string;
  format?: string;
  properties?: Record<string, JsonSchemaNode>;
  required?: string[];
  items?: JsonSchemaNode;
  additionalProperties?: JsonSchemaNode | boolean;
  [key: string]: unknown;
}

export type ConfigFieldKind =
  | "string"
  | "integer"
  | "number"
  | "boolean"
  | "enum"
  | "array"
  | "headers";

export type ConfigValue = string | number | boolean | string[] | number[] | Record<string, string> | undefined;

export interface ConfigField {
  name: string;
  kind: ConfigFieldKind;
  title: string;
  description?: string;
  required: boolean;
  defaultValue?: ConfigValue;
  enumValues?: string[];
  enumType?: "string" | "integer" | "number";
  minimum?: number;
  maximum?: number;
  minLength?: number;
  maxLength?: number;
  pattern?: string;
  format?: string;
  itemType?: "string" | "integer" | "number";
}

export interface ConfigSchemaModel {
  title?: string;
  description?: string;
  fields: ConfigField[];
  supported: boolean;
  unsupportedFeatures: string[];
}

type Translator = (key: TranslationKey | string, values?: Record<string, string | number>) => string;

const supportedFormats = new Set(["uri", "hostname", "ipv4"]);
const unsupportedKeywords = [
  "oneOf",
  "anyOf",
  "allOf",
  "$ref",
  "not",
  "if",
  "then",
  "else",
  "dependencies",
  "dependentSchemas",
  "patternProperties",
];

export function parseConfigSchema(schema: unknown): ConfigSchemaModel {
  const unsupportedFeatures: string[] = [];
  if (!isRecord(schema)) {
    return {
      fields: [],
      supported: false,
      unsupportedFeatures: ["schema"],
    };
  }

  const node = schema as JsonSchemaNode;
  if (node.type !== "object") {
    unsupportedFeatures.push("type");
  }

  for (const keyword of unsupportedKeywords) {
    if (keyword in node) unsupportedFeatures.push(keyword);
  }
  if (node.additionalProperties !== undefined && node.additionalProperties !== false) {
    unsupportedFeatures.push("additionalProperties");
  }

  const required = new Set(Array.isArray(node.required) ? node.required : []);
  const fields: ConfigField[] = [];

  for (const [name, raw] of Object.entries(node.properties ?? {})) {
    const field = parseField(name, raw, required.has(name), unsupportedFeatures);
    if (field) fields.push(field);
  }

  return {
    title: typeof node.title === "string" ? node.title : undefined,
    description: typeof node.description === "string" ? node.description : undefined,
    fields,
    supported: unsupportedFeatures.length === 0,
    unsupportedFeatures: [...new Set(unsupportedFeatures)],
  };
}

function parseField(
  name: string,
  raw: JsonSchemaNode,
  required: boolean,
  unsupportedFeatures: string[],
): ConfigField | null {
  if (!isRecord(raw)) {
    unsupportedFeatures.push(name);
    return null;
  }

  for (const keyword of unsupportedKeywords) {
    if (keyword in raw) unsupportedFeatures.push(keyword);
  }

  const type = resolveType(raw.type);
  if (!type) {
    unsupportedFeatures.push(name);
    return null;
  }

  const base = {
    name,
    title: typeof raw.title === "string" && raw.title ? raw.title : name,
    description: typeof raw.description === "string" ? raw.description : undefined,
    required,
  };

  if (Array.isArray(raw.enum)) {
    const enumType = type === "integer" || type === "number" || type === "string" ? type : null;
    if (!enumType) {
      unsupportedFeatures.push(`${name}.enum`);
      return null;
    }
    const valid = raw.enum.every(
      (value) =>
        (enumType === "string" && typeof value === "string") ||
        (enumType !== "string" && typeof value === "number"),
    );
    if (!valid) {
      unsupportedFeatures.push(`${name}.enum`);
      return null;
    }
    return {
      ...base,
      kind: "enum",
      enumType,
      enumValues: raw.enum.map((value) => String(value)),
      defaultValue: coerceEnumDefault(enumType, raw.default),
    };
  }

  switch (type) {
    case "object": {
      if (name !== "headers") {
        unsupportedFeatures.push(`${name}.object`);
        return null;
      }
      const additional = raw.additionalProperties;
      if (!isRecord(additional) || resolveType((additional as JsonSchemaNode).type) !== "string") {
        unsupportedFeatures.push(`${name}.headers`);
        return null;
      }
      return { ...base, kind: "headers", defaultValue: {} };
    }
    case "array": {
      const itemType = raw.items ? resolveType(raw.items.type) : null;
      if (!raw.items || !itemType || !["string", "integer", "number"].includes(itemType)) {
        unsupportedFeatures.push(`${name}.items`);
        return null;
      }
      const defaultItems = Array.isArray(raw.default) ? sanitizeArray(raw.default, itemType) : [];
      return {
        ...base,
        kind: "array",
        itemType: itemType as ConfigField["itemType"],
        defaultValue: defaultItems,
      };
    }
    case "boolean":
      return {
        ...base,
        kind: "boolean",
        defaultValue: typeof raw.default === "boolean" ? raw.default : false,
      };
    case "integer":
    case "number": {
      const defaultValue =
        typeof raw.default === "number" && Number.isFinite(raw.default) ? raw.default : undefined;
      return {
        ...base,
        kind: type,
        minimum: typeof raw.minimum === "number" ? raw.minimum : undefined,
        maximum: typeof raw.maximum === "number" ? raw.maximum : undefined,
        defaultValue,
      };
    }
    case "string": {
      if (raw.format !== undefined && !supportedFormats.has(raw.format)) {
        unsupportedFeatures.push(`${name}.format`);
        return null;
      }
      return {
        ...base,
        kind: "string",
        minLength: typeof raw.minLength === "number" ? raw.minLength : undefined,
        maxLength: typeof raw.maxLength === "number" ? raw.maxLength : undefined,
        pattern: typeof raw.pattern === "string" ? raw.pattern : undefined,
        format: typeof raw.format === "string" ? raw.format : undefined,
        defaultValue: typeof raw.default === "string" ? raw.default : "",
      };
    }
    default:
      unsupportedFeatures.push(`${name}.type`);
      return null;
  }
}

function resolveType(type: JsonSchemaNode["type"]): string | null {
  if (typeof type === "string") return type;
  if (Array.isArray(type) && type.length === 1 && typeof type[0] === "string") return type[0];
  return null;
}

function sanitizeArray(value: unknown[], type: string): string[] | number[] {
  if (type === "string") return value.filter((item): item is string => typeof item === "string");
  return value.filter(
    (item): item is number => typeof item === "number" && Number.isFinite(item),
  );
}

function coerceEnumDefault(
  enumType: "string" | "integer" | "number",
  value: unknown,
): ConfigValue | undefined {
  if (enumType === "string") return typeof value === "string" ? value : undefined;
  return typeof value === "number" ? value : undefined;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function createDefaultConfig(model: ConfigSchemaModel): Record<string, ConfigValue> {
  const values: Record<string, ConfigValue> = {};
  for (const field of model.fields) {
    if (field.defaultValue !== undefined) {
      values[field.name] = cloneValue(field.defaultValue);
    } else if (field.kind === "headers") {
      values[field.name] = {};
    } else if (field.kind === "array") {
      values[field.name] = [];
    } else if (field.kind === "boolean") {
      values[field.name] = false;
    }
  }
  return values;
}

export function hydrateConfig(
  model: ConfigSchemaModel,
  config: Record<string, unknown> | null | undefined,
): Record<string, ConfigValue> {
  const defaults = createDefaultConfig(model);
  if (!config) return defaults;

  const values: Record<string, ConfigValue> = {};
  for (const field of model.fields) {
    const incoming = config[field.name];
    if (incoming === undefined) {
      if (field.defaultValue !== undefined) values[field.name] = cloneValue(field.defaultValue);
      continue;
    }
    values[field.name] = normalizeIncoming(field, incoming);
  }
  return values;
}

function normalizeIncoming(field: ConfigField, incoming: unknown): ConfigValue {
  switch (field.kind) {
    case "headers": {
      const result: Record<string, string> = {};
      if (isRecord(incoming)) {
        for (const [key, value] of Object.entries(incoming)) {
          if (typeof value === "string") result[key] = value;
        }
      }
      return result;
    }
    case "array": {
      if (!Array.isArray(incoming)) return [];
      return sanitizeArray(incoming, field.itemType ?? "string");
    }
    case "boolean":
      return typeof incoming === "boolean" ? incoming : false;
    case "integer":
    case "number":
      return typeof incoming === "number" ? incoming : incoming === "" ? undefined : Number(incoming);
    case "enum": {
      if (field.enumType === "string") return typeof incoming === "string" ? incoming : "";
      return typeof incoming === "number" ? incoming : Number(incoming);
    }
    default:
      return typeof incoming === "string" ? incoming : String(incoming);
  }
}

function cloneValue<T extends ConfigValue>(value: T): T {
  if (Array.isArray(value)) return [...value] as T;
  if (isRecord(value)) return { ...(value as Record<string, string>) } as T;
  return value;
}

export function configToPayload(values: Record<string, ConfigValue>): Record<string, unknown> {
  const payload: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(values)) {
    if (value === undefined) continue;
    if (key === "headers" && isRecord(value)) {
      const headers: Record<string, string> = {};
      for (const [headerKey, headerValue] of Object.entries(value)) {
        const trimmed = headerKey.trim();
        if (trimmed) headers[trimmed] = String(headerValue);
      }
      if (Object.keys(headers).length > 0) payload[key] = headers;
      continue;
    }
    payload[key] = value;
  }
  return payload;
}

export function isValidUrl(value: string): boolean {
  try {
    const url = new URL(value);
    return url.protocol === "http:" || url.protocol === "https:";
  } catch {
    return false;
  }
}

export function isIpv4(value: string): boolean {
  const parts = value.split(".");
  if (parts.length !== 4) return false;
  return parts.every((part) => /^\d{1,3}$/.test(part) && Number(part) <= 255);
}

export function isHostname(value: string): boolean {
  if (!value || value.length > 253) return false;
  if (value.startsWith("[") && value.endsWith("]")) return value.length > 2;
  if (isIpv4(value)) return true;
  return /^(?=.{1,253}$)[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$/.test(
    value,
  );
}

function fieldValueSchema(field: ConfigField, t: Translator): z.ZodTypeAny {
  switch (field.kind) {
    case "string": {
      let stringSchema = z.string({
        required_error: t("monitorForm.required"),
        invalid_type_error: t("monitorForm.invalidValue"),
      });
      if (field.required) stringSchema = stringSchema.min(1, t("monitorForm.required"));
      if (field.minLength !== undefined) {
        stringSchema = stringSchema.min(
          field.minLength,
          t("validation.minLength", { min: field.minLength }),
        );
      }
      if (field.maxLength !== undefined) {
        stringSchema = stringSchema.max(
          field.maxLength,
          t("validation.maxLength", { max: field.maxLength }),
        );
      }
      if (field.pattern) {
        try {
          stringSchema = stringSchema.regex(new RegExp(field.pattern), t("validation.pattern"));
        } catch {
          // An invalid pattern is rejected by the backend; the field stays free-form here.
        }
      }
      if (field.format === "uri") {
        return stringSchema.refine(isValidUrl, t("validation.url"));
      }
      if (field.format === "hostname") {
        return stringSchema.refine(isHostname, t("validation.hostname"));
      }
      if (field.format === "ipv4") {
        return stringSchema.refine(isIpv4, t("validation.ipv4"));
      }
      return stringSchema;
    }
    case "integer":
    case "number": {
      let schema = z
        .number({
          required_error: t("monitorForm.required"),
          invalid_type_error:
            field.kind === "integer" ? t("validation.integer") : t("validation.number"),
        })
        .finite(t("monitorForm.invalidValue"));
      if (field.kind === "integer") schema = schema.int(t("validation.integer"));
      if (field.minimum !== undefined) {
        schema = schema.min(field.minimum, t("validation.min", { min: field.minimum }));
      }
      if (field.maximum !== undefined) {
        schema = schema.max(field.maximum, t("validation.max", { max: field.maximum }));
      }
      return schema;
    }
    case "boolean":
      return z.boolean({
        required_error: t("monitorForm.required"),
        invalid_type_error: t("monitorForm.invalidValue"),
      });
    case "enum": {
      const allowed = field.enumValues ?? [];
      return z.custom<ConfigValue>(
        (value) => {
          if (typeof value === "string") return allowed.includes(value);
          if (typeof value === "number") return allowed.includes(String(value));
          return false;
        },
        { message: t("monitorForm.invalidValue") },
      );
    }
    case "array": {
      const itemSchema: z.ZodTypeAny =
        field.itemType === "string"
          ? z.string()
          : z
              .number()
              .finite()
              .refine(
                (value) => field.itemType !== "integer" || Number.isInteger(value),
                t("validation.integer"),
              );
      return z.array(itemSchema, {
        required_error: t("monitorForm.required"),
        invalid_type_error: t("monitorForm.invalidValue"),
      });
    }
    case "headers":
      return z.record(z.string(), z.string());
    default:
      return z.unknown();
  }
}

export function createConfigSchema(model: ConfigSchemaModel, t: Translator) {
  const shape: z.ZodRawShape = {};
  for (const field of model.fields) {
    const base = fieldValueSchema(field, t);
    shape[field.name] = field.required ? base : base.optional();
  }
  return z.object(shape).strict();
}

export interface ConfigValidationResult {
  success: boolean;
  data: Record<string, ConfigValue>;
  errors: Record<string, string>;
}

export function validateConfig(
  model: ConfigSchemaModel,
  values: Record<string, ConfigValue>,
  t: Translator,
): ConfigValidationResult {
  const result = createConfigSchema(model, t).safeParse(values);
  if (result.success) {
    return { success: true, data: result.data as Record<string, ConfigValue>, errors: {} };
  }
  const errors: Record<string, string> = {};
  for (const issue of result.error.issues) {
    const path = issue.path[0];
    const key = typeof path === "string" ? path : String(path ?? "");
    if (key && !(key in errors)) errors[key] = issue.message;
  }
  return { success: false, data: values, errors };
}

