import { useMemo } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import {
  Activity,
  ArrowUpRight,
  Boxes,
  FileText,
  Gauge,
  Lock,
  PlayCircle,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { ErrorState } from "../components/states";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Skeleton } from "../components/ui/skeleton";
import { listAuditEvents } from "../features/audit/api";
import { useAuth } from "../features/auth/useAuth";
import { labFindingsSummary, listArtexRuns } from "../features/lab/api";
import { fetchMetricsSummary, fetchReadiness } from "../features/platform/api";
import { listTools } from "../features/tools/api";
import { errorMessage } from "../lib/api/client";
import { formatShortDateUTC, formatUTC, formatRelative, humanizeAction } from "../lib/format";
import type { LabFinding } from "../lib/api/types";

export function OverviewPage() {
  const { can, user } = useAuth();
  const queryClient = useQueryClient();

  const summary = useQuery({ queryKey: ["metrics-summary"], queryFn: fetchMetricsSummary });
  const tools = useQuery({ queryKey: ["tools", "all"], queryFn: () => listTools() });
  const readiness = useQuery({
    queryKey: ["readiness"],
    queryFn: fetchReadiness,
    refetchInterval: 30_000,
    retry: false,
  });
  const audit = useQuery({
    queryKey: ["audit", "recent"],
    queryFn: () => listAuditEvents({ limit: 6 }),
    enabled: can("audit:read"),
  });
  const labFindings = useQuery({
    queryKey: ["lab-strix-findings"],
    queryFn: labFindingsSummary,
    enabled: can("runs:execute"),
    refetchInterval: (query) => {
      const status = query.state.data?.status;
      return status === "running" || status === "created" ? 5000 : 30000;
    },
    retry: false,
  });
  const artexRuns = useQuery({
    queryKey: ["lab-artex-runs"],
    queryFn: listArtexRuns,
    enabled: can("runs:execute"),
    refetchInterval: 15_000,
    retry: false,
  });

  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ["metrics-summary"] });
    queryClient.invalidateQueries({ queryKey: ["tools"] });
    queryClient.invalidateQueries({ queryKey: ["audit"] });
    queryClient.invalidateQueries({ queryKey: ["readiness"] });
    queryClient.invalidateQueries({ queryKey: ["lab-strix-findings"] });
    queryClient.invalidateQueries({ queryKey: ["lab-artex-runs"] });
  };

  const operational = readiness.data?.status === "ready";
  const findingSummary = labFindings.data;
  const liveFindings = findingSummary?.status === "running" || findingSummary?.status === "created";
  const topFindings = findingSummary?.findings.slice(0, 6) ?? [];
  const artexTask = artexRuns.data?.runs.find((task) => findingTotal(task.findings) > 0) ?? artexRuns.data?.runs[0] ?? null;
  const artexTotal = findingTotal(artexTask?.findings);

  const activityData = useMemo(() => {
    const audit = summary.data?.activity ?? [];
    const runs = summary.data?.run_activity ?? [];
    const reports = summary.data?.report_activity ?? [];
    return audit.map((point, index) => ({
      date: point.date,
      audit: point.events,
      runs: runs[index]?.events ?? 0,
      reports: reports[index]?.events ?? 0,
    }));
  }, [summary.data]);

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Monarch control plane"
        title="Overview"
        description={`Signed in as ${user?.display_name ?? "administrator"}. Platform state, registry health and recent governance activity.`}
        actions={
          <>
            <Badge variant={operational ? "success" : "warning"}>
              <span className={`size-1.5 rounded-full ${operational ? "bg-emerald-400" : "bg-orange-400"}`} />
              {operational ? "Operational" : readiness.isLoading ? "Checking" : "Degraded"}
            </Badge>
            <Button variant="outline" size="sm" onClick={refresh}>
              <RefreshCw /> Refresh
            </Button>
          </>
        }
      />

      <section className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard
          icon={Boxes}
          label="Registered tools"
          value={summary.data?.registered_tools}
          caption={
            summary.data
              ? `${summary.data.enabled_tools} enabled · ${summary.data.archived_tools} archived`
              : "Declarative registry"
          }
          loading={summary.isLoading}
        />
        <MetricCard
          icon={PlayCircle}
          label="Simulation runs"
          value={summary.data?.runs_total}
          caption={
            summary.data
              ? `${summary.data.runs_completed} completed · ${summary.data.runs_failed} failed`
              : "Synthetic fixtures only"
          }
          loading={summary.isLoading}
        />
        <MetricCard
          icon={FileText}
          label="Reports imported"
          value={summary.data?.reports_imported}
          caption="Normalized assessment records"
          loading={summary.isLoading}
        />
        <MetricCard
          icon={Gauge}
          label="Simulation success rate"
          value={summary.data ? `${summary.data.success_rate.toFixed(1)}%` : undefined}
          caption={
            summary.data
              ? `${summary.data.active_api_keys} active API keys · ${summary.data.active_sessions} sessions`
              : "Completed vs terminal runs"
          }
          loading={summary.isLoading}
        />
      </section>

      {summary.isError ? (
        <ErrorState message={errorMessage(summary.error)} onRetry={() => summary.refetch()} />
      ) : null}

      {labFindings.isSuccess ? (
        <Card>
          <CardHeader className="flex-row items-start justify-between space-y-0">
            <div>
              <CardTitle className="flex items-center gap-2">
                <ShieldAlert className="size-4 text-amber-300" />
                Strix findings
              </CardTitle>
              <CardDescription>
                {findingSummary?.total
                  ? liveFindings
                    ? "Live findings from the current local Strix scan."
                    : "Findings from the latest local Strix scan."
                  : "Findings reported by the local Strix lab."}
                {findingSummary?.run_id ? ` · run ${findingSummary.run_id.slice(0, 8)}` : ""}
                {findingSummary?.created_at ? ` · ${formatRelative(findingSummary.created_at)}` : ""}
              </CardDescription>
            </div>
            <div className="flex items-center gap-2">
              <Badge variant={liveFindings ? "info" : findingSummary?.run_id ? "muted" : "outline"}>
                {liveFindings ? "Live" : findingSummary?.status || "No runs"}
              </Badge>
              <Link className="text-xs font-medium text-amber-300 hover:text-amber-200" to="/lab">
                Open Lab
              </Link>
            </div>
          </CardHeader>
          <CardContent>
            {findingSummary?.total ? (
              <>
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                  {(["critical", "high", "medium", "low"] as const).map((severity) => (
                    <div key={severity} className={`rounded-lg border px-3 py-2 ${severityBoxClass(severity)}`}>
                      <p className="text-[10px] font-medium uppercase tracking-[0.12em] opacity-80">{severity}</p>
                      <p className="mt-0.5 text-xl font-semibold">{findingSummary.counts[severity] ?? 0}</p>
                    </div>
                  ))}
                </div>
                <div className="mt-4 divide-y divide-zinc-800/60">
                  {topFindings.map((finding) => (
                    <FindingRow key={`${finding.id}-${finding.title}`} finding={finding} />
                  ))}
                </div>
                {findingSummary.total > topFindings.length ? (
                  <p className="mt-3 text-[11px] text-zinc-500">
                    +{findingSummary.total - topFindings.length} more findings in the Lab.
                  </p>
                ) : null}
              </>
            ) : (
              <div className="flex items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950/40 px-4 py-5 text-xs text-zinc-500">
                <span>No Strix findings yet. Start a scan from the Lab.</span>
                <Link className="text-amber-300 hover:text-amber-200" to="/lab">
                  Open Lab
                </Link>
              </div>
            )}
          </CardContent>
        </Card>
      ) : null}

      {artexRuns.isSuccess && artexRuns.data?.runs.length ? (
        <Card>
          <CardHeader className="flex-row items-start justify-between space-y-0">
            <div>
              <CardTitle className="flex items-center gap-2">
                <ShieldAlert className="size-4 text-amber-300" />
                Artex findings
              </CardTitle>
              <CardDescription>
                {artexTask
                  ? `Task #${String(artexTask.id)} · ${artexTask.description || "Artex lab assessment"}${artexTask.created_at ? ` · ${formatRelative(artexTask.created_at)}` : ""}`
                  : "Artex lab tasks."}
              </CardDescription>
            </div>
            <div className="flex items-center gap-2">
              {artexTask ? (
                <Badge variant={artexTask.status === "done" ? "success" : artexTask.status === "failed" || artexTask.status === "timeout" ? "danger" : artexTask.status === "paused" ? "warning" : "info"}>
                  {artexTask.status}
                </Badge>
              ) : null}
              <Link className="text-xs font-medium text-amber-300 hover:text-amber-200" to="/lab">
                Open Lab
              </Link>
            </div>
          </CardHeader>
          <CardContent>
            {artexTotal ? (
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {(["critical", "high", "medium", "low"] as const).map((severity) => (
                  <div key={severity} className={`rounded-lg border px-3 py-2 ${severityBoxClass(severity)}`}>
                    <p className="text-[10px] font-medium uppercase tracking-[0.12em] opacity-80">{severity}</p>
                    <p className="mt-0.5 text-xl font-semibold">{Number(artexTask?.findings?.[severity] ?? 0)}</p>
                  </div>
                ))}
              </div>
            ) : (
              <p className="rounded-lg border border-zinc-800 bg-zinc-950/40 px-4 py-5 text-xs text-zinc-500">
                No Artex findings yet. Start a task from the Lab.
              </p>
            )}
            {artexTask?.monarch_run_id ? (
              <Link className="mt-3 inline-flex text-xs font-medium text-amber-300 hover:text-amber-200" to={`/runs/${artexTask.monarch_run_id}`}>
                Open Monarch run
              </Link>
            ) : null}
          </CardContent>
        </Card>
      ) : null}

      <section className="grid grid-cols-1 gap-4 xl:grid-cols-[1.55fr_1fr]">
        <Card>
          <CardHeader className="flex-row items-start justify-between space-y-0">
            <div>
              <CardTitle>Assessment activity</CardTitle>
              <CardDescription>Simulations and report imports over the last seven days, UTC.</CardDescription>
            </div>
            <div className="flex gap-1"><Badge variant="default">Runs</Badge><Badge variant="info">Reports</Badge></div>
          </CardHeader>
          <CardContent>
            {summary.isLoading ? (
              <Skeleton className="h-56 w-full" />
            ) : (
              <div className="h-56 w-full">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={activityData} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
                    <defs>
                      <linearGradient id="runsFill" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0%" stopColor="#fbbf24" stopOpacity={0.28} />
                        <stop offset="100%" stopColor="#fbbf24" stopOpacity={0.01} />
                      </linearGradient>
                      <linearGradient id="reportsFill" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0%" stopColor="#38bdf8" stopOpacity={0.24} />
                        <stop offset="100%" stopColor="#38bdf8" stopOpacity={0.01} />
                      </linearGradient>
                    </defs>
                    <CartesianGrid stroke="#27272a" strokeDasharray="3 3" vertical={false} />
                    <XAxis
                      dataKey="date"
                      tickFormatter={formatShortDateUTC}
                      stroke="#52525b"
                      tick={{ fill: "#71717a", fontSize: 11 }}
                      tickLine={false}
                      axisLine={false}
                      dy={6}
                    />
                    <YAxis
                      allowDecimals={false}
                      width={30}
                      stroke="#52525b"
                      tick={{ fill: "#71717a", fontSize: 11 }}
                      tickLine={false}
                      axisLine={false}
                    />
                    <Tooltip
                      cursor={{ stroke: "#3f3f46", strokeDasharray: "3 3" }}
                      labelFormatter={(value) => formatShortDateUTC(String(value))}
                      contentStyle={{
                        backgroundColor: "#09090b",
                        border: "1px solid #3f3f46",
                        borderRadius: 10,
                        color: "#f4f4f5",
                        fontSize: 12,
                      }}
                    />
                    <Area type="monotone" dataKey="runs" name="Runs" stroke="#fbbf24" strokeWidth={2} fill="url(#runsFill)" isAnimationActive={false} />
                    <Area type="monotone" dataKey="reports" name="Reports" stroke="#38bdf8" strokeWidth={2} fill="url(#reportsFill)" isAnimationActive={false} />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-start justify-between space-y-0">
            <div>
              <CardTitle>Registered tools</CardTitle>
              <CardDescription>External integrations under governance.</CardDescription>
            </div>
            <Link className="text-xs font-medium text-amber-300 hover:text-amber-200" to="/tools">
              Open registry
            </Link>
          </CardHeader>
          <CardContent className="space-y-3">
            {tools.isLoading ? (
              <>
                <Skeleton className="h-20 w-full" />
                <Skeleton className="h-20 w-full" />
              </>
            ) : tools.data?.tools.length ? (
              tools.data.tools.map((tool) => (
                <Link
                  key={tool.id}
                  to={`/tools/${tool.slug}`}
                  className="group block rounded-lg border border-zinc-800/80 bg-zinc-950/40 p-3.5 transition-colors hover:border-zinc-700 hover:bg-zinc-900/60"
                >
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex min-w-0 items-start gap-3">
                      <div className="flex size-9 shrink-0 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900">
                        <ShieldCheck className="size-4 text-amber-300/90" />
                      </div>
                      <div className="min-w-0">
                        <p className="truncate text-sm font-medium text-zinc-100">{tool.name}</p>
                        <p className="mt-0.5 line-clamp-2 text-[11px] leading-relaxed text-zinc-500">
                          {tool.description || "No description recorded."}
                        </p>
                      </div>
                    </div>
                    <ArrowUpRight className="size-4 shrink-0 text-zinc-600 transition-colors group-hover:text-amber-300" />
                  </div>
                  <div className="mt-3 flex flex-wrap items-center gap-1.5">
                    <StateBadge value={tool.admin_state} />
                    <StateBadge value={tool.version_state} />
                    <Badge variant="outline">{tool.integration_type}</Badge>
                  </div>
                </Link>
              ))
            ) : (
              <p className="py-8 text-center text-xs text-zinc-500">No tools are registered.</p>
            )}
            {tools.isError ? <ErrorState message={errorMessage(tools.error)} onRetry={() => tools.refetch()} /> : null}
          </CardContent>
        </Card>
      </section>

      <section className="grid grid-cols-1 gap-4 xl:grid-cols-[1.55fr_1fr]">
        <Card>
          <CardHeader className="flex-row items-start justify-between space-y-0">
            <div>
              <CardTitle>Recent activity</CardTitle>
              <CardDescription>Latest auditable administrative and security events.</CardDescription>
            </div>
            {can("audit:read") ? (
              <Link className="text-xs font-medium text-amber-300 hover:text-amber-200" to="/audit">
                View audit log
              </Link>
            ) : null}
          </CardHeader>
          <CardContent>
            {!can("audit:read") ? (
              <div className="flex items-center gap-3 rounded-lg border border-zinc-800 bg-zinc-950/40 px-4 py-5 text-xs text-zinc-500">
                <Lock className="size-4 text-zinc-600" />
                Your role does not include audit:read.
              </div>
            ) : audit.isLoading ? (
              <div className="space-y-2">
                {Array.from({ length: 5 }).map((_, index) => (
                  <Skeleton key={index} className="h-11 w-full" />
                ))}
              </div>
            ) : audit.data?.events.length ? (
              <div className="divide-y divide-zinc-800/60">
                {audit.data.events.map((event) => (
                  <div key={event.id} className="flex items-center gap-3 py-2.5">
                    <div className="flex size-8 shrink-0 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900/70">
                      <Activity className="size-3.5 text-zinc-500" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-xs font-medium text-zinc-300">
                        {humanizeAction(event.action)}
                        <span className="ml-2 font-mono text-[10px] font-normal text-zinc-600">
                          {event.action}
                        </span>
                      </p>
                      <p className="mt-0.5 text-[11px] text-zinc-500">
                        {event.actor_email ?? (event.actor_type === "system" ? "System" : "Anonymous")}
                        {" · "}
                        <span title={formatUTC(event.created_at)}>{formatRelative(event.created_at)}</span>
                      </p>
                    </div>
                    <StateBadge value={event.outcome} />
                  </div>
                ))}
              </div>
            ) : (
              <p className="py-8 text-center text-xs text-zinc-500">No audit events recorded yet.</p>
            )}
            {audit.isError ? <ErrorState message={errorMessage(audit.error)} onRetry={() => audit.refetch()} /> : null}
          </CardContent>
        </Card>

        <Card className="overflow-hidden">
          <div className="border-b border-amber-400/15 bg-amber-400/[0.035] px-5 py-4">
            <div className="flex items-center gap-2">
              <Gauge className="size-4 text-amber-300" />
              <p className="text-sm font-semibold text-zinc-100">Platform posture</p>
            </div>
            <p className="mt-1 text-[11px] leading-relaxed text-zinc-400">
              Live operational signals from the control plane. No synthetic values are displayed.
            </p>
          </div>
          <CardContent className="space-y-3.5 pt-5">
            <QuickStat label="Enabled integrations" value={summary.data?.enabled_tools} />
            <QuickStat label="Active sessions" value={summary.data?.active_sessions} />
            <QuickStat label="Mean run duration" value={summary.data ? formatDuration(summary.data.mean_duration_ms) : undefined} />
            <QuickStat label="Active API keys" value={summary.data?.active_api_keys} />
            <QuickStat label="Audit events · 24h" value={summary.data?.audit_events_24h} />
            <div className="flex flex-wrap gap-1.5 border-t border-zinc-800/70 pt-4">
              <Badge variant="muted">Synthetic runs only</Badge>
              <Badge variant="muted">Reports inert</Badge>
              <Badge variant="muted">Scoped keys</Badge>
            </div>
          </CardContent>
        </Card>
      </section>
    </div>
  );
}

