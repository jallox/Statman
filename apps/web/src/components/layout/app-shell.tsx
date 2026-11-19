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

function NavGroup({
  items,
  label,
  onNavigate,
}: {
  items: NavItem[];
  label: string;
  onNavigate: () => void;
}) {
  const { t } = useI18n();
  const { hasPermission } = useAuth();
  const visible = items.filter((item) => !item.permission || hasPermission(item.permission));
  if (visible.length === 0) return null;

  return (
    <div className="mb-5">
      <p className="label-ui mb-1.5 px-3">{label}</p>
      <nav aria-label={label} className="flex flex-col">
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
                  "flex items-center gap-2.5 border-l-2 px-3 py-1.5 text-[13px] font-medium transition-colors",
                  isActive
                    ? "border-sky-600 bg-slate-100 text-slate-900"
                    : "border-transparent text-slate-600 hover:bg-slate-50 hover:text-slate-900",
                )
              }
            >
              <Icon aria-hidden="true" className="size-4 shrink-0 text-slate-400" />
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
    <div className="min-h-dvh bg-slate-50">
      <a
        href="#main-content"
        className="sr-only border border-slate-300 bg-white px-3 py-2 text-[13px] font-medium text-slate-900 focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50"
      >
        {t("nav.skipToContent")}
      </a>

      <div className="flex min-h-dvh w-full">
        <aside className="hidden w-56 shrink-0 flex-col border-r border-slate-200 bg-white lg:flex">
          <Brand />
          <div className="flex-1 px-3 py-5">
            <NavGroup items={monitoringItems} label={t("nav.monitoring")} onNavigate={closeMenu} />
            <NavGroup items={adminItems} label={t("nav.administration")} onNavigate={closeMenu} />
          </div>
          <LanguageSelect />
        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <header className="flex h-12 items-center justify-between gap-3 border-b border-slate-200 bg-white px-4 lg:px-6">
            <div className="flex items-center gap-2 lg:hidden">
              <button
                type="button"
                onClick={() => setMenuOpen((open) => !open)}
                className="border border-slate-300 p-1.5 text-slate-700 hover:bg-slate-50"
                aria-expanded={menuOpen}
                aria-label={menuOpen ? t("nav.closeMenu") : t("nav.openMenu")}
              >
                {menuOpen ? (
                  <X aria-hidden="true" className="size-4" />
                ) : (
                  <Menu aria-hidden="true" className="size-4" />
                )}
              </button>
              <Brand compact />
            </div>

            <p className="hidden text-[13px] text-slate-500 lg:block">{t("nav.console")}</p>

            <div className="ml-auto flex items-center gap-3">
              <div className="hidden text-right sm:block">
                <p className="text-[13px] font-medium text-slate-900">{user?.name}</p>
                <p className="meta-text">
                  {user?.email}
                  {role ? ` · ${role}` : ""}
                </p>
              </div>
              <button
                type="button"
                onClick={() => void logout().then(() => navigate("/login"))}
                className="inline-flex items-center gap-1.5 border border-slate-300 px-2.5 py-1 text-[13px] font-medium text-slate-600 hover:bg-slate-50"
              >
                <LogOut aria-hidden="true" className="size-3.5" />
                {t("nav.signOut")}
              </button>
            </div>
          </header>

          {menuOpen ? (
            <div className="border-b border-slate-200 bg-white px-3 py-4 lg:hidden">
              <NavGroup items={monitoringItems} label={t("nav.monitoring")} onNavigate={closeMenu} />
              <NavGroup items={adminItems} label={t("nav.administration")} onNavigate={closeMenu} />
              <div className="border-t border-slate-200 pt-3">
                <LanguageSelect />
              </div>
            </div>
          ) : null}

          <main id="main-content" className="min-w-0 flex-1 px-4 py-5 lg:px-6">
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
    <div
      className={cn(
        "flex items-center gap-2.5 border-b border-slate-200",
        compact ? "px-0 py-1.5" : "px-4 py-3.5",
      )}
    >
      <span className="flex size-8 items-center justify-center border border-slate-300 bg-white font-mono text-xs font-semibold text-slate-700">
        SM
      </span>
      <div className="min-w-0">
        <p className="text-sm font-semibold text-slate-900">{t("app.name")}</p>
        {!compact ? <p className="meta-text truncate">{t("app.tagline")}</p> : null}
      </div>
    </div>
  );
}

function LanguageSelect() {
  const { t, locale, setLocale } = useI18n();
  return (
    <label className="block border-t border-slate-200 px-4 py-3">
      <span className="label-ui">{t("nav.language")}</span>
      <select
        value={locale}
        onChange={(event) => setLocale(event.target.value === "es" ? "es" : "en")}
        className="mt-1.5 block w-full border border-slate-300 bg-white px-2 py-1.5 text-[13px] text-slate-900"
      >
        <option value="en">{t("common.languageEnglish")}</option>
        <option value="es">{t("common.languageSpanish")}</option>
      </select>
    </label>
  );
}
