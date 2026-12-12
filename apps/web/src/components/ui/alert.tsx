import * as React from "react";
import { AlertTriangle, CheckCircle2, Info, ShieldAlert } from "lucide-react";
import { cn } from "../../lib/utils";

const variants = {
  info: {
    className: "border-sky-400/25 bg-sky-400/10 text-sky-200",
    Icon: Info,
  },
  success: {
    className: "border-emerald-400/25 bg-emerald-400/10 text-emerald-200",
    Icon: CheckCircle2,
  },
  warning: {
    className: "border-orange-400/25 bg-orange-400/10 text-orange-200",
    Icon: AlertTriangle,
  },
  danger: {
    className: "border-red-400/25 bg-red-400/10 text-red-200",
    Icon: ShieldAlert,
  },
} as const;

export function Alert({
  variant = "info",
  title,
  children,
  className,
}: {
  variant?: keyof typeof variants;
  title?: string;
  children: React.ReactNode;
  className?: string;
}) {
  const { className: variantClass, Icon } = variants[variant];
  return (
    <div className={cn("flex gap-3 rounded-lg border px-3.5 py-3 text-sm", variantClass, className)} role="alert">
      <Icon className="mt-0.5 size-4 shrink-0" />
      <div className="space-y-1">
        {title ? <p className="font-medium">{title}</p> : null}
        <div className="leading-relaxed opacity-90">{children}</div>
      </div>
    </div>
  );
}
