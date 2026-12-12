import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Ban, Download, FileText, Loader2, Pause, Play, Search, Terminal } from "lucide-react";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Input } from "../components/ui/input";
import { Modal } from "../components/ui/modal";
import { Skeleton } from "../components/ui/skeleton";
import { useAuth } from "../features/auth/useAuth";
import { listEngagements } from "../features/policies/api";
import { cancelRun, getRun, getRunArtifacts, getRunLogs } from "../features/runs/api";
import { errorMessage } from "../lib/api/client";
import { formatRelative, formatUTC } from "../lib/format";
import type { Run, RunLog } from "../lib/api/types";
import { runsDuration } from "./runs-page";

const levels = ["debug", "info", "warn", "error"] as const;

export function RunDetailPage() {
  const { id = "" } = useParams<{ id: string }>();
  const { can } = useAuth();
  const queryClient = useQueryClient();
  const [liveRun, setLiveRun] = useState<Run | null>(null);
  const [logs, setLogs] = useState<RunLog[]>([]);
  const [streamState, setStreamState] = useState<"connecting" | "live" | "closed" | "error">("connecting");
  const [paused, setPaused] = useState(false);
  const [search, setSearch] = useState("");
  const [visibleLevels, setVisibleLevels] = useState<string[]>([...levels]);
  const [cancelOpen, setCancelOpen] = useState(false);
  const logRef = useRef<HTMLDivElement>(null);
  const lastLogID = useRef(0);

  const detail = useQuery({
    queryKey: ["run", id],
    queryFn: () => getRun(id),
    enabled: Boolean(id),
    refetchInterval: (query) => {
      const run = query.state.data?.run;
      return run && ["completed", "failed", "cancelled"].includes(run.status) ? false : 3000;
    },
  });
  const initialLogs = useQuery({ queryKey: ["run", id, "logs"], queryFn: () => getRunLogs(id), enabled: Boolean(id) });
  const artifacts = useQuery({ queryKey: ["run", id, "artifacts"], queryFn: () => getRunArtifacts(id), enabled: Boolean(id), refetchInterval: 5000 });
  const cancel = useMutation({
    mutationFn: () => cancelRun(id),
    onSuccess: () => {
      setCancelOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["run", id] });
      void queryClient.invalidateQueries({ queryKey: ["runs"] });
    },
  });

  const run = liveRun ?? detail.data?.run;
  const engagements = useQuery({
    queryKey: ["engagements"],
    queryFn: listEngagements,
    enabled: Boolean(run?.engagement_id),
  });
  const engagementName = run?.engagement_id
    ? engagements.data?.engagements.find((item) => item.id === run.engagement_id)?.name ?? run.engagement_id
    : "—";

  useEffect(() => {
    if (initialLogs.data) {
      setLogs((current) => {
        const merged = mergeLogs(current, initialLogs.data.logs);
        lastLogID.current = Math.max(lastLogID.current, merged.at(-1)?.id ?? 0);
        return merged;
      });
    }
  }, [initialLogs.data]);

  useEffect(() => {
    if (!id) return;
    setStreamState("connecting");
    const source = new EventSource(`/api/v1/runs/${id}/events`);
    source.addEventListener("open", () => setStreamState("live"));
    source.addEventListener("state", (event) => {
      try {
        const data = JSON.parse((event as MessageEvent).data) as Run;
        setLiveRun(data);
      } catch { /* ignore */ }
    });
    source.addEventListener("log", (event) => {
      try {
        const entry = JSON.parse((event as MessageEvent).data) as RunLog;
        if (entry.id <= lastLogID.current) return;
        lastLogID.current = entry.id;
        setLogs((current) => mergeLogs(current, [entry]));
      } catch { /* ignore */ }
    });
    source.addEventListener("done", () => {
      setStreamState("closed");
      source.close();
      void queryClient.invalidateQueries({ queryKey: ["run", id] });
      void queryClient.invalidateQueries({ queryKey: ["run", id, "artifacts"] });
      void queryClient.invalidateQueries({ queryKey: ["runs"] });
    });
    source.addEventListener("error", () => setStreamState("error"));
    return () => source.close();
  }, [id, queryClient]);

  useEffect(() => {
    if (!paused && logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight;
  }, [logs, paused]);

  const filtered = useMemo(() => {
    const needle = search.trim().toLowerCase();
    return logs.filter((entry) => visibleLevels.includes(entry.level) && (!needle || entry.message.toLowerCase().includes(needle)));
  }, [logs, search, visibleLevels]);
  const labRunID = typeof run?.metadata?.lab_run_id === "string" ? run.metadata.lab_run_id : null;
  const labTool = typeof run?.metadata?.tool === "string" ? run.metadata.tool : "";

  if (detail.isLoading) return <div className="space-y-6"><Skeleton className="h-28 w-full" /><Skeleton className="h-96 w-full" /></div>;
  if (detail.isError || !run) return <div className="space-y-4"><Link to="/runs" className="text-sm text-amber-300">← Runs</Link><ErrorState message={errorMessage(detail.error)} onRetry={() => detail.refetch()} /></div>;

  const terminal = ["completed", "failed", "cancelled"].includes(run.status);
  const canCancel = can("runs:execute") && !terminal;

  function downloadLogs() {
    const text = logs.map((entry) => `${entry.created_at} [${entry.level.toUpperCase()}] ${entry.message}`).join("\n");
    const blob = new Blob([text], { type: "text/plain" });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = `monarch-run-${run!.id.slice(0, 8)}-logs.txt`;
    anchor.click();
    URL.revokeObjectURL(url);
  }

  return (
    <div className="space-y-6">
      <div>
        <Link to="/runs" className="mb-4 inline-flex items-center gap-1 text-xs text-zinc-400 hover:text-amber-200"><ArrowLeft className="size-3.5" /> Runs</Link>
        <PageHeader
          eyebrow={`${run.type.replaceAll("_", " ")} · ${run.module_id}`}
          title={`Run ${run.id.slice(0, 8)}`}
          description={labRunID ? (labTool === "artex" ? "Local Artex assessment against the fixed Juice Shop target. Live output is in the Artex console." : "Local Strix assessment against the fixed Juice Shop target. Live output is in the Lab console.") : run.exit_reason ? `Exit reason: ${run.exit_reason}` : "Isolated execution on synthetic fixtures."}
          actions={<>{labRunID ? <Link to="/lab"><Button variant="outline" size="sm"><Terminal /> {labTool === "artex" ? "Artex console" : "Lab console"}</Button></Link> : null}{canCancel ? <Button variant="outline" size="sm" className="text-red-300" onClick={() => setCancelOpen(true)}><Ban /> Cancel run</Button> : null}<Button variant="outline" size="sm" onClick={downloadLogs}><Download /> Download logs</Button></>}
        />
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <StateBadge value={run.status} />
        <Badge variant="outline">{run.type.replaceAll("_", " ")}</Badge>
        <Badge variant="muted">{streamState === "live" ? "Live stream" : streamState === "closed" ? "Stream closed" : streamState}</Badge>
        <span className="ml-auto text-[11px] text-zinc-600">Duration {runsDuration(run.duration_ms)} · {run.log_count} logs · {run.artifact_count} artifacts</span>
      </div>
      {cancel.isError ? <Alert variant="danger">{errorMessage(cancel.error)}</Alert> : null}
      {labRunID ? (
        <Alert variant="info" title={labTool === "artex" ? "Artex assessment" : "Lab assessment"}>
          Live agent output is streamed in the {labTool === "artex" ? "Artex" : "Lab"} console.
          This run records the final status, events and auto-imported report.
        </Alert>
      ) : null}

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-[1.6fr_1fr]">
        <Card className="overflow-hidden">
          <CardHeader className="flex-row items-center justify-between space-y-0 border-b border-zinc-800/70">
            <div><CardTitle className="flex items-center gap-2"><Terminal className="size-4 text-zinc-500" /> Live logs</CardTitle><CardDescription>{labRunID ? `Status events are recorded below; live agent output is in the ${labTool === "artex" ? "Artex" : "Lab"} console.` : "Sanitized text only. Reconnects from the last received event."}</CardDescription></div>
            <div className="flex gap-2"><Button variant="ghost" size="sm" onClick={() => setPaused((value) => !value)}>{paused ? <Play /> : <Pause />}{paused ? "Resume" : "Pause"}</Button></div>
          </CardHeader>
          <div className="flex flex-wrap items-center gap-2 border-b border-zinc-800/70 px-4 py-2.5">
            <div className="relative min-w-48 flex-1"><Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-zinc-500" /><Input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search logs" className="h-8 pl-8 text-xs" /></div>
            {levels.map((level) => <button key={level} type="button" onClick={() => setVisibleLevels((current) => current.includes(level) ? current.filter((v) => v !== level) : [...current, level])} className={`rounded-full border px-2 py-0.5 text-[10px] uppercase tracking-wider ${visibleLevels.includes(level) ? levelClass(level) : "border-zinc-800 text-zinc-600"}`}>{level}</button>)}
          </div>
          <div ref={logRef} className="h-[28rem] overflow-y-auto bg-zinc-950/80 p-4 font-mono text-[11px] leading-relaxed">
            {filtered.length ? filtered.map((entry) => <div key={entry.id} className="flex gap-3"><span className="shrink-0 text-zinc-700">{entry.created_at.slice(11, 19)}</span><span className={`w-10 shrink-0 uppercase ${levelText(entry.level)}`}>{entry.level}</span><span className="whitespace-pre-wrap text-zinc-300">{entry.message}</span></div>) : <p className="text-zinc-600">{labRunID ? `Live output is streamed in the ${labTool === "artex" ? "Artex" : "Lab"} console. Status events are recorded in the Timeline.` : "No log events match the current filter."}</p>}
          </div>
        </Card>

        <div className="space-y-4">
          <Card>
            <CardHeader><CardTitle>Run metadata</CardTitle></CardHeader>
            <CardContent className="space-y-3">
              <Meta label="Created" value={formatUTC(run.created_at)} />
              <Meta label="Started" value={formatUTC(run.started_at)} />
              <Meta label="Completed" value={formatUTC(run.completed_at)} />
              <Meta label="Created by" value={run.created_by_email ?? "System"} />
              <Meta label="Module" value={`${run.module_id}${run.module_version ? ` v${run.module_version}` : ""}`} />
              <Meta label="Engagement" value={engagementName} />
            </CardContent>
          </Card>

          <Card>
            <CardHeader><CardTitle>Artifacts</CardTitle><CardDescription>Generated evidence and imported reports.</CardDescription></CardHeader>
            <CardContent className="space-y-2">
              {artifacts.isLoading ? <Skeleton className="h-16 w-full" /> : !artifacts.data?.artifacts.length ? <p className="text-xs text-zinc-500">No artifacts yet.</p> : artifacts.data.artifacts.map((artifact) => (
                <Link key={artifact.id} to={`/reports/${artifact.id}`} className="flex items-center justify-between gap-2 rounded-lg border border-zinc-800 px-3 py-2 text-xs text-zinc-300 hover:border-zinc-700 hover:text-amber-200"><span className="flex items-center gap-2"><FileText className="size-3.5 text-zinc-500" />{artifact.name}</span><span className="text-[10px] text-zinc-600">{artifact.size_bytes} B</span></Link>
              ))}
            </CardContent>
          </Card>

          <Card>
            <CardHeader><CardTitle>Timeline</CardTitle></CardHeader>
            <CardContent className="space-y-2">
              {(detail.data?.events ?? []).map((event) => <div key={event.id} className="flex items-center justify-between gap-2 text-xs"><span className="font-mono text-zinc-400">{event.event_type}</span><span className="text-[10px] text-zinc-600" title={formatUTC(event.created_at)}>{formatRelative(event.created_at)}</span></div>)}
              {!detail.data?.events.length ? <p className="text-xs text-zinc-500">No state events.</p> : null}
            </CardContent>
          </Card>
        </div>
      </div>

      {cancelOpen ? <Modal open title="Cancel this run?" onClose={() => setCancelOpen(false)}><p className="text-sm text-zinc-400">{labTool === "artex" ? "The Artex task is paused. Findings produced before cancellation can still be imported." : run.type === "lab_assessment" ? "The Strix container and its sandbox are stopped immediately. Findings produced before cancellation can still be imported." : "The worker checks cancellation between steps and records a terminal cancelled state. This cannot stop work outside Monarch."}</p><div className="mt-4 flex justify-end gap-2"><Button variant="ghost" onClick={() => setCancelOpen(false)}>Keep running</Button><Button variant="destructive" disabled={cancel.isPending} onClick={() => cancel.mutate()}>{cancel.isPending ? <Loader2 className="animate-spin" /> : <Ban />} Cancel run</Button></div></Modal> : null}
    </div>
  );
}

function Meta({ label, value }: { label: string; value: string }) {
  return <div className="flex items-start justify-between gap-3 text-xs"><span className="text-zinc-500">{label}</span><span className="max-w-52 break-all text-right text-zinc-300">{value}</span></div>;
}

function levelClass(level: string): string {
  return level === "error" ? "border-red-400/30 bg-red-400/10 text-red-300" : level === "warn" ? "border-orange-400/30 bg-orange-400/10 text-orange-300" : level === "debug" ? "border-zinc-700 bg-zinc-800 text-zinc-400" : "border-sky-400/30 bg-sky-400/10 text-sky-300";
}
function levelText(level: string): string {
  return level === "error" ? "text-red-400" : level === "warn" ? "text-orange-300" : level === "debug" ? "text-zinc-600" : "text-sky-300";
}
function mergeLogs(existing: RunLog[], incoming: RunLog[]): RunLog[] {
  const map = new Map(existing.map((entry) => [entry.id, entry]));
  for (const entry of incoming) map.set(entry.id, entry);
  return [...map.values()].sort((a, b) => a.id - b.id);
}
