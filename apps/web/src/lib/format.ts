const dateTimeFormatter = new Intl.DateTimeFormat("en-GB", {
  year: "numeric",
  month: "short",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
  timeZone: "UTC",
  timeZoneName: "short",
});

const dateFormatter = new Intl.DateTimeFormat("en-GB", {
  day: "2-digit",
  month: "short",
  year: "numeric",
  timeZone: "UTC",
});

const shortDateFormatter = new Intl.DateTimeFormat("en-GB", {
  day: "2-digit",
  month: "short",
  timeZone: "UTC",
});

export function formatUTC(value: string | null | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return dateTimeFormatter.format(date);
}

export function formatDateUTC(value: string | null | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return dateFormatter.format(date);
}

export function formatShortDateUTC(value: string): string {
  const date = new Date(`${value}T00:00:00Z`);
  if (Number.isNaN(date.getTime())) return value;
  return shortDateFormatter.format(date);
}

export function formatRelative(value: string | null | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const seconds = Math.round((date.getTime() - Date.now()) / 1000);
  const absolute = Math.abs(seconds);

  const units: Array<[Intl.RelativeTimeFormatUnit, number]> = [
    ["year", 60 * 60 * 24 * 365],
    ["month", 60 * 60 * 24 * 30],
    ["day", 60 * 60 * 24],
    ["hour", 60 * 60],
    ["minute", 60],
    ["second", 1],
  ];
  const formatter = new Intl.RelativeTimeFormat("en", { numeric: "auto" });
  for (const [unit, unitSeconds] of units) {
    if (absolute >= unitSeconds || unit === "second") {
      return formatter.format(Math.round(seconds / unitSeconds), unit);
    }
  }
  return "just now";
}

export function formatUptime(seconds: number): string {
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  const remainingMinutes = minutes % 60;
  if (hours < 24) return `${hours}h ${remainingMinutes}m`;
  const days = Math.floor(hours / 24);
  return `${days}d ${hours % 24}h`;
}

export function humanizeAction(action: string): string {
  const known: Record<string, string> = {
    "auth.login": "Sign-in",
    "auth.logout": "Sign-out",
    "auth.session.rejected": "Session rejected",
    "auth.session.revoked": "Session revoked",
    "auth.password.changed": "Password changed",
    "user.bootstrap": "Bootstrap administrator",
    "tool.registered": "Tool registered",
    "tool.updated": "Tool metadata updated",
    "tool.enabled": "Integration enabled",
    "tool.disabled": "Integration disabled",
    "tool.archived": "Tool archived",
    "tool.version.registered": "Version registered",
    "policy.denied": "Authorization denied",
    "user.created": "User created",
    "user.updated": "User updated",
    "user.password.reset": "Password reset",
    "user.oidc.created": "SSO user provisioned",
    "auth.mfa.setup": "MFA setup started",
    "auth.mfa.enabled": "MFA enabled",
    "auth.mfa.disabled": "MFA disabled",
    "service_account.created": "Service account created",
    "service_account.updated": "Service account updated",
    "api_key.created": "API key created",
    "api_key.revoked": "API key revoked",
    "api_key.rotated": "API key rotated",
    "run.created": "Run queued",
    "run.completed": "Run completed",
    "run.failed": "Run failed",
    "run.cancelled": "Run cancelled",
    "run.retrying": "Run retrying",
    "report.imported": "Report imported",
    "policy.created": "Policy created",
    "policy.updated": "Policy version created",
    "allowlist.created": "Allowlist created",
    "allowlist.updated": "Allowlist updated",
    "allowlist.deleted": "Allowlist deleted",
    "engagement.created": "Engagement created",
    "engagement.updated": "Engagement updated",
    "settings.updated": "Settings updated",
    "notification.created": "Notification channel created",
    "notification.updated": "Notification channel updated",
    "notification.deleted": "Notification channel deleted",
  };
  return known[action] ?? action;
}
