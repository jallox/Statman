import {
  Activity,
  AlertTriangle,
  FileClock,
  Globe2,
  LayoutDashboard,
  LogOut,
  Menu,
  Settings,
  Users,
  X,
  Boxes,
} from "lucide-react";
import { useState } from "react";
import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { useAuth } from "@/lib/auth";
import { useI18n, type TranslationKey } from "@/lib/i18n";
import { cn } from "@/lib/utils";

interface NavItem {
  to: string;
  labelKey: TranslationKey;
  icon: typeof LayoutDashboard;
  permission?: string;
  end?: boolean;
}

const navItems: NavItem[] = [
  { to: "/", labelKey: "nav.overview", icon: LayoutDashboard, permission: "monitor:read", end: true },
  { to: "/monitors", labelKey: "nav.monitors", icon: Activity, permission: "monitor:read" },
  { to: "/groups", labelKey: "nav.groups", icon: Boxes, permission: "group:read" },
  { to: "/status-pages", labelKey: "nav.statusPages", icon: Globe2, permission: "statuspage:read" },
  { to: "/users", labelKey: "nav.users", icon: Users, permission: "user:read" },
  { to: "/audit", labelKey: "nav.audit", icon: FileClock, permission: "audit:read" },
  { to: "/settings", labelKey: "nav.settings", icon: Settings, permission: "settings:read" },
];

export function AppShell() {
  const { t } = useI18n();
  const { user, role, hasPermission, logout } = useAuth();
  const [menuOpen, setMenuOpen] = useState(false);
  const navigate = useNavigate();

  const visibleItems = navItems.filter((item) => !item.permission || hasPermission(item.permission));

  const navigation = (
    <nav aria-label={t("nav.main")} className="flex flex-1 flex-col gap-1">
      {visibleItems.map((item) => {
        const Icon = item.icon;
        return (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.end}
            onClick={() => setMenuOpen(false)}
            className={({ isActive }) =>
              cn(
                "flex items-center gap-3 rounded-md px-3 py-2 text-sm font-medium transition-colors",
                isActive
                  ? "bg-slate-900 text-white"
                  : "text-slate-600 hover:bg-slate-100 hover:text-slate-900",
              )
            }
          >
            <Icon aria-hidden="true" className="h-4 w-4" />
            {t(item.labelKey)}
          </NavLink>
        );
      })}
    </nav>
  );

  return (
    <div className="min-h-screen bg-slate-50">
      <a
        href="#main-content"
        className="sr-only rounded-md bg-white px-4 py-2 text-sm font-medium text-slate-900 focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50"
      >
        {t("nav.main")}
      </a>

      <div className="mx-auto flex min-h-screen max-w-[1400px]">
        <aside className="hidden w-60 shrink-0 flex-col border-r border-slate-200 bg-white px-3 py-5 lg:flex">
          <Brand />
          <div className="mt-6 flex flex-1 flex-col">{navigation}</div>
          <LanguageSelect />
        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <header className="flex items-center justify-between gap-3 border-b border-slate-200 bg-white px-4 py-3 lg:px-8">
            <div className="flex items-center gap-3 lg:hidden">
              <button
                type="button"
                onClick={() => setMenuOpen((open) => !open)}
                className="rounded-md border border-slate-300 p-2 text-slate-700 hover:bg-slate-100"
                aria-expanded={menuOpen}
                aria-label={menuOpen ? t("nav.closeMenu") : t("nav.openMenu")}
              >
                {menuOpen ? (
                  <X aria-hidden="true" className="h-4 w-4" />
                ) : (
                  <Menu aria-hidden="true" className="h-4 w-4" />
                )}
              </button>
              <Brand compact />
            </div>

            <div className="ml-auto flex items-center gap-3">
              <div className="hidden text-right sm:block">
                <p className="text-sm font-medium text-slate-900">{user?.name}</p>
                <p className="text-xs text-slate-500">
                  {user?.email}
                  {role ? ` · ${role}` : ""}
                </p>
              </div>
              <button
                type="button"
                onClick={() => void logout().then(() => navigate("/login"))}
                className="inline-flex items-center gap-2 rounded-md border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
              >
                <LogOut aria-hidden="true" className="h-3.5 w-3.5" />
                {t("nav.signOut")}
              </button>
            </div>
          </header>

          {menuOpen ? (
            <div className="border-b border-slate-200 bg-white px-3 py-3 lg:hidden">
              {navigation}
              <div className="mt-3 border-t border-slate-100 pt-3">
                <LanguageSelect />
              </div>
            </div>
          ) : null}

          <main id="main-content" className="flex-1 px-4 py-6 lg:px-8">
            <Outlet />
          </main>
        </div>
      </div>
    </div>
  );
}

function Brand({ compact = false }: { compact?: boolean }) {
  const { t } = useI18n();
  return (
    <div className="flex items-center gap-2.5">
      <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-slate-900 text-white">
        <AlertTriangle aria-hidden="true" className="h-5 w-5" />
      </span>
      <div>
        <p className="text-sm font-semibold tracking-tight text-slate-900">{t("app.name")}</p>
        {!compact ? <p className="text-xs text-slate-500">{t("app.tagline")}</p> : null}
      </div>
    </div>
  );
}

function LanguageSelect() {
  const { t, locale, setLocale } = useI18n();
  return (
    <label className="mt-4 block text-xs font-medium text-slate-500">
      {t("nav.language")}
      <select
        value={locale}
        onChange={(event) => setLocale(event.target.value === "es" ? "es" : "en")}
        className="mt-1 block w-full rounded-md border border-slate-300 bg-white px-2 py-1.5 text-sm text-slate-900"
      >
        <option value="en">{t("common.languageEnglish")}</option>
        <option value="es">{t("common.languageSpanish")}</option>
      </select>
    </label>
  );
}
