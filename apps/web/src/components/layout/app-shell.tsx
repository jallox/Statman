import {
  Activity,
  Boxes,
  FileClock,
  Globe2,
  LayoutDashboard,
  LogOut,
  Menu,
  Settings,
  Users,
  X,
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

const monitoringItems: NavItem[] = [
  { to: "/", labelKey: "nav.overview", icon: LayoutDashboard, permission: "monitor:read", end: true },
  { to: "/monitors", labelKey: "nav.monitors", icon: Activity, permission: "monitor:read" },
  { to: "/groups", labelKey: "nav.groups", icon: Boxes, permission: "group:read" },
  { to: "/status-pages", labelKey: "nav.statusPages", icon: Globe2, permission: "statuspage:read" },
];

const adminItems: NavItem[] = [
  { to: "/users", labelKey: "nav.users", icon: Users, permission: "user:read" },
  { to: "/audit", labelKey: "nav.audit", icon: FileClock, permission: "audit:read" },
  { to: "/settings", labelKey: "nav.settings", icon: Settings, permission: "settings:read" },
];

function NavGroup({ items, label, onNavigate }: { items: NavItem[]; label: string; onNavigate: () => void }) {
  const { t } = useI18n();
  const { hasPermission } = useAuth();
  const visible = items.filter((item) => !item.permission || hasPermission(item.permission));
  if (visible.length === 0) return null;

  return (
    <div className="mb-6">
      <p className="label-mono mb-2 px-3">{label}</p>
      <nav aria-label={t("nav.main")} className="flex flex-col">
        {visible.map((item) => {
          const Icon = item.icon;
          return (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              onClick={onNavigate}
              className={({ isActive }) =>
                cn(
                  "flex items-center gap-3 border-l-2 px-3 py-2 font-mono text-xs font-medium uppercase tracking-wider transition-colors",
                  isActive
                    ? "border-sky-500 bg-slate-900 text-white"
                    : "border-transparent text-slate-600 hover:border-slate-300 hover:bg-slate-100 hover:text-slate-900",
                )
              }
            >
              <Icon aria-hidden="true" className="h-4 w-4 shrink-0" />
              {t(item.labelKey)}
            </NavLink>
          );
        })}
      </nav>
    </div>
  );
}

export function AppShell() {
  const { t } = useI18n();
  const { user, role, logout } = useAuth();
  const [menuOpen, setMenuOpen] = useState(false);
  const navigate = useNavigate();
  const closeMenu = () => setMenuOpen(false);

  return (
    <div className="min-h-screen bg-slate-100">
      <a
        href="#main-content"
        className="sr-only border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-900 focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50"
      >
        {t("nav.main")}
      </a>

      <div className="mx-auto flex min-h-screen max-w-[1680px]">
        <aside className="hidden w-60 shrink-0 flex-col border-r border-slate-200 bg-white lg:flex">
          <Brand />
          <div className="flex-1 px-3 py-6">
            <NavGroup items={monitoringItems} label="Monitoring" onNavigate={closeMenu} />
            <NavGroup items={adminItems} label="Administration" onNavigate={closeMenu} />
          </div>
          <LanguageSelect />
          <div className="border-t border-slate-200 px-4 py-3">
            <p className="tech-meta">BUILD · MVP</p>
            <p className="tech-meta">REGION · LOCAL</p>
          </div>
        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <header className="flex h-14 items-center justify-between gap-3 border-b border-slate-200 bg-white px-4 lg:px-8">
            <div className="flex items-center gap-3 lg:hidden">
              <button
                type="button"
                onClick={() => setMenuOpen((open) => !open)}
                className="border border-slate-300 p-2 text-slate-700 hover:bg-slate-100"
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

            <div className="hidden items-center gap-3 lg:flex">
              <span className="h-2 w-2 bg-sky-600" aria-hidden="true" />
              <p className="label-mono">Operations console</p>
            </div>

            <div className="ml-auto flex items-center gap-4">
              <div className="hidden text-right sm:block">
                <p className="font-mono text-xs font-semibold uppercase tracking-wider text-slate-900">
                  {user?.name}
                </p>
                <p className="tech-meta">
                  {user?.email}
                  {role ? ` / ${role}` : ""}
                </p>
              </div>
              <button
                type="button"
                onClick={() => void logout().then(() => navigate("/login"))}
                className="inline-flex items-center gap-2 border border-slate-300 px-3 py-1.5 font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-700 hover:border-slate-400 hover:bg-slate-100"
              >
                <LogOut aria-hidden="true" className="h-3.5 w-3.5" />
                {t("nav.signOut")}
              </button>
            </div>
          </header>

          {menuOpen ? (
            <div className="border-b border-slate-200 bg-white px-3 py-4 lg:hidden">
              <NavGroup items={monitoringItems} label="Monitoring" onNavigate={closeMenu} />
              <NavGroup items={adminItems} label="Administration" onNavigate={closeMenu} />
              <div className="border-t border-slate-200 pt-3">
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
    <div className={cn("flex items-center gap-3 border-b border-slate-200", compact ? "px-0 py-2" : "px-4 py-4")}>
      <span className="flex h-9 w-9 items-center justify-center bg-sky-600 font-mono text-sm font-bold tracking-tight text-white">
        SM
      </span>
      {!compact ? (
        <div className="min-w-0">
          <p className="font-mono text-sm font-bold uppercase tracking-[0.16em] text-slate-900">
            {t("app.name")}
          </p>
          <p className="tech-meta truncate">{t("app.tagline")}</p>
        </div>
      ) : (
        <p className="font-mono text-sm font-bold uppercase tracking-[0.16em] text-slate-900">
          {t("app.name")}
        </p>
      )}
    </div>
  );
}

function LanguageSelect() {
  const { t, locale, setLocale } = useI18n();
  return (
    <label className="block border-t border-slate-200 px-4 py-3">
      <span className="label-mono">{t("nav.language")}</span>
      <select
        value={locale}
        onChange={(event) => setLocale(event.target.value === "es" ? "es" : "en")}
        className="mt-1.5 block w-full border border-slate-300 bg-white px-2 py-1.5 font-mono text-xs text-slate-900"
      >
        <option value="en">{t("common.languageEnglish")}</option>
        <option value="es">{t("common.languageSpanish")}</option>
      </select>
    </label>
  );
}
