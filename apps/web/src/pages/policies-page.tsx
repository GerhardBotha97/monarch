import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileJson, ListChecks, Loader2, Plus, ShieldCheck, Trash2 } from "lucide-react";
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
import {
  createAllowlist, createPolicy, deleteAllowlist, listAllowlists, listPolicies, updateAllowlist, updatePolicy,
} from "../features/policies/api";
import { useAuth } from "../features/auth/useAuth";
import { errorMessage } from "../lib/api/client";
import type { Allowlist, Policy } from "../lib/api/types";

export function PoliciesPage() {
  const { can } = useAuth();
  const canManage = can("policies:manage");
  const queryClient = useQueryClient();
  const [policyModal, setPolicyModal] = useState<Policy | "new" | null>(null);
  const [allowlistModal, setAllowlistModal] = useState<Allowlist | "new" | null>(null);
  const [deleting, setDeleting] = useState<Allowlist | null>(null);
  const policies = useQuery({ queryKey: ["policies"], queryFn: listPolicies });
  const allowlists = useQuery({ queryKey: ["allowlists"], queryFn: listAllowlists });
  const remove = useMutation({
    mutationFn: (id: string) => deleteAllowlist(id),
    onSuccess: () => { setDeleting(null); void queryClient.invalidateQueries({ queryKey: ["allowlists"] }); },
  });
  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ["policies"] });
    void queryClient.invalidateQueries({ queryKey: ["allowlists"] });
    void queryClient.invalidateQueries({ queryKey: ["audit"] });
  };

  return (
    <div className="space-y-6">
      <PageHeader eyebrow="Governance" title="Policies & Allowlists" description="Versioned governance records and deny-by-default allowlists evaluated by the gateway." />

      <Card>
        <CardHeader className="flex-row items-start justify-between space-y-0">
          <div><CardTitle>Policies</CardTitle><CardDescription>Every edit creates a new immutable governance record. These documents are not evaluated by the gateway.</CardDescription></div>
          {canManage ? <Button size="sm" onClick={() => setPolicyModal("new")}><Plus /> New policy</Button> : null}
        </CardHeader>
        <CardContent className="p-0">
          {policies.isLoading ? <div className="p-5"><Skeleton className="h-24 w-full" /></div>
            : policies.isError ? <div className="p-5"><ErrorState message={errorMessage(policies.error)} onRetry={() => policies.refetch()} /></div>
            : !policies.data?.policies.length ? <EmptyState icon={<FileJson className="size-8" />} title="No policies" description="Create a versioned policy document." />
            : <Table><TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Type</TableHead><TableHead>Version</TableHead><TableHead>Status</TableHead><TableHead>Updated</TableHead><TableHead className="text-right">Action</TableHead></TableRow></TableHeader><TableBody>
                {policies.data.policies.map((item) => <TableRow key={item.id}><TableCell><p className="text-sm text-zinc-200">{item.name}</p><p className="max-w-72 truncate text-[11px] text-zinc-500">{item.description}</p></TableCell><TableCell><Badge variant="outline">{item.type}</Badge></TableCell><TableCell><span className="font-mono text-xs text-zinc-400">v{item.current_version}</span></TableCell><TableCell><Badge variant={item.enabled ? "success" : "muted"}>{item.enabled ? "Enabled" : "Disabled"}</Badge></TableCell><TableCell><span className="text-xs text-zinc-500">{new Date(item.updated_at).toLocaleDateString("en-GB", { timeZone: "UTC" })}</span></TableCell><TableCell><div className="flex justify-end">{canManage ? <Button variant="ghost" size="sm" onClick={() => setPolicyModal(item)}>Edit</Button> : null}</div></TableCell></TableRow>)}
              </TableBody></Table>}
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex-row items-start justify-between space-y-0">
          <div><CardTitle>Allowlists</CardTitle><CardDescription>Enabled client IP, user and tool allowlists are enforced at request and report-import boundaries.</CardDescription></div>
          {canManage ? <Button size="sm" onClick={() => setAllowlistModal("new")}><Plus /> New allowlist</Button> : null}
        </CardHeader>
        <CardContent className="p-0">
          {allowlists.isLoading ? <div className="p-5"><Skeleton className="h-24 w-full" /></div>
            : allowlists.isError ? <div className="p-5"><ErrorState message={errorMessage(allowlists.error)} onRetry={() => allowlists.refetch()} /></div>
            : !allowlists.data?.allowlists.length ? <EmptyState icon={<ListChecks className="size-8" />} title="No allowlists" description="No allowlist means access is not restricted by this control." />
            : <Table><TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Type</TableHead><TableHead>Entries</TableHead><TableHead>Status</TableHead><TableHead className="text-right">Actions</TableHead></TableRow></TableHeader><TableBody>
                {allowlists.data.allowlists.map((item) => <TableRow key={item.id}><TableCell><p className="text-sm text-zinc-200">{item.name}</p><p className="max-w-72 truncate text-[11px] text-zinc-500">{item.description}</p></TableCell><TableCell><Badge variant="outline">{item.type}</Badge></TableCell><TableCell><div className="flex max-w-72 flex-wrap gap-1">{item.entries.slice(0, 4).map((entry) => <Badge key={entry.id} variant="muted" className="font-mono text-[10px]">{entry.value}</Badge>)}{item.entries.length > 4 ? <Badge variant="muted">+{item.entries.length - 4}</Badge> : null}</div></TableCell><TableCell><Badge variant={item.enabled ? "success" : "muted"}>{item.enabled ? "Enabled" : "Disabled"}</Badge></TableCell><TableCell><div className="flex justify-end gap-1">{canManage ? <><Button variant="ghost" size="sm" onClick={() => setAllowlistModal(item)}>Edit</Button><Button variant="ghost" size="sm" className="text-red-300" onClick={() => setDeleting(item)}><Trash2 /></Button></> : null}</div></TableCell></TableRow>)}
              </TableBody></Table>}
        </CardContent>
      </Card>

      {policyModal ? <PolicyModal policy={policyModal === "new" ? null : policyModal} onClose={() => setPolicyModal(null)} onSaved={() => { setPolicyModal(null); refresh(); }} /> : null}
      {allowlistModal ? <AllowlistModal allowlist={allowlistModal === "new" ? null : allowlistModal} onClose={() => setAllowlistModal(null)} onSaved={() => { setAllowlistModal(null); refresh(); }} /> : null}
      {deleting ? <Modal open title={`Delete ${deleting.name}?`} onClose={() => setDeleting(null)}><p className="text-sm text-zinc-400">The allowlist and its entries are removed. Historical audit records remain.</p>{remove.isError ? <Alert variant="danger" className="mt-3">{errorMessage(remove.error)}</Alert> : null}<div className="mt-4 flex justify-end gap-2"><Button variant="ghost" onClick={() => setDeleting(null)}>Cancel</Button><Button variant="destructive" disabled={remove.isPending} onClick={() => remove.mutate(deleting.id)}>{remove.isPending ? <Loader2 className="animate-spin" /> : <Trash2 />} Delete</Button></div></Modal> : null}
    </div>
  );
}

