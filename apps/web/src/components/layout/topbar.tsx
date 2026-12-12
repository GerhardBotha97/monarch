import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useLocation, useNavigate } from "react-router-dom";
import {
  ChevronDown,
  LogOut,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Radio,
} from "lucide-react";
import { fetchReadiness } from "../../features/platform/api";
import { useAuth } from "../../features/auth/useAuth";
import { logout } from "../../features/auth/api";
import { useUIStore } from "../../stores/ui";
import { cn } from "../../lib/utils";
import { Badge } from "../ui/badge";
import { Button } from "../ui/button";

const titleByPath: Array<[string, string]> = [
  ["/tools", "Tool Registry"],
  ["/runs", "Runs"],
  ["/lab", "Lab"],
  ["/reports", "Reports"],
  ["/engagements", "Engagements"],
  ["/policies", "Policies & Allowlists"],
  ["/users", "Users & Roles"],
  ["/service-accounts", "Service Accounts"],
  ["/api-keys", "API Keys"],
  ["/audit", "Audit Logs"],
  ["/settings", "Settings"],
  ["/system", "System"],
  ["/", "Overview"],
];

function pageTitle(pathname: string): string {
  for (const [path, title] of titleByPath) {
    if (path === "/" ? pathname === "/" : pathname.startsWith(path)) {
      return title;
    }
  }
  return "Monarch";
}

export function Topbar() {
  const { sidebarCollapsed, toggleSidebar, setMobileNav } = useUIStore();
  const { user, identity } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const readiness = useQuery({
    queryKey: ["readiness"],
    queryFn: fetchReadiness,
    refetchInterval: 30_000,
    retry: false,
    staleTime: 10_000,
  });

  const logoutMutation = useMutation({
    mutationFn: logout,
    onSettled: () => {
      queryClient.clear();
      navigate("/login", { replace: true });
    },
  });

  const operational = readiness.data?.status === "ready";
  const degraded = readiness.isError || (readiness.data && readiness.data.status !== "ready");
  const stateLabel = readiness.isLoading ? "Checking" : operational ? "Operational" : degraded ? "Degraded" : "Unknown";

  return (
    <header className="sticky top-0 z-30 flex h-16 items-center justify-between border-b border-zinc-800/70 bg-zinc-950/80 px-4 backdrop-blur-md sm:px-6">
      <div className="flex items-center gap-3">
        <Button
          variant="ghost"
          size="icon"
          className="lg:hidden"
          onClick={() => setMobileNav(true)}
          aria-label="Open navigation"
        >
          <Menu />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="hidden lg:inline-flex"
          onClick={toggleSidebar}
          aria-label={sidebarCollapsed ? "Expand sidebar" : "Collapse sidebar"}
        >
          {sidebarCollapsed ? <PanelLeftOpen /> : <PanelLeftClose />}
        </Button>
        <div className="hidden items-center gap-2 text-xs text-zinc-500 sm:flex">
          <span className="font-medium uppercase tracking-[0.16em] text-zinc-600">Monarch</span>
          <span className="text-zinc-700">/</span>
          <span className="text-zinc-300">{pageTitle(location.pathname)}</span>
        </div>
      </div>

      <div className="flex items-center gap-2 sm:gap-3">
        <Badge variant={operational ? "success" : degraded ? "warning" : "muted"} className="hidden sm:inline-flex">
          <span
            className={cn(
              "size-1.5 rounded-full",
              operational ? "bg-emerald-400" : degraded ? "bg-orange-400" : "bg-zinc-500",
            )}
          />
          {stateLabel}
        </Badge>
        <div className="hidden items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-zinc-600 md:flex">
          <Radio className="size-3.5" />
          UTC
        </div>

        <details className="group relative">
          <summary className="focus-ring flex cursor-pointer list-none items-center gap-2 rounded-lg border border-zinc-800/80 bg-zinc-900/60 py-1.5 pl-1.5 pr-2.5 text-xs text-zinc-300 transition-colors hover:border-zinc-700 hover:bg-zinc-800/70 [&::-webkit-details-marker]:hidden">
            <span className="flex size-6 items-center justify-center rounded-md bg-amber-400/15 text-[11px] font-semibold text-amber-200">
              {(user?.display_name ?? "M").slice(0, 1).toUpperCase()}
            </span>
            <span className="hidden max-w-36 truncate sm:block">{user?.display_name ?? "Administrator"}</span>
            <ChevronDown className="size-3.5 text-zinc-500 transition-transform group-open:rotate-180" />
          </summary>
          <div className="absolute right-0 mt-2 w-64 overflow-hidden rounded-xl border border-zinc-800 bg-zinc-950 shadow-2xl shadow-black/50">
            <div className="border-b border-zinc-800/80 px-4 py-3">
              <p className="truncate text-sm font-medium text-zinc-100">{user?.display_name}</p>
              <p className="truncate text-xs text-zinc-500">{user?.email}</p>
              <div className="mt-2 flex flex-wrap gap-1">
                {identity?.roles.map((role) => (
                  <Badge key={role} variant="outline" className="capitalize">
                    {role.replaceAll("_", " ")}
                  </Badge>
                ))}
              </div>
            </div>
            <button
              type="button"
              className="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-zinc-300 transition-colors hover:bg-zinc-900 hover:text-zinc-100"
              onClick={() => logoutMutation.mutate()}
              disabled={logoutMutation.isPending}
            >
              <LogOut className="size-4" />
              {logoutMutation.isPending ? "Signing out…" : "Sign out"}
            </button>
          </div>
        </details>
      </div>
    </header>
  );
}
