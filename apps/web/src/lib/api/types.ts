import { ApiError, type Schemas } from "./client";

export type Problem = Schemas["Problem"];

export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const response = await fetch(path, { credentials: "same-origin", ...init, headers });
  if (!response.ok) {
    let problem: Problem | undefined;
    try {
      const body = await response.json();
      if (body && typeof body === "object" && "title" in body && "status" in body) {
        problem = body as Problem;
      }
    } catch {
      // ignore non-JSON error bodies
    }
    throw new ApiError(response.status, problem, response.headers.get("X-Request-ID") ?? undefined);
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return response.json() as Promise<T>;
}

export function jsonBody(value: unknown): RequestInit {
  return { method: "POST", body: JSON.stringify(value) };
}

export type Role = {
  id: string;
  key: string;
  name: string;
  description: string;
  permissions: string[];
};

export type UserSummary = {
  id: string;
  workspace_id: string;
  email: string;
  display_name: string;
  is_active: boolean;
  mfa_enabled: boolean;
  last_login_at: string | null;
  created_at: string;
  updated_at: string;
  roles: string[];
};

export type ServiceAccount = {
  id: string;
  workspace_id: string;
  name: string;
  description: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
};

export type APIKey = {
  id: string;
  workspace_id: string;
  service_account_id: string | null;
  service_account_name: string | null;
  user_id: string | null;
  name: string;
  key_prefix: string;
  scopes: string[];
  allowed_cidrs: string[];
  rate_limit_per_minute: number;
  expires_at: string | null;
  last_used_at: string | null;
  revoked_at: string | null;
  created_at: string;
};

export type APIKeyCreated = APIKey & { secret: string };

export type AllowlistEntry = {
  id: string;
  value: string;
  description: string;
  created_at: string;
};

export type Allowlist = {
  id: string;
  workspace_id: string;
  name: string;
  type: "client_ip" | "user" | "tool";
  description: string;
  enabled: boolean;
  entries: AllowlistEntry[];
  created_at: string;
  updated_at: string;
};

export type Engagement = {
  id: string;
  workspace_id: string;
  name: string;
  client_name: string;
  owner_id: string | null;
  owner_email: string | null;
  status: "draft" | "approved" | "rejected" | "expired";
  authorization_evidence: string;
  scope: string;
  valid_from: string | null;
  valid_until: string | null;
  review_notes: string;
  run_count: number;
  report_count: number;
  created_at: string;
  updated_at: string;
};

export type Policy = {
  id: string;
  workspace_id: string;
  name: string;
  type: string;
  description: string;
  enabled: boolean;
  current_version: number;
  document: unknown;
  created_at: string;
  updated_at: string;
};

export type PolicyVersion = {
  id: string;
  policy_id: string;
  version: number;
  document: unknown;
  note: string;
  created_at: string;
};

export type Run = {
  id: string;
  workspace_id: string;
  engagement_id: string | null;
  type: "simulation" | "imported_assessment" | "internal_processing" | "lab_assessment";
  module_id: string;
  module_version: string | null;
  status: "queued" | "running" | "completed" | "failed" | "cancelled";
  created_by: string | null;
  created_by_email: string | null;
  created_at: string;
  started_at: string | null;
  completed_at: string | null;
  duration_ms: number | null;
  exit_reason: string | null;
  log_count: number;
  artifact_count: number;
  metadata: Record<string, unknown>;
};

export type RunLog = {
  id: number;
  run_id: string;
  sequence: number;
  level: "debug" | "info" | "warn" | "error";
  message: string;
  created_at: string;
};

export type RunEvent = {
  id: number;
  run_id: string;
  event_type: string;
  detail: Record<string, unknown>;
  created_at: string;
};

export type Artifact = {
  id: string;
  workspace_id: string;
  run_id: string | null;
  tool_id: string | null;
  tool_slug: string | null;
  tool_name: string | null;
  engagement_id: string | null;
  kind: "report" | "attachment";
  name: string;
  content_type: string;
  size_bytes: number;
  sha256: string;
  content?: unknown;
  metadata: Record<string, unknown>;
  created_at: string;
  expires_at: string | null;
};

