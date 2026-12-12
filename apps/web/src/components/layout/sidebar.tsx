import { useEffect } from "react";
import { NavLink, useLocation } from "react-router-dom";
import {
  Activity,
  Boxes,
  FileText,
  FlaskConical,
  KeyRound,
  LayoutDashboard,
  ListChecks,
  PlayCircle,
  ScrollText,
  ServerCog,
  Settings2,
  ShieldCheck,
  Users,
  X,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { cn } from "../../lib/utils";
import { useUIStore } from "../../stores/ui";
import { useAuth } from "../../features/auth/useAuth";
import { Brand } from "./brand";

type NavItem = {
  label: string;
  to: string;
  icon: LucideIcon;
  permission?: string;
  anyPermissions?: string[];
};

const operationsNav: NavItem[] = [
  { label: "Overview", to: "/", icon: LayoutDashboard },
  { label: "Tool Registry", to: "/tools", icon: Boxes },
  { label: "Runs", to: "/runs", icon: PlayCircle, permission: "runs:read" },
  { label: "Lab", to: "/lab", icon: FlaskConical, permission: "runs:execute" },
  { label: "Reports", to: "/reports", icon: FileText, permission: "reports:read" },
  { label: "Engagements", to: "/engagements", icon: ShieldCheck },
  { label: "Policies & Allowlists", to: "/policies", icon: ListChecks },
];

const administrationNav: NavItem[] = [
  { label: "Users & Roles", to: "/users", icon: Users, permission: "users:manage" },
  { label: "Service Accounts", to: "/service-accounts", icon: ServerCog, permission: "service_accounts:manage" },
  { label: "API Keys", to: "/api-keys", icon: KeyRound, anyPermissions: ["apikeys:manage", "apikeys:create"] },
  { label: "Audit Logs", to: "/audit", icon: ScrollText, permission: "audit:read" },
  { label: "Settings", to: "/settings", icon: Settings2, permission: "settings:manage" },
  { label: "System", to: "/system", icon: Activity },
];

export function Sidebar() {
  const { sidebarCollapsed, mobileNavOpen, setMobileNav } = useUIStore();
  const { can, user, workspace } = useAuth();
  const location = useLocation();

  useEffect(() => {
    setMobileNav(false);
  }, [location.pathname, setMobileNav]);

  return (
    <>
      {mobileNavOpen ? (
        <button
          type="button"
          aria-label="Close navigation"
          className="fixed inset-0 z-40 bg-black/70 backdrop-blur-sm lg:hidden"
          onClick={() => setMobileNav(false)}
        />
      ) : null}

      <aside
        className={cn(
          "fixed inset-y-0 left-0 z-50 flex flex-col border-r border-zinc-800/80 bg-zinc-950/95 backdrop-blur transition-[width,transform] duration-200",
          sidebarCollapsed ? "w-[4.5rem]" : "w-64",
          mobileNavOpen ? "translate-x-0" : "-translate-x-full lg:translate-x-0",
        )}
      >
        <div className="flex h-16 items-center justify-between border-b border-zinc-800/70 px-4">
          <Brand collapsed={sidebarCollapsed} />
          <button
            type="button"
            className="focus-ring rounded-md p-1.5 text-zinc-500 hover:bg-zinc-800 hover:text-zinc-200 lg:hidden"
            onClick={() => setMobileNav(false)}
            aria-label="Close navigation"
          >
            <X className="size-4" />
          </button>
        </div>

        <nav className="flex-1 space-y-6 overflow-y-auto px-3 py-5">
          <div className="space-y-1">
            {!sidebarCollapsed ? (
              <p className="px-2 pb-1.5 text-[10px] font-semibold uppercase tracking-[0.18em] text-zinc-600">
                Operations
              </p>
            ) : null}
            {operationsNav.map((item) =>
              !canAccess(item, can) ? null : (
                <SidebarLink key={item.to} item={item} collapsed={sidebarCollapsed} />
              ),
            )}
          </div>

          <div className="space-y-1">
            {!sidebarCollapsed ? (
              <p className="px-2 pb-1.5 text-[10px] font-semibold uppercase tracking-[0.18em] text-zinc-600">
                Administration
              </p>
            ) : null}
            {administrationNav.map((item) =>
              !canAccess(item, can) ? null : (
                <SidebarLink key={item.to} item={item} collapsed={sidebarCollapsed} />
              ),
            )}
          </div>
        </nav>

        <div className="border-t border-zinc-800/70 p-3">
          {!sidebarCollapsed ? (
            <div className="rounded-lg border border-zinc-800/80 bg-zinc-900/50 p-3">
              <p className="text-[10px] font-semibold uppercase tracking-[0.18em] text-zinc-600">
                Workspace
              </p>
              <p className="mt-1 truncate text-xs font-medium text-zinc-300">
                {workspace?.name ?? "Default Workspace"}
              </p>
              <div className="mt-3 flex items-center gap-2 border-t border-zinc-800/70 pt-3">
                <div className="flex size-7 shrink-0 items-center justify-center rounded-full bg-amber-400/15 text-[11px] font-semibold text-amber-200">
                  {(user?.display_name ?? "M").slice(0, 1).toUpperCase()}
                </div>
                <div className="min-w-0">
                  <p className="truncate text-xs font-medium text-zinc-300">{user?.display_name}</p>
                  <p className="truncate text-[10px] text-zinc-500">{user?.email}</p>
                </div>
              </div>
            </div>
          ) : (
            <div className="flex justify-center">
              <div
                title={user?.email}
                className="flex size-8 items-center justify-center rounded-full bg-amber-400/15 text-xs font-semibold text-amber-200"
              >
                {(user?.display_name ?? "M").slice(0, 1).toUpperCase()}
              </div>
            </div>
          )}
        </div>
      </aside>
    </>
  );
}

function canAccess(item: NavItem, can: (permission: string) => boolean): boolean {
  if (item.permission) return can(item.permission);
  if (item.anyPermissions) return item.anyPermissions.some((permission) => can(permission));
  return true;
}

function SidebarLink({ item, collapsed }: { item: NavItem; collapsed: boolean }) {
  return (
    <NavLink
      to={item.to}
      end={item.to === "/"}
      title={collapsed ? item.label : undefined}
      className={({ isActive }) =>
        cn(
          "group flex items-center gap-3 rounded-lg px-2.5 py-2 text-sm transition-colors",
          collapsed && "justify-center px-0",
          isActive
            ? "bg-amber-400/10 font-medium text-amber-200"
            : "text-zinc-400 hover:bg-zinc-800/60 hover:text-zinc-100",
        )
      }
    >
      {({ isActive }) => (
        <>
          <item.icon className={cn("size-[18px] shrink-0", isActive && "text-amber-300")} />
          {!collapsed ? (
            <>
              <span className="flex-1">{item.label}</span>
              {isActive ? <span className="size-1.5 rounded-full bg-amber-300" /> : null}
            </>
          ) : null}
        </>
      )}
    </NavLink>
  );
}
