import type { components } from "../api/schema";

export type Schemas = components["schemas"];
export type Monitor = Schemas["Monitor"];
export type MonitorState = Schemas["MonitorState"];
export type MonitorCreate = Schemas["MonitorCreate"];
export type MonitorUpdate = Schemas["MonitorUpdate"];
export type MonitorType = Schemas["MonitorType"];
export type MonitorStatus = Schemas["MonitorStatus"];
export type MonitorGroup = Schemas["MonitorGroup"];
export type MonitorGroupCreate = Schemas["MonitorGroupCreate"];
export type MonitorGroupUpdate = Schemas["MonitorGroupUpdate"];
export type CheckResult = Schemas["CheckResult"];
export type UptimeDay = Schemas["UptimeDay"];
export type Descriptor = Schemas["Descriptor"];
export type User = Schemas["User"];
export type UserCreate = Schemas["UserCreate"];
export type UserUpdate = Schemas["UserUpdate"];
export type Role = Schemas["Role"];
export type APIToken = Schemas["APIToken"];
export type APITokenCreated = Schemas["APITokenCreated"];
export type AuditLog = Schemas["AuditLog"];
export type StatusPage = Schemas["StatusPage"];
export type StatusPageConfig = Schemas["StatusPageConfig"];
export type StatusPageCreate = Schemas["StatusPageCreate"];
export type StatusPageUpdate = Schemas["StatusPageUpdate"];
export type StatusPageComponent = Schemas["StatusPageComponent"];
export type StatusPageComponentCreate = Schemas["StatusPageComponentCreate"];
export type StatusPageComponentUpdate = Schemas["StatusPageComponentUpdate"];
export type WorkspaceSettings = Schemas["WorkspaceSettings"];
export type SettingsUpdate = Schemas["SettingsUpdate"];
export type LoginRequest = Schemas["LoginRequest"];
export type SessionInfo = Schemas["SessionInfo"];
export type CurrentSession = Schemas["CurrentSession"];
export type Problem = Schemas["Problem"];
export type ProblemFieldError = Schemas["ProblemFieldError"];

// /auth/login only returns SessionInfo; /auth/me returns the richer CurrentSession
// (with role/permissions). Both share the same react-query cache slot, so the
// context type covers whichever shape is currently cached.
export interface SessionPayload extends SessionInfo {
  role?: CurrentSession["role"];
  permissions?: CurrentSession["permissions"];
}

export type MonitorQuery = {
  group_id?: string;
  enabled?: boolean;
  type?: MonitorType;
  q?: string;
  limit?: number;
  cursor?: string;
};

export type PageQuery = {
  limit?: number;
  cursor?: string;
};

export const API_BASE_PATH = "/api/v1";

export class ApiError extends Error {
  readonly status: number;
  readonly type: string;
  readonly title: string;
  readonly detail?: string;
  readonly instance?: string;
  readonly errors: ProblemFieldError[];

