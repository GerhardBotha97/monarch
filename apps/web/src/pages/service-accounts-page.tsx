import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Loader2, Plus, Power, PowerOff, ServerCog } from "lucide-react";
import { PageHeader } from "../components/page-header";
import { EmptyState, ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Field } from "../components/ui/field";
import { Input, Textarea } from "../components/ui/input";
import { Modal } from "../components/ui/modal";
import { Skeleton } from "../components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";
import { createServiceAccount, listServiceAccounts, updateServiceAccount } from "../features/admin/api";
import { useAuth } from "../features/auth/useAuth";
import { errorMessage } from "../lib/api/client";
import { formatRelative } from "../lib/format";
import { PermissionDenied } from "./users-page";

export function ServiceAccountsPage() {
  const { can } = useAuth();
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const accounts = useQuery({ queryKey: ["service-accounts"], queryFn: listServiceAccounts, enabled: can("service_accounts:manage") });
  const toggle = useMutation({
    mutationFn: (item: { id: string; active: boolean }) => updateServiceAccount(item.id, { is_active: item.active }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["service-accounts"] });
      void queryClient.invalidateQueries({ queryKey: ["audit"] });
    },
  });

  if (!can("service_accounts:manage")) return <PermissionDenied title="Service Accounts" />;

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Administration"
        title="Service Accounts"
        description="Machine identities for reporting and read-only API integrations. Disabling an account immediately invalidates its keys."
        actions={<Button size="sm" onClick={() => setOpen(true)}><Plus /> New service account</Button>}
      />
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {toggle.isError ? <Alert variant="danger">{errorMessage(toggle.error)}</Alert> : null}
      <Card>
        <CardHeader>
          <CardTitle>Machine identities</CardTitle>
          <CardDescription>API keys are issued against service accounts from the API Keys page.</CardDescription>
        </CardHeader>
        <CardContent className="p-0">
          {accounts.isLoading ? <div className="p-5"><Skeleton className="h-24 w-full" /></div>
            : accounts.isError ? <div className="p-5"><ErrorState message={errorMessage(accounts.error)} onRetry={() => accounts.refetch()} /></div>
            : !accounts.data?.service_accounts.length ? <EmptyState icon={<Bot className="size-8" />} title="No service accounts" description="Create one before issuing a machine API key." />
            : (
              <Table>
                <TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Description</TableHead><TableHead>Status</TableHead><TableHead>Created</TableHead><TableHead className="text-right">Action</TableHead></TableRow></TableHeader>
                <TableBody>
                  {accounts.data.service_accounts.map((item) => (
                    <TableRow key={item.id}>
                      <TableCell><div className="flex items-center gap-2"><ServerCog className="size-4 text-zinc-500" /><span className="text-sm text-zinc-200">{item.name}</span></div></TableCell>
                      <TableCell><span className="text-xs text-zinc-500">{item.description || "—"}</span></TableCell>
                      <TableCell><Badge variant={item.is_active ? "success" : "muted"}>{item.is_active ? "Active" : "Disabled"}</Badge></TableCell>
                      <TableCell><span className="text-xs text-zinc-500">{formatRelative(item.created_at)}</span></TableCell>
                      <TableCell>
                        <div className="flex justify-end">
                          <Button variant="ghost" size="sm" disabled={toggle.isPending} onClick={() => toggle.mutate({ id: item.id, active: !item.is_active })}>
                            {item.is_active ? <PowerOff /> : <Power />} {item.is_active ? "Disable" : "Enable"}
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
        </CardContent>
      </Card>
      <CreateServiceAccountModal open={open} onClose={() => setOpen(false)} onCreated={(name) => { setOpen(false); setNotice(`Service account ${name} created.`); void queryClient.invalidateQueries({ queryKey: ["service-accounts"] }); }} />
    </div>
  );
}

function CreateServiceAccountModal({ open, onClose, onCreated }: { open: boolean; onClose: () => void; onCreated: (name: string) => void }) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const mutation = useMutation({ mutationFn: () => createServiceAccount({ name, description }) });
  return (
    <Modal open={open} title="Create service account" onClose={onClose}>
      <form className="space-y-4" onSubmit={(event) => { event.preventDefault(); mutation.mutate(undefined, { onSuccess: (item) => onCreated(item.name) }); }}>
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        <Field label="Name" required><Input required value={name} onChange={(e) => setName(e.target.value)} /></Field>
        <Field label="Description"><Textarea rows={3} value={description} onChange={(e) => setDescription(e.target.value)} /></Field>
        <Button type="submit" className="w-full" disabled={mutation.isPending}>{mutation.isPending ? <Loader2 className="animate-spin" /> : <Plus />} Create</Button>
      </form>
    </Modal>
  );
}
