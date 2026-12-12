import type * as React from "react";
import { Sidebar } from "./sidebar";
import { Topbar } from "./topbar";
import { useUIStore } from "../../stores/ui";
import { cn } from "../../lib/utils";

export function AppShell({ children }: { children: React.ReactNode }) {
  const sidebarCollapsed = useUIStore((state) => state.sidebarCollapsed);

  return (
    <div className="min-h-screen">
      <Sidebar />
      <div
        className={cn(
          "min-h-screen transition-[padding] duration-200",
          sidebarCollapsed ? "lg:pl-[4.5rem]" : "lg:pl-64",
        )}
      >
        <Topbar />
        <main className="mx-auto w-full max-w-7xl px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
          {children}
        </main>
      </div>
    </div>
  );
}
