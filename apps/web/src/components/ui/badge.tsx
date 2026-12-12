import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "../../lib/utils";

const badgeVariants = cva(
  "inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[11px] font-medium leading-4",
  {
    variants: {
      variant: {
        default: "border-amber-400/25 bg-amber-400/10 text-amber-200",
        success: "border-emerald-400/25 bg-emerald-400/10 text-emerald-300",
        info: "border-sky-400/25 bg-sky-400/10 text-sky-300",
        warning: "border-orange-400/25 bg-orange-400/10 text-orange-300",
        danger: "border-red-400/25 bg-red-400/10 text-red-300",
        muted: "border-zinc-700 bg-zinc-800/60 text-zinc-400",
        outline: "border-zinc-700 bg-transparent text-zinc-300",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  },
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}