function PolicyModal({ policy, onClose, onSaved }: { policy: Policy | null; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(policy?.name ?? "");
  const [type, setType] = useState(policy?.type ?? "access");
  const [description, setDescription] = useState(policy?.description ?? "");
  const [enabled, setEnabled] = useState(policy?.enabled ?? true);
  const [document, setDocument] = useState(JSON.stringify(policy?.document ?? { rules: [] }, null, 2));
  const [note, setNote] = useState("");
  const [jsonError, setJsonError] = useState<string | null>(null);
  const mutation = useMutation({
    mutationFn: (parsed: unknown) => policy
      ? updatePolicy(policy.id, { name, type, description, enabled, document: parsed, note })
      : createPolicy({ name, type, description, enabled, document: parsed, note }),
  });
  return (
    <Modal open title={policy ? `Edit ${policy.name}` : "New policy"} description="Policy documents are declarative JSON governance records. They are versioned and audited but are not executed by the gateway." onClose={onClose} wide>
      <form className="space-y-4" onSubmit={(event) => {
        event.preventDefault();
        try { const parsed = JSON.parse(document); setJsonError(null); mutation.mutate(parsed, { onSuccess: onSaved }); }
        catch { setJsonError("Document must be valid JSON."); }
      }}>
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        {jsonError ? <Alert variant="danger">{jsonError}</Alert> : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" required><Input required value={name} onChange={(e) => setName(e.target.value)} /></Field>
          <Field label="Type" required><Input required value={type} onChange={(e) => setType(e.target.value)} /></Field>
        </div>
        <Field label="Description"><Input value={description} onChange={(e) => setDescription(e.target.value)} /></Field>
        <label className="flex items-center gap-2 text-xs text-zinc-300"><input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="accent-amber-400" /> Policy enabled</label>
        <Field label="Document (JSON)" required><Textarea rows={12} className="font-mono text-xs" value={document} onChange={(e) => setDocument(e.target.value)} /></Field>
        <Field label="Change note"><Input value={note} onChange={(e) => setNote(e.target.value)} placeholder="Why this version changed" /></Field>
        <div className="flex justify-end gap-2"><Button variant="ghost" onClick={onClose}>Cancel</Button><Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />} Save policy</Button></div>
      </form>
    </Modal>
  );
}

function AllowlistModal({ allowlist, onClose, onSaved }: { allowlist: Allowlist | null; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(allowlist?.name ?? "");
  const [type, setType] = useState<Allowlist["type"]>(allowlist?.type ?? "client_ip");
  const [description, setDescription] = useState(allowlist?.description ?? "");
  const [enabled, setEnabled] = useState(allowlist?.enabled ?? true);
  const [entries, setEntries] = useState((allowlist?.entries ?? []).map((entry) => entry.value).join("\n"));
  const mutation = useMutation({
    mutationFn: () => {
      const body = { name, type, description, enabled, entries: entries.split("\n").map((value) => value.trim()).filter(Boolean) };
      return allowlist ? updateAllowlist(allowlist.id, body) : createAllowlist(body);
    },
  });
  return (
    <Modal open title={allowlist ? `Edit ${allowlist.name}` : "New allowlist"} description="Use one entry per line. Client IP allowlists accept addresses or CIDRs; user allowlists accept user IDs or email addresses; tool allowlists accept tool slugs." onClose={onClose}>
      <form className="space-y-4" onSubmit={(event) => { event.preventDefault(); mutation.mutate(undefined, { onSuccess: onSaved }); }}>
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        <Field label="Name" required><Input required value={name} onChange={(e) => setName(e.target.value)} /></Field>
        <Field label="Type"><Select value={type} onChange={(e) => setType(e.target.value as Allowlist["type"])}><option value="client_ip">Client IP</option><option value="tool">Tool</option><option value="user">User</option></Select></Field>
        <Field label="Description"><Input value={description} onChange={(e) => setDescription(e.target.value)} /></Field>
        <label className="flex items-center gap-2 text-xs text-zinc-300"><input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="accent-amber-400" /> Allowlist enabled</label>
        <Field label="Entries" required><Textarea rows={8} className="font-mono text-xs" required value={entries} onChange={(e) => setEntries(e.target.value)} placeholder="203.0.113.0/24" /></Field>
        <p className="text-[11px] leading-relaxed text-amber-300/80">An enabled allowlist that excludes your current user or client IP will block your next request. Include your own account or address when creating a restrictive list.</p>
        <div className="flex justify-end gap-2"><Button variant="ghost" onClick={onClose}>Cancel</Button><Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? <Loader2 className="animate-spin" /> : <Plus />} Save allowlist</Button></div>
      </form>
    </Modal>
  );
}
