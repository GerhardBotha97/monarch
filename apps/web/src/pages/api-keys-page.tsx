import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy, KeyRound, Loader2, Plus, RefreshCw, Trash2 } from "lucide-react";
import { PageHeader } from "../components/page-header";
import { EmptyState, ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Checkbox } from "../components/ui/checkbox";
import { Field } from "../components/ui/field";
import { Input } from "../components/ui/input";
import { Modal } from "../components/ui/modal";
import { Skeleton } from "../components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";
import { createAPIKey, listAPIKeys, listServiceAccounts, revokeAPIKey, rotateAPIKey } from "../features/admin/api";
import { useAuth } from "../features/auth/useAuth";
import { errorMessage } from "../lib/api/client";
import { formatRelative, formatUTC } from "../lib/format";
import type { APIKey, APIKeyCreated } from "../lib/api/types";
import { PermissionDenied } from "./users-page";

const scopes = ["tools:read", "reports:read", "reports:import", "runs:read", "metrics:read", "audit:read"];
const expiryOptions = [30, 90, 180, 365, 0];

export function APIKeysPage() {
  const { can, user } = useAuth();
  const queryClient = useQueryClient();
  const canManage = can("apikeys:manage");
  const canCreateOwn = can("apikeys:create") || canManage;
  const [open, setOpen] = useState(false);
  const [secret, setSecret] = useState<APIKeyCreated | null>(null);
  const [revoking, setRevoking] = useState<APIKey | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const keys = useQuery({ queryKey: ["api-keys"], queryFn: listAPIKeys, enabled: canCreateOwn });
  const accounts = useQuery({ queryKey: ["service-accounts"], queryFn: listServiceAccounts, enabled: canManage });
  const revoke = useMutation({
    mutationFn: (id: string) => revokeAPIKey(id),
    onSuccess: () => {
      setRevoking(null);
      setNotice("API key revoked immediately.");
      void queryClient.invalidateQueries({ queryKey: ["api-keys"] });
    },
  });
  const rotate = useMutation({
    mutationFn: (id: string) => rotateAPIKey(id),
    onSuccess: (created) => {
      setSecret(created);
      void queryClient.invalidateQueries({ queryKey: ["api-keys"] });
    },
  });

  if (!canCreateOwn) return <PermissionDenied title="API Keys" />;

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Administration"
        title="API Keys"
        description="Scoped machine credentials. Secrets are shown once; only a keyed digest is stored."
        actions={canCreateOwn ? <Button size="sm" onClick={() => setOpen(true)}><Plus /> New API key</Button> : null}
      />
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {rotate.isError ? <Alert variant="danger">{errorMessage(rotate.error)}</Alert> : null}
      <Card>
        <CardHeader><CardTitle>Issued credentials</CardTitle><CardDescription>Revocation takes effect on the next request.</CardDescription></CardHeader>
        <CardContent className="p-0">
          {keys.isLoading ? <div className="p-5"><Skeleton className="h-24 w-full" /></div>
            : keys.isError ? <div className="p-5"><ErrorState message={errorMessage(keys.error)} onRetry={() => keys.refetch()} /></div>
            : !keys.data?.api_keys.length ? <EmptyState icon={<KeyRound className="size-8" />} title="No API keys" description="Create a scoped key for a service account." />
            : (
              <Table>
                <TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Owner</TableHead><TableHead>Scopes</TableHead><TableHead>Expiry / last use</TableHead><TableHead>Status</TableHead><TableHead className="text-right">Actions</TableHead></TableRow></TableHeader>
                <TableBody>
                  {keys.data.api_keys.map((key) => (
                    <TableRow key={key.id}>
                      <TableCell><p className="text-sm text-zinc-200">{key.name}</p><p className="font-mono text-[10px] text-zinc-600">{key.key_prefix}</p></TableCell>
                      <TableCell><span className="text-xs text-zinc-400">{key.service_account_name ?? (key.user_id ? "User key" : "—")}</span></TableCell>
                      <TableCell><div className="flex max-w-64 flex-wrap gap-1">{key.scopes.map((scope) => <Badge key={scope} variant="muted" className="font-mono text-[10px]">{scope}</Badge>)}</div></TableCell>
                      <TableCell><p className="text-xs text-zinc-400">{key.expires_at ? `Expires ${formatUTC(key.expires_at)}` : "No expiry"}</p><p className="text-[10px] text-zinc-600">{key.last_used_at ? `Used ${formatRelative(key.last_used_at)}` : "Never used"}</p></TableCell>
                      <TableCell><Badge variant={key.revoked_at ? "danger" : "success"}>{key.revoked_at ? "Revoked" : "Active"}</Badge></TableCell>
                      <TableCell><div className="flex justify-end gap-1">{(canManage || key.user_id === user?.id) && !key.revoked_at ? <><Button variant="ghost" size="sm" disabled={rotate.isPending} onClick={() => rotate.mutate(key.id)}><RefreshCw /> Rotate</Button><Button variant="ghost" size="sm" className="text-red-300" onClick={() => setRevoking(key)}><Trash2 /> Revoke</Button></> : null}</div></TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
        </CardContent>
      </Card>
      <CreateAPIKeyModal open={open} accounts={accounts.data?.service_accounts ?? []} canManage={canManage} onClose={() => setOpen(false)} onCreated={(created) => { setOpen(false); setSecret(created); void queryClient.invalidateQueries({ queryKey: ["api-keys"] }); }} />
      {secret ? <SecretModal created={secret} onClose={() => setSecret(null)} /> : null}
      {revoking ? <Modal open title={`Revoke ${revoking.name}?`} onClose={() => setRevoking(null)}><p className="text-sm text-zinc-400">The key stops authenticating immediately. The action is audited and cannot be undone.</p><div className="mt-4 flex justify-end gap-2"><Button variant="ghost" onClick={() => setRevoking(null)}>Cancel</Button><Button variant="destructive" disabled={revoke.isPending} onClick={() => revoke.mutate(revoking.id)}>{revoke.isPending ? <Loader2 className="animate-spin" /> : <Trash2 />} Revoke key</Button></div></Modal> : null}
    </div>
  );
}

function CreateAPIKeyModal({ open, accounts, canManage, onClose, onCreated }: { open: boolean; accounts: Array<{ id: string; name: string; is_active: boolean }>; canManage: boolean; onClose: () => void; onCreated: (key: APIKeyCreated) => void }) {
  const [name, setName] = useState("");
  const [ownerType, setOwnerType] = useState<"service_account" | "user">(canManage ? "service_account" : "user");
  const [accountID, setAccountID] = useState("");
  const [selectedScopes, setSelectedScopes] = useState<string[]>(["tools:read"]);
  const [expires, setExpires] = useState(90);
  const [rateLimit, setRateLimit] = useState(120);
  const [cidrs, setCidrs] = useState("");
  const mutation = useMutation({
    mutationFn: () => createAPIKey({
      name,
      owner_type: ownerType,
      service_account_id: ownerType === "service_account" ? accountID : undefined,
      scopes: selectedScopes,
      expires_in_days: expires,
      rate_limit_per_minute: rateLimit,
      allowed_cidrs: cidrs.split(",").map((value) => value.trim()).filter(Boolean),
    }),
  });
  return (
    <Modal open={open} title="Create API key" description="Secrets are displayed once and never recoverable." onClose={onClose} wide>
      <form className="space-y-4" onSubmit={(event) => { event.preventDefault(); mutation.mutate(undefined, { onSuccess: onCreated }); }}>
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        <Field label="Name" required><Input required value={name} onChange={(e) => setName(e.target.value)} /></Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Owner">
            <select className="h-9 w-full rounded-lg border border-zinc-700/80 bg-zinc-900/70 px-3 text-sm text-zinc-100" value={ownerType} onChange={(e) => setOwnerType(e.target.value as "service_account" | "user")}>
              {canManage ? <option value="service_account">Service account</option> : null}
              <option value="user">My user account</option>
            </select>
          </Field>
          {ownerType === "service_account" ? <Field label="Service account" required><select required className="h-9 w-full rounded-lg border border-zinc-700/80 bg-zinc-900/70 px-3 text-sm text-zinc-100" value={accountID} onChange={(e) => setAccountID(e.target.value)}><option value="">Select…</option>{accounts.filter((a) => a.is_active).map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}</select></Field> : null}
          <Field label="Expires in"><select className="h-9 w-full rounded-lg border border-zinc-700/80 bg-zinc-900/70 px-3 text-sm text-zinc-100" value={expires} onChange={(e) => setExpires(Number(e.target.value))}>{expiryOptions.map((days) => <option key={days} value={days}>{days === 0 ? "No expiry" : `${days} days`}</option>)}</select></Field>
          <Field label="Rate limit / minute"><Input type="number" min={1} max={10000} value={rateLimit} onChange={(e) => setRateLimit(Number(e.target.value))} /></Field>
        </div>
        <Field label="Scopes" required>
          <div className="grid gap-2 sm:grid-cols-2">{scopes.map((scope) => <label key={scope} className="flex items-center gap-2 rounded-lg border border-zinc-800 px-3 py-2 font-mono text-[11px] text-zinc-300"><Checkbox checked={selectedScopes.includes(scope)} onChange={(e) => setSelectedScopes(e.target.checked ? [...selectedScopes, scope] : selectedScopes.filter((v) => v !== scope))} />{scope}</label>)}</div>
        </Field>
        <Field label="Source CIDRs" hint="Optional comma-separated CIDRs. Empty means any source network."><Input value={cidrs} onChange={(e) => setCidrs(e.target.value)} placeholder="203.0.113.0/24, 2001:db8::/32" /></Field>
        <Button type="submit" className="w-full" disabled={mutation.isPending || !name || (ownerType === "service_account" && !accountID) || selectedScopes.length === 0}>{mutation.isPending ? <Loader2 className="animate-spin" /> : <Plus />} Create key</Button>
      </form>
    </Modal>
  );
}

function SecretModal({ created, onClose }: { created: APIKeyCreated; onClose: () => void }) {
  const [copied, setCopied] = useState(false);
  return (
    <Modal open title="Copy the API key now" description="This secret will not be shown again." onClose={onClose}>
      <Alert variant="warning" title="Store this securely">The gateway stores only a keyed digest of the secret.</Alert>
      <div className="mt-4 rounded-lg border border-zinc-800 bg-zinc-900/60 p-3">
        <code className="break-all font-mono text-xs text-amber-200">{created.secret}</code>
      </div>
      <Button className="mt-4 w-full" onClick={async () => { await navigator.clipboard.writeText(created.secret); setCopied(true); }}><Copy /> {copied ? "Copied" : "Copy secret"}</Button>
    </Modal>
  );
}
