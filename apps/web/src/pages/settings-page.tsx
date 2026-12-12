import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, Loader2, Plus, Save, Send, Settings2, Trash2 } from "lucide-react";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { EmptyState, ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Checkbox } from "../components/ui/checkbox";
import { Field } from "../components/ui/field";
import { Input, Select, Textarea } from "../components/ui/input";
import { Modal } from "../components/ui/modal";
import { Skeleton } from "../components/ui/skeleton";
import {
  createNotificationChannel, deleteNotificationChannel, getSettings, listNotificationChannels,
  listNotificationDeliveries, testNotificationChannel, updateNotificationChannel, updateSettings,
} from "../features/settings/api";
import { useAuth } from "../features/auth/useAuth";
import { errorMessage } from "../lib/api/client";
import { formatRelative } from "../lib/format";
import type { NotificationChannel } from "../lib/api/types";
import { PermissionDenied } from "./users-page";

const notificationEvents = ["run.completed", "run.failed", "run.cancelled", "report.imported", "tool.enabled", "tool.disabled", "tool.archived", "api_key.created", "api_key.revoked", "api_key.rotated", "policy.denied"];

export function SettingsPage() {
  const { can } = useAuth();
  const queryClient = useQueryClient();
  const [notice, setNotice] = useState<string | null>(null);
  const [editing, setEditing] = useState<NotificationChannel | "new" | null>(null);
  const [deleting, setDeleting] = useState<NotificationChannel | null>(null);
  const settings = useQuery({ queryKey: ["settings"], queryFn: getSettings, enabled: can("settings:manage") });
  const channels = useQuery({ queryKey: ["notifications"], queryFn: listNotificationChannels, enabled: can("notifications:manage") });
  const deliveries = useQuery({ queryKey: ["notification-deliveries"], queryFn: listNotificationDeliveries, enabled: can("notifications:manage") });
  const [values, setValues] = useState<Record<string, unknown>>({});
  useEffect(() => { if (settings.data) setValues(settings.data.settings); }, [settings.data]);
  const save = useMutation({
    mutationFn: () => updateSettings(values),
    onSuccess: () => { setNotice("Settings saved. Retention changes take effect on the next worker cycle."); void queryClient.invalidateQueries({ queryKey: ["settings"] }); void queryClient.invalidateQueries({ queryKey: ["audit"] }); },
  });
  const remove = useMutation({
    mutationFn: (id: string) => deleteNotificationChannel(id),
    onSuccess: () => { setDeleting(null); void queryClient.invalidateQueries({ queryKey: ["notifications"] }); },
  });
  const test = useMutation({ mutationFn: (id: string) => testNotificationChannel(id) });

  if (!can("settings:manage")) return <PermissionDenied title="Settings" />;
  const setting = (key: string, fallback: unknown) => values[key] ?? fallback;

  return (
    <div className="space-y-6">
      <PageHeader eyebrow="Administration" title="Settings" description="Administrator-managed retention, report limits, authentication policy and notification delivery." actions={<Button size="sm" disabled={save.isPending} onClick={() => save.mutate()}>{save.isPending ? <Loader2 className="animate-spin" /> : <Save />} Save settings</Button>} />
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {save.isError ? <Alert variant="danger">{errorMessage(save.error)}</Alert> : null}
      {settings.isLoading ? <Skeleton className="h-64 w-full" /> : settings.isError ? <ErrorState message={errorMessage(settings.error)} onRetry={() => settings.refetch()} /> : (
        <Card>
          <CardHeader><CardTitle className="flex items-center gap-2"><Settings2 className="size-4 text-zinc-500" /> Platform settings</CardTitle><CardDescription>All changes are audited. Infrastructure-only values remain environment-controlled.</CardDescription></CardHeader>
          <CardContent className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            <Field label="Run retention (days)"><Input type="number" min={1} max={3650} value={Number(setting("retention.run_days", 365))} onChange={(e) => setValues((v) => ({ ...v, "retention.run_days": Number(e.target.value) }))} /></Field>
            <Field label="Log retention (days)"><Input type="number" min={1} max={3650} value={Number(setting("retention.log_days", 90))} onChange={(e) => setValues((v) => ({ ...v, "retention.log_days": Number(e.target.value) }))} /></Field>
            <Field label="Report retention (days)"><Input type="number" min={1} max={3650} value={Number(setting("retention.report_days", 365))} onChange={(e) => setValues((v) => ({ ...v, "retention.report_days": Number(e.target.value) }))} /></Field>
            <Field label="Audit retention (days)"><Input type="number" min={1} max={3650} value={Number(setting("retention.audit_days", 365))} onChange={(e) => setValues((v) => ({ ...v, "retention.audit_days": Number(e.target.value) }))} /></Field>
            <Field label="Max report size (MB)"><Input type="number" min={1} max={100} value={Number(setting("limits.max_report_size_mb", 25))} onChange={(e) => setValues((v) => ({ ...v, "limits.max_report_size_mb": Number(e.target.value) }))} /></Field>
            <div className="space-y-3 rounded-lg border border-zinc-800 p-3">
              <label className="flex items-center gap-2 text-xs text-zinc-300"><Checkbox checked={Boolean(setting("auth.admin_mfa_required", false))} onChange={(e) => setValues((v) => ({ ...v, "auth.admin_mfa_required": e.target.checked }))} /> Require admin MFA enrollment</label>
              <p className="text-[10px] leading-relaxed text-zinc-600">Enroll privileged accounts first. Unenrolled administrators are restricted to the MFA gate on their next request.</p>
              <label className="flex items-center gap-2 text-xs text-zinc-300"><Checkbox checked={Boolean(setting("notifications.enabled", true))} onChange={(e) => setValues((v) => ({ ...v, "notifications.enabled": e.target.checked }))} /> Enable notifications</label>
            </div>
          </CardContent>
        </Card>
      )}

      {can("notifications:manage") ? (
        <>
          <Card>
            <CardHeader className="flex-row items-start justify-between space-y-0"><div><CardTitle className="flex items-center gap-2"><Bell className="size-4 text-zinc-500" /> Notification channels</CardTitle><CardDescription>Signed webhook, Slack and SMTP delivery. Destinations are restricted to HTTPS outside development.</CardDescription></div><Button size="sm" onClick={() => setEditing("new")}><Plus /> New channel</Button></CardHeader>
            <CardContent className="p-0">
              {channels.isLoading ? <div className="p-5"><Skeleton className="h-20 w-full" /></div> : channels.isError ? <div className="p-5"><ErrorState message={errorMessage(channels.error)} onRetry={() => channels.refetch()} /></div> : !channels.data?.channels.length ? <EmptyState icon={<Bell className="size-8" />} title="No notification channels" description="Add a webhook, Slack webhook or SMTP recipient group." /> : (
                <div className="divide-y divide-zinc-800/60">
                  {channels.data.channels.map((channel) => (
                    <div key={channel.id} className="flex flex-col gap-3 px-5 py-3 sm:flex-row sm:items-center sm:justify-between">
                      <div><div className="flex items-center gap-2"><p className="text-sm text-zinc-200">{channel.name}</p><Badge variant="outline">{channel.kind}</Badge><Badge variant={channel.enabled ? "success" : "muted"}>{channel.enabled ? "Enabled" : "Disabled"}</Badge></div><div className="mt-1 flex flex-wrap gap-1">{channel.events.slice(0, 5).map((event) => <span key={event} className="font-mono text-[10px] text-zinc-600">{event}</span>)}</div></div>
                      <div className="flex gap-1"><Button variant="ghost" size="sm" disabled={test.isPending} onClick={() => test.mutate(channel.id)}><Send /> Test</Button><Button variant="ghost" size="sm" onClick={() => setEditing(channel)}>Edit</Button><Button variant="ghost" size="sm" className="text-red-300" onClick={() => setDeleting(channel)}><Trash2 /></Button></div>
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
            {test.isError ? <div className="border-t border-zinc-800 p-4"><Alert variant="danger">{errorMessage(test.error)}</Alert></div> : null}
            {test.isSuccess ? <div className="border-t border-zinc-800 p-4"><Alert variant="success">Test notification delivered.</Alert></div> : null}
          </Card>

          <Card>
            <CardHeader><CardTitle>Recent deliveries</CardTitle><CardDescription>Delivery attempts and failure details.</CardDescription></CardHeader>
            <CardContent className="space-y-2">
              {deliveries.isLoading ? <Skeleton className="h-24 w-full" /> : !deliveries.data?.deliveries.length ? <p className="text-xs text-zinc-500">No deliveries yet.</p> : deliveries.data.deliveries.map((delivery) => (
                <div key={delivery.id} className="flex flex-col gap-2 rounded-lg border border-zinc-800 px-3 py-2 sm:flex-row sm:items-center sm:justify-between">
                  <div><p className="text-xs text-zinc-300">{delivery.channel_name} <span className="font-mono text-[10px] text-zinc-600">{delivery.event}</span></p><p className="text-[10px] text-zinc-600">{formatRelative(delivery.created_at)} · {delivery.attempts} attempt(s){delivery.last_error ? ` · ${delivery.last_error}` : ""}</p></div>
                  <StateBadge value={delivery.status} />
                </div>
              ))}
            </CardContent>
          </Card>
        </>
      ) : null}

      {editing ? <NotificationModal channel={editing === "new" ? null : editing} onClose={() => setEditing(null)} onSaved={() => { setEditing(null); void queryClient.invalidateQueries({ queryKey: ["notifications"] }); }} /> : null}
      {deleting ? <Modal open title={`Delete ${deleting.name}?`} onClose={() => setDeleting(null)}><p className="text-sm text-zinc-400">The channel and delivery history are removed.</p>{remove.isError ? <Alert variant="danger" className="mt-3">{errorMessage(remove.error)}</Alert> : null}<div className="mt-4 flex justify-end gap-2"><Button variant="ghost" onClick={() => setDeleting(null)}>Cancel</Button><Button variant="destructive" disabled={remove.isPending} onClick={() => remove.mutate(deleting.id)}><Trash2 /> Delete</Button></div></Modal> : null}
    </div>
  );
}

function NotificationModal({ channel, onClose, onSaved }: { channel: NotificationChannel | null; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(channel?.name ?? "");
  const [kind, setKind] = useState<NotificationChannel["kind"]>(channel?.kind ?? "webhook");
  const [config, setConfig] = useState(JSON.stringify(channel?.config ?? {}, null, 2));
  const [events, setEvents] = useState<string[]>(channel?.events ?? ["run.completed", "run.failed", "report.imported"]);
  const [enabled, setEnabled] = useState(channel?.enabled ?? true);
  const [jsonError, setJsonError] = useState<string | null>(null);
  const mutation = useMutation({
    mutationFn: (parsed: Record<string, unknown>) => channel
      ? updateNotificationChannel(channel.id, { name, kind, config: parsed, events, enabled })
      : createNotificationChannel({ name, kind, config: parsed, events, enabled }),
  });
  return (
    <Modal open title={channel ? `Edit ${channel.name}` : "New notification channel"} description='Config examples: webhook {"url":"https://…","secret":"…"}; slack {"webhook_url":"https://…"}; email {"to":["soc@example.com"]}.' onClose={onClose} wide>
      <form className="space-y-4" onSubmit={(event) => { event.preventDefault(); try { const parsed = JSON.parse(config); setJsonError(null); mutation.mutate(parsed, { onSuccess: onSaved }); } catch { setJsonError("Config must be valid JSON."); } }}>
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        {jsonError ? <Alert variant="danger">{jsonError}</Alert> : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" required><Input required value={name} onChange={(e) => setName(e.target.value)} /></Field>
          <Field label="Kind"><Select value={kind} onChange={(e) => setKind(e.target.value as NotificationChannel["kind"])}><option value="webhook">Webhook</option><option value="slack">Slack</option><option value="email">Email</option></Select></Field>
        </div>
        <Field label="Config JSON" required><Textarea rows={5} className="font-mono text-xs" value={config} onChange={(e) => setConfig(e.target.value)} /></Field>
        <Field label="Events" required><div className="grid gap-2 sm:grid-cols-2">{notificationEvents.map((event) => <label key={event} className="flex items-center gap-2 rounded-lg border border-zinc-800 px-3 py-1.5 font-mono text-[10px] text-zinc-300"><Checkbox checked={events.includes(event)} onChange={(e) => setEvents(e.target.checked ? [...events, event] : events.filter((value) => value !== event))} />{event}</label>)}</div></Field>
        <label className="flex items-center gap-2 text-xs text-zinc-300"><Checkbox checked={enabled} onChange={(e) => setEnabled(e.target.checked)} /> Channel enabled</label>
        <div className="flex justify-end gap-2"><Button variant="ghost" onClick={onClose}>Cancel</Button><Button type="submit" disabled={mutation.isPending || !name || !events.length}>{mutation.isPending ? <Loader2 className="animate-spin" /> : <Save />} Save channel</Button></div>
      </form>
    </Modal>
  );
}
