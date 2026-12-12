import { Crown, Loader2 } from "lucide-react";

export function Splash({ label = "Establishing secure session…" }: { label?: string }) {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-6">
      <div className="relative flex size-14 items-center justify-center rounded-2xl border border-amber-400/25 bg-amber-400/10 shadow-[0_0_60px_-15px_rgba(251,191,36,0.6)]">
        <Crown className="size-7 text-amber-300" strokeWidth={1.75} />
      </div>
      <div className="text-center">
        <p className="text-sm font-semibold tracking-[0.24em] text-zinc-100">MONARCH</p>
        <div className="mt-3 flex items-center justify-center gap-2 text-xs text-zinc-500">
          <Loader2 className="size-3.5 animate-spin" />
          {label}
        </div>
      </div>
    </div>
  );
}