function MetricCard({
  icon: Icon,
  label,
  value,
  caption,
  loading,
}: {
  icon: LucideIcon;
  label: string;
  value: number | string | undefined;
  caption: string;
  loading: boolean;
}) {
  return (
    <Card className="p-5">
      <div className="flex items-start justify-between gap-3">
        <p className="min-h-8 text-[11px] font-medium uppercase tracking-[0.14em] text-zinc-500">{label}</p>
        <div className="flex size-8 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900/70">
          <Icon className="size-4 text-amber-300/80" />
        </div>
      </div>
      {loading ? (
        <Skeleton className="mt-3 h-9 w-16" />
      ) : (
        <p className="mt-2.5 text-3xl font-semibold tracking-tight text-zinc-50">{value ?? "—"}</p>
      )}
      <p className="mt-1.5 text-[11px] leading-relaxed text-zinc-500">{caption}</p>
    </Card>
  );
}

function QuickStat({ label, value }: { label: string; value: number | string | undefined }) {
  return (
    <div className="flex items-center justify-between gap-3 text-xs">
      <span className="text-zinc-500">{label}</span>
      <span className="font-medium text-zinc-200">{value ?? "—"}</span>
    </div>
  );
}

function formatDuration(ms: number): string {
  if (ms < 1000) return `${ms} ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

function FindingRow({ finding }: { finding: LabFinding }) {
  const location = [finding.method, finding.endpoint].filter(Boolean).join(" ");
  return (
    <div className="flex items-start gap-3 py-2.5">
      <Badge variant={severityVariant(finding.severity)}>{finding.severity}</Badge>
      <div className="min-w-0 flex-1">
        <p className="truncate text-xs font-medium text-zinc-200">{finding.title}</p>
        <p className="mt-0.5 truncate text-[10px] text-zinc-500">
          {location || "No endpoint recorded"}
          {finding.id ? ` · ${finding.id}` : ""}
        </p>
      </div>
      {typeof finding.cvss === "number" ? (
        <span className="shrink-0 font-mono text-[10px] text-zinc-500">CVSS {finding.cvss.toFixed(1)}</span>
      ) : null}
    </div>
  );
}

function severityVariant(severity: string): "danger" | "warning" | "info" | "muted" {
  switch (severity.toLowerCase()) {
    case "critical":
      return "danger";
    case "high":
      return "warning";
    case "medium":
      return "info";
    default:
      return "muted";
  }
}

function severityBoxClass(severity: string): string {
  switch (severity) {
    case "critical":
      return "border-red-400/25 bg-red-400/[0.07] text-red-200";
    case "high":
      return "border-orange-400/25 bg-orange-400/[0.06] text-orange-200";
    case "medium":
      return "border-sky-400/20 bg-sky-400/[0.04] text-sky-200";
    default:
      return "border-zinc-700/70 bg-zinc-900/40 text-zinc-300";
  }
}

function findingTotal(findings?: Record<string, number>): number {
  return Object.values(findings ?? {}).reduce((total, count) => total + (Number(count) || 0), 0);
}