export type SimulationDefinition = {
  id: string;
  name: string;
  description: string;
};

export type NotificationChannel = {
  id: string;
  workspace_id: string;
  name: string;
  kind: "webhook" | "slack" | "email";
  config: Record<string, unknown>;
  events: string[];
  enabled: boolean;
  created_at: string;
  updated_at: string;
};

export type NotificationDelivery = {
  id: string;
  channel_id: string;
  channel_name: string;
  event: string;
  payload: Record<string, unknown>;
  status: "pending" | "delivered" | "failed";
  attempts: number;
  last_error: string | null;
  created_at: string;
  delivered_at: string | null;
};

export type SettingsResponse = {
  settings: Record<string, unknown>;
  descriptions: Record<string, string>;
};

export type LabFinding = {
  id: string;
  title: string;
  severity: string;
  cvss?: number | null;
  endpoint?: string | null;
  method?: string | null;
  timestamp?: string;
};

export type LabFindingsSummary = {
  run_id: string;
  status: string;
  mode: string;
  created_at: string;
  counts: Record<string, number>;
  total: number;
  findings: LabFinding[];
};

export type LabRun = {
  id: string;
  container: string;
  status: string;
  exit_code: number;
  created_at: string;
  mode: string;
  target?: string;
  findings?: LabFinding[];
  findings_path?: string;
  cancelled: boolean;
  monarch_run_id?: string;
};

export type LabLLMConfig = {
  configured: boolean;
  source?: string;
  model?: string;
  base_url?: string;
  api_key_hint?: string;
  updated_at?: string;
};

export type LabTarget = {
  id: string;
  workspace_id: string;
  url: string;
  label: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
};

export type LabStatus = {
  enabled: boolean;
  controller: boolean;
  controller_status?: {
    docker: boolean;
    strix_image: boolean;
    strix_llm: boolean;
    llm_key: boolean;
    strix_ready: boolean;
    juice_shop: boolean;
    artex: boolean;
    target: string;
    allowed_targets?: string[];
    network: string;
    artex_url: string;
    llm_model?: string;
    llm_base?: string;
  };
  juice_shop_url: string;
  artex_url: string;
  allowed_targets?: string[];
  llm?: LabLLMConfig;
  error?: string;
};

export type LabArtexRun = {
  id: string | number;
  description: string;
  goal: string;
  status: string;
  created_at: string;
  findings?: Record<string, number>;
  target?: string;
  scope?: string;
  console_url?: string;
  monarch_run_id?: string;
};

export type StrixAdvancedOptions = {
  target?: string;
  max_turns?: number;
  max_budget?: number;
  fail_on?: string;
  instruction?: string;
  skills?: string[];
};

export type ArtexAdvancedOptions = {
  target?: string;
  timeout_seconds?: number;
  turbo?: boolean;
  coverage_enabled?: boolean;
  task_mode?: "goal" | "coverage";
  coverage_profile?: string;
  plan_quiet_mode?: boolean;
};

export type DashboardMetrics = {
  registered_tools: number;
  enabled_tools: number;
  archived_tools: number;
  active_sessions: number;
  audit_events_24h: number;
  activity: Array<{ date: string; events: number }>;
  generated_at: string;
  runs_total: number;
  runs_completed: number;
  runs_failed: number;
  runs_cancelled: number;
  reports_imported: number;
  active_api_keys: number;
  mean_duration_ms: number;
  success_rate: number;
  run_activity: Array<{ date: string; events: number }>;
  report_activity: Array<{ date: string; events: number }>;
};

export type LoginResponse =
  | {
      user: Schemas["User"];
      roles: string[];
      permissions: string[];
      workspace: Schemas["Workspace"];
      session?: Schemas["Session"] | null;
      mfa_enrollment_required?: boolean;
    }
  | {
      mfa_required: true;
      challenge_token: string;
      expires_in: number;
    };
