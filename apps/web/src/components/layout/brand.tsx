import { Crown } from "lucide-react";
import { cn } from "../../lib/utils";

export function Brand({ collapsed = false }: { collapsed?: boolean }) {
  return (
    <div className={cn("flex items-center gap-3", collapsed && "justify-center")}>
      <div className="relative flex size-9 shrink-0 items-center justify-center rounded-lg border border-amber-400/25 bg-amber-400/10 shadow-[0_0_24px_-8px_rgba(251,191,36,0.55)]">
        <Crown className="size-5 text-amber-300" strokeWidth={1.75} />
      </div>
      {!collapsed ? (
        <div className="min-w-0">
          <p className="text-sm font-semibold tracking-[0.22em] text-zinc-50">MONARCH</p>
          <p className="text-[10px] font-medium uppercase tracking-[0.16em] text-zinc-500">
            Control Plane <span className="text-zinc-700">·</span> v0.1.1
          </p>
        </div>
      ) : null}
    </div>
  );
}
