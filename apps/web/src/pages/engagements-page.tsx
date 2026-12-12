import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, Plus, Scale, ShieldCheck } from "lucide-react";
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
import { createEngagement, listEngagements, updateEngagement, type EngagementInput } from "../features/policies/api";
import { useAuth } from "../features/auth/useAuth";
import { errorMessage } from "../lib/api/client";
import { formatDateUTC } from "../lib/format";
import type { Engagement } from "../lib/api/types";

const statuses: Array<Engagement["status"]> = ["draft", "approved", "rejected", "expired"];

export function EngagementsPage() {
  const { can, user } = useAuth();
  const canManage = can("policies:manage");
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<Engagement | "new" | null>(null);
  const items = useQuery({ queryKey: ["engagements"], queryFn: listEngagements, refetchInterval: 15_000 });
  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Governance"
        title="Engagements"
        description="Authorization records and scope approvals. A report import may reference an approved engagement but never grants access to an external system."
        actions={canManage ? <Button size="sm" onClick={() => setEditing("new")}><Plus /> Register engagement</Button> : null}
      />
      <Card>
        <CardHeader><CardTitle>Engagement register</CardTitle><CardDescription>{items.data?.engagements.length ?? 0} records.</CardDescription></CardHeader>
        <CardContent className="p-0">
          {items.isLoading ? <div className="p-5"><Skeleton className="h-24 w-full" /></div>
            : items.isError ? <div className="p-5"><ErrorState message={errorMessage(items.error)} onRetry={() => items.refetch()} /></div>
            : !items.data?.engagements.length ? <EmptyState icon={<Scale className="size-8" />} title="No engagements" description="Register the authorization and scope for an assessment." />
            : (
              <Table>
                <TableHeader><TableRow><TableHead>Engagement</TableHead><TableHead>Client</TableHead><TableHead>Status</TableHead><TableHead>Validity</TableHead><TableHead>Linked</TableHead><TableHead>Owner</TableHead><TableHead className="text-right">Action</TableHead></TableRow></TableHeader>
                <TableBody>
                  {items.data.engagements.map((item) => (
                    <TableRow key={item.id}>
                      <TableCell><p className="text-sm text-zinc-200">{item.name}</p><p className="max-w-72 truncate text-[11px] text-zinc-500">{item.scope || "No scope recorded"}</p></TableCell>
                      <TableCell><span className="text-xs text-zinc-400">{item.client_name || "—"}</span></TableCell>
                      <TableCell><Badge variant={item.status === "approved" ? "success" : item.status === "rejected" ? "danger" : item.status === "expired" ? "muted" : "warning"}>{item.status}</Badge></TableCell>
                      <TableCell><span className="text-xs text-zinc-500">{item.valid_from ? formatDateUTC(item.valid_from) : "—"} → {item.valid_until ? formatDateUTC(item.valid_until) : "—"}</span></TableCell>
                      <TableCell>
                        <div className="flex gap-2 text-xs">
                          <Link to="/runs" className="text-amber-300 hover:text-amber-200">{item.run_count} {item.run_count === 1 ? "run" : "runs"}</Link>
                          <span className="text-zinc-600">·</span>
                          <Link to="/reports" className="text-amber-300 hover:text-amber-200">{item.report_count} {item.report_count === 1 ? "report" : "reports"}</Link>
                        </div>
                      </TableCell>
                      <TableCell><span className="text-xs text-zinc-500">{item.owner_email ?? "—"}</span></TableCell>
                      <TableCell><div className="flex justify-end">{canManage ? <Button variant="ghost" size="sm" onClick={() => setEditing(item)}>Edit</Button> : null}</div></TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
        </CardContent>
      </Card>
      {editing ? (
        <EngagementModal
          engagement={editing === "new" ? null : editing}
          defaultOwner={user?.id}
          onClose={() => setEditing(null)}
          onSaved={() => { setEditing(null); void queryClient.invalidateQueries({ queryKey: ["engagements"] }); void queryClient.invalidateQueries({ queryKey: ["audit"] }); }}
        />
      ) : null}
    </div>
  );
}

function EngagementModal({ engagement, defaultOwner, onClose, onSaved }: { engagement: Engagement | null; defaultOwner?: string; onClose: () => void; onSaved: () => void }) {
  const [form, setForm] = useState<EngagementInput>({
    name: engagement?.name ?? "",
    client_name: engagement?.client_name ?? "",
    owner_id: engagement?.owner_id ?? defaultOwner ?? null,
    status: engagement?.status ?? "draft",
    authorization_evidence: engagement?.authorization_evidence ?? "",
    scope: engagement?.scope ?? "",
    valid_from: engagement?.valid_from ? engagement.valid_from.slice(0, 10) : "",
    valid_until: engagement?.valid_until ? engagement.valid_until.slice(0, 10) : "",
    review_notes: engagement?.review_notes ?? "",
  });
  const mutation = useMutation({
    mutationFn: () => engagement ? updateEngagement(engagement.id, form) : createEngagement(form),
  });
  const set = <K extends keyof EngagementInput>(key: K, value: EngagementInput[K]) => setForm((current) => ({ ...current, [key]: value }));
  return (
    <Modal open title={engagement ? "Edit engagement" : "Register engagement"} description="Record authorization evidence and approved scope. This is governance metadata, not a verification of target ownership." onClose={onClose} wide>
      <form className="space-y-4" onSubmit={(event) => { event.preventDefault(); mutation.mutate(undefined, { onSuccess: onSaved }); }}>
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" required><Input required value={form.name} onChange={(e) => set("name", e.target.value)} /></Field>
          <Field label="Client"><Input value={form.client_name} onChange={(e) => set("client_name", e.target.value)} /></Field>
          <Field label="Status"><Select value={form.status} onChange={(e) => set("status", e.target.value as Engagement["status"])}>{statuses.map((status) => <option key={status} value={status}>{status}</option>)}</Select></Field>
          <Field label="Validity"><div className="grid grid-cols-2 gap-2"><Input type="date" value={form.valid_from} onChange={(e) => set("valid_from", e.target.value)} /><Input type="date" value={form.valid_until} onChange={(e) => set("valid_until", e.target.value)} /></div></Field>
        </div>
        <Field label="Approved scope"><Textarea rows={4} value={form.scope} onChange={(e) => set("scope", e.target.value)} /></Field>
        <Field label="Authorization evidence" hint="Reference to signed authorization, ticket or approval record."><Textarea rows={3} value={form.authorization_evidence} onChange={(e) => set("authorization_evidence", e.target.value)} /></Field>
        <Field label="Review notes"><Textarea rows={2} value={form.review_notes} onChange={(e) => set("review_notes", e.target.value)} /></Field>
        <div className="flex justify-end gap-2"><Button variant="ghost" onClick={onClose}>Cancel</Button><Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />} Save engagement</Button></div>
      </form>
    </Modal>
  );
}
