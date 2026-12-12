import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, FileJson, FilePlus2, Loader2, Search } from "lucide-react";
import { Link } from "react-router-dom";
import { PageHeader } from "../components/page-header";
import { EmptyState, ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Field } from "../components/ui/field";
import { Input, Select, Textarea } from "../components/ui/input";
import { Modal } from "../components/ui/modal";
import { Skeleton } from "../components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";
import { useAuth } from "../features/auth/useAuth";
import { listEngagements } from "../features/policies/api";
import { importReport, listReports, reportExportURL } from "../features/reports/api";
import { listTools } from "../features/tools/api";
import { errorMessage } from "../lib/api/client";
import { formatRelative, formatUTC } from "../lib/format";
import type { Artifact } from "../lib/api/types";

const sampleReport = JSON.stringify({
  schema_version: "1.0",
  title: "Imported assessment",
  summary: { findings: 0, severity: "informational" },
  findings: [],
}, null, 2);

export function ReportsPage() {
  const { can } = useAuth();
  const queryClient = useQueryClient();
  const [q, setQ] = useState("");
  const [tool, setTool] = useState("");
  const [importOpen, setImportOpen] = useState(false);
  const [notice, setNotice] = useState<Artifact | null>(null);
  const [cursor, setCursor] = useState<string | undefined>();
  const [stack, setStack] = useState<Array<string | undefined>>([]);
  const reports = useQuery({ queryKey: ["reports", { q, tool, cursor }], queryFn: () => listReports({ q, tool, cursor }), refetchInterval: 15_000 });
  const tools = useQuery({ queryKey: ["tools", "all"], queryFn: () => listTools() });
  const engagements = useQuery({ queryKey: ["engagements"], queryFn: listEngagements });
  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Reporting"
        title="Reports"
        description="Normalized assessment reports imported from registered tools. Stored as inert JSON and rendered as text."
        actions={can("reports:import") ? <Button size="sm" onClick={() => setImportOpen(true)}><FilePlus2 /> Import report</Button> : null}
      />
      {notice ? <Alert variant="success"><div className="flex items-center justify-between gap-3"><span>Report “{notice.name}” imported.</span><Link to={`/reports/${notice.id}`} className="font-medium text-emerald-100 underline">Open report</Link></div></Alert> : null}
      <Card>
        <CardHeader className="gap-3 sm:flex-row sm:items-end sm:justify-between sm:space-y-0">
          <div><CardTitle>Imported assessments</CardTitle><CardDescription>{reports.data?.reports.length === 1 ? "1 report" : `${reports.data?.reports.length ?? 0} reports`} on this page.</CardDescription></div>
          <div className="flex gap-2">
            <div className="relative"><Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-zinc-500" /><Input value={q} onChange={(e) => { setQ(e.target.value); setCursor(undefined); setStack([]); }} placeholder="Search title" className="w-52 pl-8" /></div>
            <Select className="w-36" value={tool} onChange={(e) => { setTool(e.target.value); setCursor(undefined); setStack([]); }}><option value="">All tools</option>{tools.data?.tools.map((item) => <option key={item.id} value={item.slug}>{item.name}</option>)}</Select>
          </div>
        </CardHeader>
        <CardContent className="p-0">
          {reports.isLoading ? <div className="p-5"><Skeleton className="h-28 w-full" /></div>
            : reports.isError ? <div className="p-5"><ErrorState message={errorMessage(reports.error)} onRetry={() => reports.refetch()} /></div>
            : !reports.data?.reports.length ? <EmptyState icon={<FileJson className="size-8" />} title="No reports" description="Import a normalized JSON report from an enabled tool." />
            : (
              <Table>
                <TableHeader><TableRow><TableHead>Report</TableHead><TableHead>Tool</TableHead><TableHead>Size</TableHead><TableHead>Imported</TableHead><TableHead>Checksum</TableHead><TableHead className="text-right">Actions</TableHead></TableRow></TableHeader>
                <TableBody>
                  {reports.data.reports.map((report) => (
                    <TableRow key={report.id}>
                      <TableCell><Link to={`/reports/${report.id}`} className="text-sm text-zinc-200 hover:text-amber-200">{report.name}</Link><p className="text-[10px] text-zinc-600">{report.id.slice(0, 8)}…</p></TableCell>
                      <TableCell><Badge variant="outline">{report.tool_slug ?? "unlinked"}</Badge></TableCell>
                      <TableCell><span className="text-xs text-zinc-500">{formatBytes(report.size_bytes)}</span></TableCell>
                      <TableCell title={formatUTC(report.created_at)}><span className="text-xs text-zinc-500">{formatRelative(report.created_at)}</span></TableCell>
                      <TableCell><span className="font-mono text-[10px] text-zinc-600">{report.sha256.slice(0, 12)}…</span></TableCell>
                      <TableCell><div className="flex justify-end gap-1"><a href={reportExportURL(report.id)} className="focus-ring inline-flex h-8 items-center gap-1 rounded-md px-2 text-xs text-zinc-400 hover:text-amber-200"><Download className="size-3.5" /> Export</a></div></TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
        </CardContent>
      </Card>
      <div className="flex items-center justify-between"><p className="text-[11px] text-zinc-600">Cursor pagination · newest first</p><div className="flex gap-2"><Button variant="outline" size="sm" disabled={!stack.length} onClick={() => { const next = [...stack]; const target = next.pop(); setStack(next); setCursor(target); }}>Newer</Button><Button variant="outline" size="sm" disabled={!reports.data?.next_cursor} onClick={() => { setStack((prev) => [...prev, cursor]); setCursor(reports.data?.next_cursor); }}>Older</Button></div></div>
      {importOpen ? <ImportReportModal tools={tools.data?.tools ?? []} engagements={engagements.data?.engagements ?? []} onClose={() => setImportOpen(false)} onImported={(report) => { setImportOpen(false); setNotice(report); void queryClient.invalidateQueries({ queryKey: ["reports"] }); void queryClient.invalidateQueries({ queryKey: ["metrics-summary"] }); }} /> : null}
    </div>
  );
}

function ImportReportModal({ tools, engagements, onClose, onImported }: { tools: Array<{ id: string; slug: string; name: string; admin_state: string; report_schema_version: string }>; engagements: Array<{ id: string; name: string; status: string }>; onClose: () => void; onImported: (report: Artifact) => void }) {
  const enabled = tools.filter((tool) => tool.admin_state === "enabled");
  const [toolID, setToolID] = useState(enabled[0]?.id ?? "");
  const selectedTool = tools.find((tool) => tool.id === toolID);
  const [title, setTitle] = useState("");
  const [schema, setSchema] = useState(selectedTool?.report_schema_version ?? "1.0");
  const [version, setVersion] = useState("");
  const [engagementID, setEngagementID] = useState("");
  const [content, setContent] = useState(sampleReport);
  const [localError, setLocalError] = useState<string | null>(null);
  const idempotencyKey = useMemo(() => crypto.randomUUID(), []);
  const mutation = useMutation({
    mutationFn: () => {
      const parsed = JSON.parse(content);
      return importReport({
        tool_id: toolID,
        engagement_id: engagementID || null,
        report_schema_version: schema,
        tool_version: version || null,
        title: title || `Imported ${selectedTool?.name ?? "assessment"} report`,
        content: parsed,
        metadata: { source: "dashboard-import" },
      }, idempotencyKey);
    },
  });
  return (
    <Modal open title="Import assessment report" description="The report must be normalized JSON from an enabled tool. Content is stored as data and never executed." onClose={onClose} wide>
      <form className="space-y-4" onSubmit={(event) => { event.preventDefault(); setLocalError(null); try { JSON.parse(content); } catch { setLocalError("Report content must be valid JSON."); return; } mutation.mutate(undefined, { onSuccess: onImported }); }}>
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        {localError ? <Alert variant="danger">{localError}</Alert> : null}
        {!enabled.length ? <Alert variant="warning">Enable a tool’s reporting integration before importing reports.</Alert> : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Tool" required><Select value={toolID} onChange={(e) => { setToolID(e.target.value); const tool = tools.find((t) => t.id === e.target.value); if (tool) setSchema(tool.report_schema_version); }}>{enabled.map((tool) => <option key={tool.id} value={tool.id}>{tool.name}</option>)}</Select></Field>
          <Field label="Report schema"><Input value={schema} onChange={(e) => setSchema(e.target.value)} /></Field>
          <Field label="Title"><Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Imported assessment report" /></Field>
          <Field label="Tool version (optional)"><Input value={version} onChange={(e) => setVersion(e.target.value)} /></Field>
          <Field label="Engagement (optional)"><Select value={engagementID} onChange={(e) => setEngagementID(e.target.value)}><option value="">No engagement</option>{engagements.filter((item) => item.status === "approved").map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</Select></Field>
        </div>
        <Field label="Report JSON" required><Textarea rows={14} className="font-mono text-xs" value={content} onChange={(e) => setContent(e.target.value)} /></Field>
        <div className="flex items-center justify-between gap-3"><p className="text-[10px] text-zinc-600">Idempotency key {idempotencyKey.slice(0, 8)}…</p><div className="flex gap-2"><Button variant="ghost" onClick={onClose}>Cancel</Button><Button type="submit" disabled={mutation.isPending || !toolID}>{mutation.isPending ? <Loader2 className="animate-spin" /> : <FilePlus2 />} Import</Button></div></div>
      </form>
    </Modal>
  );
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
