import { useQuery } from "@tanstack/react-query";
import { Link, useParams } from "react-router-dom";
import { ArrowLeft, Download, FileJson, ShieldCheck } from "lucide-react";
import { PageHeader } from "../components/page-header";
import { ErrorState } from "../components/states";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Skeleton } from "../components/ui/skeleton";
import { getReport, reportExportURL } from "../features/reports/api";
import { errorMessage } from "../lib/api/client";
import { formatUTC } from "../lib/format";

export function ReportDetailPage() {
  const { id = "" } = useParams<{ id: string }>();
  const report = useQuery({ queryKey: ["report", id], queryFn: () => getReport(id), enabled: Boolean(id) });
  if (report.isLoading) return <div className="space-y-6"><Skeleton className="h-28 w-full" /><Skeleton className="h-96 w-full" /></div>;
  if (report.isError || !report.data) return <div className="space-y-4"><Link to="/reports" className="text-sm text-amber-300">← Reports</Link><ErrorState message={errorMessage(report.error)} onRetry={() => report.refetch()} /></div>;
  const item = report.data;
  return (
    <div className="space-y-6">
      <div>
        <Link to="/reports" className="mb-4 inline-flex items-center gap-1 text-xs text-zinc-400 hover:text-amber-200"><ArrowLeft className="size-3.5" /> Reports</Link>
        <PageHeader eyebrow={`${item.tool_slug ?? "unlinked"} · imported report`} title={item.name} description="Imported content is inert data. No HTML or script is rendered from the report." actions={<a href={reportExportURL(item.id)}><Button variant="outline" size="sm"><Download /> Export JSON</Button></a>} />
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant="outline"><FileJson className="size-3" /> {item.content_type}</Badge>
        <Badge variant="muted">{item.size_bytes.toLocaleString()} bytes</Badge>
        {item.run_id ? <Link to={`/runs/${item.run_id}`}><Badge variant="info">Run {item.run_id.slice(0, 8)}…</Badge></Link> : null}
        <span className="ml-auto text-[11px] text-zinc-600">Imported {formatUTC(item.created_at)}</span>
      </div>
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-[1.6fr_1fr]">
        <Card>
          <CardHeader><CardTitle>Report content</CardTitle><CardDescription>Rendered as plain text. Treat imported content as untrusted.</CardDescription></CardHeader>
          <CardContent>
            <pre className="max-h-[36rem] overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-4 font-mono text-[11px] leading-relaxed text-zinc-300">{JSON.stringify(item.content, null, 2)}</pre>
          </CardContent>
        </Card>
        <div className="space-y-4">
          <Card>
            <CardHeader><CardTitle>Integrity</CardTitle></CardHeader>
            <CardContent className="space-y-3">
              <Meta label="Report ID" value={item.id} />
              <Meta label="SHA-256" value={item.sha256} />
              <Meta label="Tool" value={item.tool_name ?? "—"} />
              <Meta label="Run" value={item.run_id ?? "—"} />
              <Meta label="Expires" value={item.expires_at ? formatUTC(item.expires_at) : "No expiry"} />
            </CardContent>
          </Card>
          <Card className="border-emerald-400/15 bg-emerald-400/[0.025]">
            <CardContent className="flex items-start gap-2 p-5 text-[11px] leading-relaxed text-emerald-100/70"><ShieldCheck className="mt-0.5 size-4 shrink-0 text-emerald-300/80" /> The report is stored in PostgreSQL as normalized JSON and is never executed by Monarch.</CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}

function Meta({ label, value }: { label: string; value: string }) {
  return <div><p className="text-[10px] uppercase tracking-[0.12em] text-zinc-600">{label}</p><p className="mt-1 break-all font-mono text-[11px] text-zinc-300">{value}</p></div>;
}