  constructor(status: number, problem: Partial<Problem> = {}) {
    super(problem.detail ?? problem.title ?? `Request failed with status ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.type = problem.type ?? "about:blank";
    this.title = problem.title ?? "Request failed";
    this.detail = problem.detail;
    this.instance = problem.instance;
    this.errors = problem.errors ?? [];
  }

  get fieldErrors(): Record<string, string> {
    const result: Record<string, string> = {};
    for (const error of this.errors) {
      if (!(error.field in result)) result[error.field] = error.detail;
    }
    return result;
  }

  static network(error: unknown): ApiError {
    const message = error instanceof Error ? error.message : "Network request failed";
    const apiError = new ApiError(0, {
      title: "Network error",
      detail: message,
      type: "https://statman.dev/errors/network",
    });
    apiError.cause = error;
    return apiError;
  }
}

type Method = "GET" | "POST" | "PATCH" | "PUT" | "DELETE";

interface RequestOptions {
  method?: Method;
  body?: unknown;
  query?: Record<string, string | number | boolean | null | undefined>;
  signal?: AbortSignal;
  skipAuthRedirect?: boolean;
}

let csrfToken: string | null = null;
let unauthorizedHandler: (() => void) | null = null;

export function setCsrfToken(token: string | null): void {
  csrfToken = token;
}

export function getCsrfToken(): string | null {
  return csrfToken;
}

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

function buildQuery(query?: RequestOptions["query"]): string {
  if (!query) return "";
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === "") continue;
    params.set(key, String(value));
  }
  const serialized = params.toString();
  return serialized ? `?${serialized}` : "";
}

async function readProblem(response: Response): Promise<Partial<Problem>> {
  const contentType = response.headers.get("content-type") ?? "";
  try {
    if (contentType.includes("json")) {
      return (await response.json()) as Partial<Problem>;
    }
    const text = await response.text();
    return text ? { detail: text } : {};
  } catch {
    return {};
  }
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const method = options.method ?? "GET";
  const headers = new Headers({ Accept: "application/json" });
  const isMutation = method !== "GET";

  if (options.body !== undefined) headers.set("Content-Type", "application/json");
  if (isMutation && csrfToken) headers.set("X-CSRF-Token", csrfToken);

  let response: Response;
  try {
    response = await fetch(`${API_BASE_PATH}${path}${buildQuery(options.query)}`, {
      method,
      credentials: "include",
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal,
    });
  } catch (error) {
    throw ApiError.network(error);
  }

  if (response.status === 204) return undefined as T;

  if (!response.ok) {
    const problem = await readProblem(response);
    const error = new ApiError(response.status, problem);
    if (response.status === 401 && !options.skipAuthRedirect) unauthorizedHandler?.();
    throw error;
  }

  const text = await response.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

function segment(value: string): string {
  return encodeURIComponent(value);
}

export const api = {
  auth: {
    login: (body: LoginRequest) =>
      request<SessionPayload>("/auth/login", { method: "POST", body, skipAuthRedirect: true }),
    logout: () => request<void>("/auth/logout", { method: "POST" }),
    me: (options: { signal?: AbortSignal } = {}) =>
      request<SessionPayload>("/auth/me", { signal: options.signal, skipAuthRedirect: true }),
    changePassword: (body: { current_password: string; new_password: string }) =>
      request<void>("/auth/change-password", { method: "POST", body }),
  },
  monitors: {
    list: (query: MonitorQuery = {}) => request<{ items: Monitor[]; next_cursor?: string | null }>("/monitors", { query }),
    get: (id: string) => request<Monitor>(`/monitors/${segment(id)}`),
    create: (body: MonitorCreate) => request<Monitor>("/monitors", { method: "POST", body }),
    update: (id: string, body: MonitorUpdate) =>
      request<Monitor>(`/monitors/${segment(id)}`, { method: "PATCH", body }),
    remove: (id: string) => request<void>(`/monitors/${segment(id)}`, { method: "DELETE" }),
    check: (id: string) => request<CheckResult>(`/monitors/${segment(id)}/check`, { method: "POST" }),
    results: (id: string, query: { from?: string; to?: string; limit?: number; cursor?: string } = {}) =>
      request<{ items: CheckResult[]; next_cursor?: string | null }>(`/monitors/${segment(id)}/results`, {
        query,
      }),
    uptime: (id: string, days = 90) =>
      request<{ items: UptimeDay[] }>(`/monitors/${segment(id)}/uptime`, { query: { days } }),
    types: () => request<{ items: Descriptor[] }>("/monitor-types"),
  },
  groups: {
    list: () => request<{ items: MonitorGroup[] }>("/monitor-groups"),
    get: (id: string) => request<MonitorGroup>(`/monitor-groups/${segment(id)}`),
    create: (body: MonitorGroupCreate) =>
      request<MonitorGroup>("/monitor-groups", { method: "POST", body }),
    update: (id: string, body: MonitorGroupUpdate) =>
      request<MonitorGroup>(`/monitor-groups/${segment(id)}`, { method: "PATCH", body }),
    remove: (id: string) => request<void>(`/monitor-groups/${segment(id)}`, { method: "DELETE" }),
  },
  statusPages: {
    list: () => request<{ items: StatusPage[] }>("/status-pages"),
    get: (id: string) => request<StatusPage>(`/status-pages/${segment(id)}`),
    create: (body: StatusPageCreate) =>
      request<StatusPage>("/status-pages", { method: "POST", body }),
    update: (id: string, body: StatusPageUpdate) =>
      request<StatusPage>(`/status-pages/${segment(id)}`, { method: "PATCH", body }),
    remove: (id: string) => request<void>(`/status-pages/${segment(id)}`, { method: "DELETE" }),
    components: (id: string) =>
      request<{ items: StatusPageComponent[] }>(`/status-pages/${segment(id)}/components`),
    createComponent: (id: string, body: StatusPageComponentCreate) =>
      request<StatusPageComponent>(`/status-pages/${segment(id)}/components`, {
        method: "POST",
        body,
      }),
    updateComponent: (id: string, componentId: string, body: StatusPageComponentUpdate) =>
      request<StatusPageComponent>(
        `/status-pages/${segment(id)}/components/${segment(componentId)}`,
        { method: "PATCH", body },
      ),
    removeComponent: (id: string, componentId: string) =>
      request<void>(`/status-pages/${segment(id)}/components/${segment(componentId)}`, {
        method: "DELETE",
      }),
  },
  users: {
    list: (query: PageQuery = {}) =>
      request<{ items: User[]; next_cursor?: string | null }>("/users", { query }),
    get: (id: string) => request<User>(`/users/${segment(id)}`),
    create: (body: UserCreate) => request<User>("/users", { method: "POST", body }),
    update: (id: string, body: UserUpdate) =>
      request<User>(`/users/${segment(id)}`, { method: "PATCH", body }),
    remove: (id: string) => request<void>(`/users/${segment(id)}`, { method: "DELETE" }),
  },
  roles: {
    list: () => request<{ items: Role[] }>("/roles"),
  },
  tokens: {
    list: () => request<{ items: APIToken[] }>("/api-tokens"),
    create: (body: { name: string; scopes?: string[]; expires_at?: string | null }) =>
      request<APITokenCreated>("/api-tokens", { method: "POST", body }),
    revoke: (id: string) => request<void>(`/api-tokens/${segment(id)}`, { method: "DELETE" }),
  },
  audit: {
    list: (query: PageQuery = {}) =>
      request<{ items: AuditLog[]; next_cursor?: string | null }>("/audit-logs", { query }),
  },
  settings: {
    get: () => request<WorkspaceSettings>("/settings"),
    update: (body: SettingsUpdate) =>
      request<WorkspaceSettings>("/settings", { method: "PATCH", body }),
  },
};
