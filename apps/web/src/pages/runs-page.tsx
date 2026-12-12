import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronRight, Loader2, Play, RefreshCw } from "lucide-react";
import { useNavigate } from "react-router-dom";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { EmptyState, ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Field } from "../components/ui/field";
import { Select } from "../components/ui/input";
import { Modal } from "../components/ui/modal";
import { Skeleton } from "../components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";
import { useAuth } from "../features/auth/useAuth";
import { listEngagements } from "../features/policies/api";
import { listRuns, listSimulationDefinitions, startSimulation } from "../features/runs/api";
import { errorMessage } from "../lib/api/client";
import { formatRelative, formatUTC } from "../lib/format";
import type { Run } from "../lib/api/types";

export function runsDuration(ms: number | null): string {
  if (ms === null) return "—";
  if (ms < 1000) return `${ms} ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

export function RunsPage() {
  const { can } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [type, setType] = useState("");
  const [status, setStatus] = useState("");
  const [cursor, setCursor] = useState<string | undefined>();
  const [stack, setStack] = useState<Array<string | undefined>>([]);
  const [startOpen, setStartOpen] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const runs = useQuery({
    queryKey: ["runs", { type, status, cursor }],
    queryFn: () => listRuns({ type: type || undefined, status: status || undefined, cursor }),
    refetchInterval: 10_000,
  });
  const definitions = useQuery({ queryKey: ["simulation-definitions"], queryFn: listSimulationDefinitions, enabled: can("runs:execute") });
  const engagements = useQuery({ queryKey: ["engagements"], queryFn: listEngagements });
  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Execution"
        title="Runs"
        description="Isolated synthetic simulations and imported assessment history. Runs operate only on bundled fixtures and cannot reach external targets."
        actions={<>{can("runs:execute") ? <Button size="sm" onClick={() => setStartOpen(true)}><Play /> Start simulation</Button> : null}<Button variant="outline" size="sm" onClick={() => runs.refetch()}><RefreshCw /> Refresh</Button></>}
      />
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      <Card>
        <CardHeader className="gap-3 sm:flex-row sm:items-end sm:justify-between sm:space-y-0">
          <div><CardTitle>Execution history</CardTitle><CardDescription>Newest first. Lab assessments, synthetic simulations and imported reports are recorded here.</CardDescription></div>
          <div className="flex gap-2">
            <Select className="w-40" value={type} onChange={(e) => { setType(e.target.value); setCursor(undefined); setStack([]); }}>
              <option value="">All types</option><option value="simulation">Simulation</option><option value="lab_assessment">Lab assessment</option><option value="imported_assessment">Imported assessment</option><option value="internal_processing">Internal processing</option>
            </Select>
            <Select className="w-36" value={status} onChange={(e) => { setStatus(e.target.value); setCursor(undefined); setStack([]); }}>
              <option value="">All statuses</option><option value="queued">Queued</option><option value="running">Running</option><option value="completed">Completed</option><option value="failed">Failed</option><option value="cancelled">Cancelled</option>
            </Select>
          </div>
        </CardHeader>
        <CardContent className="p-0">
          {runs.isLoading ? <div className="p-5"><Skeleton className="h-28 w-full" /></div>
            : runs.isError ? <div className="p-5"><ErrorState message={errorMessage(runs.error)} onRetry={() => runs.refetch()} /></div>
            : !runs.data?.runs.length ? <EmptyState icon={<Play className="size-8" />} title="No runs" description="Start a predefined synthetic simulation or import an assessment report." />
            : (
              <Table>
                <TableHeader><TableRow><TableHead>Run</TableHead><TableHead>Type</TableHead><TableHead>Status</TableHead><TableHead>Duration</TableHead><TableHead>Logs / artifacts</TableHead><TableHead>Created</TableHead><TableHead className="w-8" /></TableRow></TableHeader>
                <TableBody>
                  {runs.data.runs.map((run) => (
                    <TableRow key={run.id} className="cursor-pointer" onClick={() => navigate(`/runs/${run.id}`)}>
                      <TableCell><p className="font-mono text-xs text-zinc-200">{run.id.slice(0, 8)}…</p><p className="text-[11px] text-zinc-500">{run.module_id} {run.module_version ? `· v${run.module_version}` : ""}</p></TableCell>
                      <TableCell><Badge variant="outline">{run.type.replaceAll("_", " ")}</Badge></TableCell>
                      <TableCell><StateBadge value={run.status} /></TableCell>
                      <TableCell><span className="text-xs text-zinc-400">{runsDuration(run.duration_ms)}</span></TableCell>
                      <TableCell><span className="text-xs text-zinc-500">{run.log_count} / {run.artifact_count}</span></TableCell>
                      <TableCell title={formatUTC(run.created_at)}><span className="text-xs text-zinc-500">{formatRelative(run.created_at)}</span></TableCell>
                      <TableCell><ChevronRight className="size-4 text-zinc-600" /></TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
        </CardContent>
      </Card>
      <div className="flex items-center justify-between"><p className="text-[11px] text-zinc-600">Cursor pagination · newest first</p><div className="flex gap-2"><Button variant="outline" size="sm" disabled={!stack.length} onClick={() => { const next = [...stack]; const target = next.pop(); setStack(next); setCursor(target); }}>Newer</Button><Button variant="outline" size="sm" disabled={!runs.data?.next_cursor} onClick={() => { setStack((prev) => [...prev, cursor]); setCursor(runs.data?.next_cursor); }}>Older</Button></div></div>
      {startOpen ? <StartSimulationModal definitions={definitions.data?.definitions ?? []} engagements={engagements.data?.engagements ?? []} onClose={() => setStartOpen(false)} onStarted={(run) => { setStartOpen(false); setNotice(`Simulation ${run.id.slice(0, 8)} queued.`); void queryClient.invalidateQueries({ queryKey: ["runs"] }); navigate(`/runs/${run.id}`); }} /> : null}
    </div>
  );
}

function StartSimulationModal({ definitions, engagements, onClose, onStarted }: { definitions: Array<{ id: string; name: string; description: string }>; engagements: Array<{ id: string; name: string; status: string }>; onClose: () => void; onStarted: (run: Run) => void }) {
  const [definition, setDefinition] = useState(definitions[0]?.id ?? "synthetic-recon");
  const [engagementID, setEngagementID] = useState("");
  const mutation = useMutation({ mutationFn: () => startSimulation({ definition, engagement_id: engagementID || null }) });
  return (
    <Modal open title="Start synthetic simulation" description="Only predefined offline fixtures are available. No target address or free-form command is accepted." onClose={onClose}>
      <form className="space-y-4" onSubmit={(event) => { event.preventDefault(); mutation.mutate(undefined, { onSuccess: onStarted }); }}>
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        <Field label="Definition" required><Select value={definition} onChange={(e) => setDefinition(e.target.value)}>{definitions.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</Select></Field>
        <p className="rounded-lg border border-zinc-800 bg-zinc-900/50 p-3 text-xs text-zinc-500">{definitions.find((item) => item.id === definition)?.description}</p>
        <Field label="Engagement" hint="Only approved, currently valid engagements can be selected."><Select value={engagementID} onChange={(e) => setEngagementID(e.target.value)}><option value="">No engagement</option>{engagements.filter((item) => item.status === "approved").map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</Select></Field>
        <Button type="submit" className="w-full" disabled={mutation.isPending}>{mutation.isPending ? <Loader2 className="animate-spin" /> : <Play />} Queue simulation</Button>
      </form>
    </Modal>
  );
}
