import type * as React from "react";
import { cn } from "../../lib/utils";

export function Field({
  label,
  required,
  hint,
  children,
  className,
}: {
  label: string;
  required?: boolean;
  hint?: string;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("space-y-1.5", className)}>
      <label className="text-[11px] font-medium uppercase tracking-[0.12em] text-zinc-500">
        {label}
        {required ? <span className="ml-1 text-amber-400">*</span> : null}
      </label>
      {children}
      {hint ? <p className="text-[10px] leading-relaxed text-zinc-600">{hint}</p> : null}
    </div>
  );
}
