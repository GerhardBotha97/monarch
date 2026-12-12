import * as React from "react";
import { cn } from "../../lib/utils";

export const Checkbox = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  ({ className, ...props }, ref) => (
    <input
      ref={ref}
      type="checkbox"
      className={cn(
        "size-4 rounded border-zinc-600 bg-zinc-900 text-amber-400 accent-amber-400 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-400/70",
        className,
      )}
      {...props}
    />
  ),
);
Checkbox.displayName = "Checkbox";
