import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  type ReactNode,
} from "react";
import { Navigate, useLocation } from "react-router-dom";
import { ApiError, api, setCsrfToken, setUnauthorizedHandler, type SessionPayload } from "./api";
import { useI18n } from "./i18n";

export interface AuthContextValue {
  user: SessionPayload["user"] | null;
  role: string | null;
  permissions: string[] | null;
  csrfToken: string | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
  hasPermission: (permission: string) => boolean;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export const AUTH_QUERY_KEY = ["auth", "me"] as const;

function extractRole(session: SessionPayload | null | undefined): string | null {
  if (!session?.role) return null;
  if (typeof session.role === "string") return session.role;
  return session.role.name ?? null;
}

function extractPermissions(session: SessionPayload | null | undefined): string[] | null {
  if (Array.isArray(session?.permissions)) return session.permissions;
  if (session?.role && typeof session.role === "object" && Array.isArray(session.role.permissions)) {
    return session.role.permissions;
  }
  return null;
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();

  const sessionQuery = useQuery({
    queryKey: AUTH_QUERY_KEY,
    queryFn: ({ signal }) => api.auth.me({ signal }),
    retry: false,
    staleTime: 60_000,
  });

  const session = sessionQuery.data ?? null;

  useEffect(() => {
    if (session) setCsrfToken(session.csrf_token);
  }, [session]);

  useEffect(() => {
    setUnauthorizedHandler(() => {
      setCsrfToken(null);
      queryClient.setQueryData(AUTH_QUERY_KEY, null);
      queryClient.removeQueries({
        predicate: (query) => query.queryKey[0] !== "auth",
      });
    });
    return () => setUnauthorizedHandler(null);
  }, [queryClient]);

  const login = useCallback(
    async (email: string, password: string) => {
      const payload = await api.auth.login({ email, password });
      setCsrfToken(payload.csrf_token);
      queryClient.setQueryData(AUTH_QUERY_KEY, payload);
      await queryClient.invalidateQueries({ queryKey: AUTH_QUERY_KEY });
    },
    [queryClient],
  );

  const logout = useCallback(async () => {
    try {
      await api.auth.logout();
    } catch {
      // The local session is cleared even if the server cannot be reached.
    } finally {
      setCsrfToken(null);
      queryClient.setQueryData(AUTH_QUERY_KEY, null);
      queryClient.removeQueries({
        predicate: (query) => query.queryKey[0] !== "auth",
      });
    }
  }, [queryClient]);

  const refresh = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: AUTH_QUERY_KEY });
  }, [queryClient]);

  const permissions = extractPermissions(session);
  const role = extractRole(session);

  const hasPermission = useCallback(
    (permission: string) => {
      if (!permissions) return true;
      return permissions.includes("*") || permissions.includes(permission);
    },
    [permissions],
  );

  const value = useMemo<AuthContextValue>(
    () => ({
      user: session?.user ?? null,
      role,
      permissions,
      csrfToken: session?.csrf_token ?? null,
      isAuthenticated: Boolean(session?.user),
      isLoading: sessionQuery.isLoading,
      login,
      logout,
      refresh,
      hasPermission,
    }),
    [session, role, permissions, sessionQuery.isLoading, login, logout, refresh, hasPermission],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);
  if (!context) throw new Error("useAuth must be used within AuthProvider");
  return context;
}

export function FullPageLoader() {
  const { t } = useI18n();
  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-50" role="status">
      <div className="flex items-center gap-3 text-sm text-slate-500">
        <span className="h-5 w-5 animate-spin rounded-full border-2 border-slate-300 border-t-slate-700" />
        {t("common.loading")}
      </div>
    </div>
  );
}

export function ForbiddenPage() {
  const { t } = useI18n();
  return (
    <div className="mx-auto max-w-lg py-16 text-center">
      <h1 className="text-2xl font-semibold text-slate-900">{t("forbidden.title")}</h1>
      <p className="mt-2 text-sm text-slate-600">{t("forbidden.body")}</p>
      <a
        href="/"
        className="mt-6 inline-flex rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800"
      >
        {t("common.navigateHome")}
      </a>
    </div>
  );
}

export function ProtectedRoute({
  permission,
  children,
}: {
  permission?: string;
  children: ReactNode;
}) {
  const { isAuthenticated, isLoading, hasPermission } = useAuth();
  const location = useLocation();

  if (isLoading) return <FullPageLoader />;
  if (!isAuthenticated) {
    return (
      <Navigate
        to="/login"
        replace
        state={{ from: `${location.pathname}${location.search}` }}
      />
    );
  }
  if (permission && !hasPermission(permission)) return <ForbiddenPage />;
  return <>{children}</>;
}

export function LoginRedirect() {
  const { isAuthenticated, isLoading } = useAuth();
  const location = useLocation();
  const state = location.state as { from?: string } | null;

  if (isLoading) return <FullPageLoader />;
  if (isAuthenticated) {
    const target = state?.from && state.from !== "/login" ? state.from : "/";
    return <Navigate to={target} replace />;
  }
  return null;
}

export { ApiError };
