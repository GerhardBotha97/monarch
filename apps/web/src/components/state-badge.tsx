import type * as React from "react";
import { Badge } from "./ui/badge";

type BadgeVariant = React.ComponentProps<typeof Badge>["variant"];

const stateMap: Record<string, { label: string; variant: BadgeVariant }> = {
  enabled: { label: "Enabled", variant: "success" },
  disabled: { label: "Disabled", variant: "muted" },
  archived: { label: "Archived", variant: "outline" },
  unknown: { label: "Unknown", variant: "muted" },
  reported_installed: { label: "Reported installed", variant: "info" },
  verified_installed: { label: "Verified installed", variant: "success" },
  not_installed: { label: "Not installed", variant: "warning" },
  unverified: { label: "Unverified", variant: "muted" },
  verified: { label: "Verified", variant: "success" },
  rejected: { label: "Rejected", variant: "danger" },
  update_available: { label: "Update available", variant: "warning" },
  healthy: { label: "Healthy", variant: "success" },
  degraded: { label: "Degraded", variant: "warning" },
  unavailable: { label: "Unavailable", variant: "danger" },
  success: { label: "Success", variant: "success" },
  failure: { label: "Failure", variant: "danger" },
  queued: { label: "Queued", variant: "muted" },
  running: { label: "Running", variant: "info" },
  completed: { label: "Completed", variant: "success" },
  failed: { label: "Failed", variant: "danger" },
  cancelled: { label: "Cancelled", variant: "warning" },
  active: { label: "Active", variant: "success" },
  inactive: { label: "Inactive", variant: "muted" },
  approved: { label: "Approved", variant: "success" },
  draft: { label: "Draft", variant: "warning" },
  expired: { label: "Expired", variant: "muted" },
  delivered: { label: "Delivered", variant: "success" },
  pending: { label: "Pending", variant: "warning" },
};

export function StateBadge({ value }: { value: string }) {
  const state = stateMap[value] ?? {
    label: value.replaceAll("_", " "),
    variant: "outline" as BadgeVariant,
  };
  return <Badge variant={state.variant}>{state.label}</Badge>;
}
