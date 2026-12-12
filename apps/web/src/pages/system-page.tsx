import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  Database,
  Globe2,
  KeyRound,
  Laptop,
  Loader2,
  LockKeyhole,
  RefreshCw,
  Server,
  ShieldCheck,
  Trash2,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { PageHeader } from "../components/page-header";
import { ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Input } from "../components/ui/input";
import { Label } from "../components/ui/label";
import { Skeleton } from "../components/ui/skeleton";
import { changePassword, fetchSessions, revokeSession } from "../features/auth/api";
import { useAuth } from "../features/auth/useAuth";
import { fetchReadiness, fetchSystemInfo } from "../features/platform/api";
import { mfaDisable, mfaEnable, mfaSetup } from "../features/settings/api";
import { errorMessage } from "../lib/api/client";
import { formatRelative, formatUTC, formatUptime } from "../lib/format";

export function SystemPage() {
  const { identity, session } = useAuth();
  const queryClient = useQueryClient();

  const system = useQuery({ queryKey: ["system-info"], queryFn: fetchSystemInfo, refetchInterval: 30_000 });
  const readiness = useQuery({ queryKey: ["readiness"], queryFn: fetchReadiness, refetchInterval: 30_000 });
  const sessions = useQuery({ queryKey: ["sessions"], queryFn: fetchSessions });

  const revoke = useMutation({
    mutationFn: revokeSession,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["sessions"] });
      void queryClient.invalidateQueries({ queryKey: ["metrics-summary"] });
    },
  });

  const info = system.data;
  const ready = readiness.data?.status === "ready";

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Platform"
        title="System"
        description="Gateway, database, identity and session status. Secrets and credential material are never exposed."
        actions={
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              void system.refetch();
              void readiness.refetch();
              void sessions.refetch();
            }}
          >
            <RefreshCw /> Refresh
          </Button>
        }
      />

      <section className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <InfoCard
          icon={Activity}
          label="Gateway"
          value={system.isLoading ? undefined : ready ? "Operational" : "Degraded"}
          detail={info ? `${info.environment} · v${info.version}` : "—"}
          tone={ready ? "success" : "warning"}
        />
        <InfoCard
          icon={Database}
          label="Database"
          value={system.isLoading ? undefined : info?.database === "ready" ? "Ready" : "Unavailable"}
          detail="PostgreSQL · readiness checked"
          tone={info?.database === "ready" ? "success" : "warning"}
        />
        <InfoCard
          icon={Server}
          label="Uptime"
          value={system.isLoading ? undefined : formatUptime(info?.uptime_seconds ?? 0)}
          detail={info ? `Since ${formatUTC(info.started_at)}` : "—"}
          tone="info"
        />
        <InfoCard
          icon={Globe2}
          label="Workspace"
          value={info?.workspace.name ?? "—"}
          detail={info ? `${info.workspace.slug} · ${info.workspace.id.slice(0, 8)}…` : "—"}
          tone="neutral"
        />
      </section>

      {system.isError ? <ErrorState message={errorMessage(system.error)} onRetry={() => system.refetch()} /> : null}
      {readiness.isError ? (
        <Alert variant="warning" title="Readiness probe failed">
          {errorMessage(readiness.error)}
        </Alert>
      ) : null}

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Session policy</CardTitle>
            <CardDescription>Applied server-side to all dashboard sessions.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <PolicyRow label="Idle timeout" value={info ? `${info.session_idle_minutes} minutes` : "—"} />
            <PolicyRow label="Absolute lifetime" value={info ? `${info.session_max_hours} hours` : "—"} />
            <PolicyRow label="Cookie mode" value="HTTP-only · SameSite=Lax" />
            <PolicyRow label="Session storage" value="PostgreSQL · hashed token" />
            <PolicyRow label="Origin validation" value="Required for unsafe requests" />
            <PolicyRow label="Authentication limits" value="5 attempts per minute per IP and email" />
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Security boundaries</CardTitle>
            <CardDescription>Invariants enforced by the platform.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <BoundaryRow text="Deny access unless explicitly authorized by backend RBAC" />
            <BoundaryRow text="Plaintext passwords and session tokens are never persisted" />
            <BoundaryRow text="No arbitrary imported commands or offensive execution API" />
            <BoundaryRow text="Tool manifests are declarative metadata only" />
            <BoundaryRow text="Imported reports are treated as data, not instructions" />
            <BoundaryRow text="Workspace isolation enforced in application queries" />
          </CardContent>
        </Card>
      </div>

      <ChangePasswordCard />
      <MFACard />

      <Card>
        <CardHeader className="flex-row items-start justify-between space-y-0">
          <div>
            <CardTitle>Active sessions</CardTitle>
            <CardDescription>Sessions for the current identity. The current session is marked.</CardDescription>
          </div>
          <Badge variant="outline">{sessions.data?.sessions.length ?? 0} active</Badge>
        </CardHeader>
        <CardContent className="max-h-96 space-y-2 overflow-y-auto pr-1">
          {revoke.isError ? <Alert variant="danger">{errorMessage(revoke.error)}</Alert> : null}
          {sessions.isLoading ? (
            <Skeleton className="h-32 w-full" />
          ) : sessions.isError ? (
            <ErrorState message={errorMessage(sessions.error)} onRetry={() => sessions.refetch()} />
          ) : (
            sessions.data?.sessions.map((item) => {
              const current = item.id === session?.id;
              return (
                <div
                  key={item.id}
                  className="flex flex-col gap-3 rounded-lg border border-zinc-800/80 bg-zinc-950/40 px-3.5 py-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="flex items-start gap-3">
                    <div className="flex size-8 shrink-0 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900">
                      <Laptop className="size-4 text-zinc-500" />
                    </div>
                    <div className="min-w-0">
                      <p className="truncate text-xs text-zinc-300">
                        {item.user_agent || "Unknown client"}
                        {current ? <Badge variant="success" className="ml-2">This session</Badge> : null}
                      </p>
                      <p className="mt-0.5 text-[11px] text-zinc-500">
                        {item.ip_address || "Unknown IP"} · last seen{" "}
                        <span title={formatUTC(item.last_seen_at)}>{formatRelative(item.last_seen_at)}</span> · expires{" "}
                        {formatUTC(item.expires_at)}
                      </p>
                    </div>
                  </div>
                  {!current ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      className="text-red-300 hover:bg-red-500/10 hover:text-red-200"
                      disabled={revoke.isPending}
                      onClick={() => revoke.mutate(item.id)}
                    >
                      {revoke.isPending ? <Loader2 className="animate-spin" /> : <Trash2 />}
                      Revoke
                    </Button>
                  ) : null}
                </div>
              );
            })
          )}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Current identity</CardTitle>
            <CardDescription>Backend-derived roles and permissions for this request context.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex items-center gap-3">
              <div className="flex size-10 items-center justify-center rounded-lg bg-amber-400/15 text-sm font-semibold text-amber-200">
                {(identity?.user.display_name ?? "M").slice(0, 1).toUpperCase()}
              </div>
              <div>
                <p className="text-sm font-medium text-zinc-100">{identity?.user.display_name}</p>
                <p className="text-xs text-zinc-500">{identity?.user.email}</p>
              </div>
            </div>
            <div>
              <p className="text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500">Roles</p>
              <div className="mt-2 flex flex-wrap gap-1.5">
                {identity?.roles.map((role) => (
                  <Badge key={role} variant="outline" className="capitalize">
                    {role.replaceAll("_", " ")}
                  </Badge>
                ))}
              </div>
            </div>
            <div>
              <p className="text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500">Permissions</p>
              <div className="mt-2 flex flex-wrap gap-1.5">
                {identity?.permissions.map((permission) => (
                  <Badge key={permission} variant="muted" className="font-mono text-[10px]">
                    <KeyRound className="size-2.5" /> {permission}
                  </Badge>
                ))}
              </div>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Platform coverage</CardTitle>
            <CardDescription>Implemented controls and the remaining hardening work.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex items-start gap-2.5">
              <ShieldCheck className="mt-0.5 size-4 shrink-0 text-emerald-300/80" />
              <p className="text-xs leading-relaxed text-zinc-400">
                <span className="font-medium text-zinc-200">Delivered:</span> authentication, MFA, RBAC,
                OIDC hook, three tool registrations, runs, reports, policies, API keys, notifications,
                audit and Prometheus metrics.
              </p>
            </div>
            <div className="flex items-start gap-2.5">
              <Activity className="mt-0.5 size-4 shrink-0 text-amber-300/80" />
              <p className="text-xs leading-relaxed text-zinc-400">
                <span className="font-medium text-zinc-200">Next:</span> PostgreSQL row-level security,
                distributed rate limiting, SIEM exports, object storage for large artifacts and
                high-availability Kubernetes.
              </p>
            </div>
            <div className="flex items-start gap-2.5">
              <Database className="mt-0.5 size-4 shrink-0 text-zinc-500" />
              <p className="text-xs leading-relaxed text-zinc-400">
                <span className="font-medium text-zinc-200">Operations:</span> automated backups and
                restore drills, TLS automation, retention verification and image supply-chain signing.
              </p>
            </div>
            <div className="flex flex-wrap gap-1.5 border-t border-zinc-800/70 pt-4">
              <Badge variant="muted">RLS</Badge>
              <Badge variant="muted">SIEM</Badge>
              <Badge variant="muted">S3 artifacts</Badge>
              <Badge variant="muted">Kubernetes HA</Badge>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

function InfoCard({
  icon: Icon,
  label,
  value,
  detail,
  tone,
}: {
  icon: LucideIcon;
  label: string;
  value: string | undefined;
  detail: string;
  tone: "success" | "warning" | "info" | "neutral";
}) {
  const toneClass =
    tone === "success"
      ? "text-emerald-300"
      : tone === "warning"
        ? "text-orange-300"
        : tone === "info"
          ? "text-sky-300"
          : "text-zinc-200";

  return (
    <Card className="p-5">
      <div className="flex items-start justify-between">
        <p className="text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500">{label}</p>
        <Icon className="size-4 text-zinc-600" />
      </div>
      {value === undefined ? (
        <Skeleton className="mt-3 h-7 w-24" />
      ) : (
        <p className={`mt-2.5 text-lg font-semibold tracking-tight ${toneClass}`}>{value}</p>
      )}
      <p className="mt-1 truncate text-[11px] text-zinc-500">{detail}</p>
    </Card>
  );
}

function PolicyRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-4 text-xs">
      <span className="text-zinc-500">{label}</span>
      <span className="text-right font-medium text-zinc-300">{value}</span>
    </div>
  );
}

function BoundaryRow({ text }: { text: string }) {
  return (
    <div className="flex items-start gap-2.5">
      <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-emerald-300/70" />
      <p className="text-xs leading-relaxed text-zinc-400">{text}</p>
    </div>
  );
}

function MFACard() {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  const [setup, setSetup] = useState<{ secret: string; otpauth_url: string } | null>(null);
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [recovery, setRecovery] = useState<string[] | null>(null);
  const start = useMutation({ mutationFn: mfaSetup, onSuccess: setSetup });
  const enable = useMutation({
    mutationFn: () => mfaEnable(code),
    onSuccess: (result) => {
      setRecovery(result.recovery_codes);
      setSetup(null);
      setCode("");
      void queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });
  const disable = useMutation({
    mutationFn: () => mfaDisable(password, code),
    onSuccess: () => {
      setPassword("");
      setCode("");
      void queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });
  const enabled = user?.mfa_enabled;
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2"><ShieldCheck className="size-3.5 text-zinc-500" /> Multi-factor authentication</CardTitle>
        <CardDescription>Protect local password sign-in with TOTP. Enterprise SSO relies on the identity provider’s MFA policy.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex items-center justify-between"><span className="text-xs text-zinc-400">Status</span><Badge variant={enabled ? "success" : "muted"}>{enabled ? "Enabled" : "Not enrolled"}</Badge></div>
        {start.isError ? <Alert variant="danger">{errorMessage(start.error)}</Alert> : null}
        {enable.isError ? <Alert variant="danger">{errorMessage(enable.error)}</Alert> : null}
        {disable.isError ? <Alert variant="danger">{errorMessage(disable.error)}</Alert> : null}
        {recovery ? (
          <div className="space-y-2 rounded-lg border border-amber-400/25 bg-amber-400/[0.04] p-3">
            <p className="text-xs font-medium text-amber-100">Recovery codes — store these offline now</p>
            <div className="grid grid-cols-2 gap-1 font-mono text-[11px] text-amber-200/80 sm:grid-cols-5">{recovery.map((value) => <span key={value}>{value}</span>)}</div>
            <Button variant="outline" size="sm" onClick={async () => { await navigator.clipboard.writeText(recovery.join("\n")); }}>Copy codes</Button>
          </div>
        ) : null}
        {enabled ? (
          <form className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end" onSubmit={(event) => { event.preventDefault(); disable.mutate(); }}>
            <div className="space-y-1.5"><Label htmlFor="mfa-disable-password" className="normal-case tracking-normal">Password</Label><Input id="mfa-disable-password" type="password" value={password} onChange={(e) => setPassword(e.target.value)} /></div>
            <div className="space-y-1.5"><Label htmlFor="mfa-disable-code" className="normal-case tracking-normal">Authenticator or recovery code</Label><Input id="mfa-disable-code" value={code} onChange={(e) => setCode(e.target.value)} /></div>
            <Button type="submit" variant="outline" disabled={disable.isPending || !password || !code}>{disable.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />} Disable MFA</Button>
          </form>
        ) : setup ? (
          <div className="space-y-3">
            <Alert variant="info" title="Add this secret to your authenticator">Secret: <span className="font-mono">{setup.secret}</span></Alert>
            <p className="break-all font-mono text-[10px] text-zinc-500">{setup.otpauth_url}</p>
            <form className="flex gap-2" onSubmit={(event) => { event.preventDefault(); enable.mutate(); }}>
              <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="Six-digit code" inputMode="numeric" />
              <Button type="submit" disabled={enable.isPending || code.length < 6}>{enable.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />} Verify</Button>
            </form>
          </div>
        ) : (
          <Button variant="outline" size="sm" disabled={start.isPending} onClick={() => start.mutate()}>{start.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />} Set up authenticator</Button>
        )}
      </CardContent>
    </Card>
  );
}

function ChangePasswordCard() {
  const queryClient = useQueryClient();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);
  const [changed, setChanged] = useState(false);

  const mutation = useMutation({
    mutationFn: changePassword,
    onSuccess: () => {
      setCurrent("");
      setNext("");
      setConfirm("");
      setLocalError(null);
      setChanged(true);
      void queryClient.invalidateQueries({ queryKey: ["sessions"] });
    },
  });

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setChanged(false);
    setLocalError(null);
    if (!current) {
      setLocalError("Enter your current password.");
      return;
    }
    if (next.length < 15) {
      setLocalError("The new password must be at least 15 characters.");
      return;
    }
    if (next !== confirm) {
      setLocalError("The new password and confirmation do not match.");
      return;
    }
    if (next === current) {
      setLocalError("The new password must differ from the current password.");
      return;
    }
    mutation.mutate({ current_password: current, new_password: next });
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <LockKeyhole className="size-3.5 text-zinc-500" /> Change password
        </CardTitle>
        <CardDescription>
          Rotate the bootstrap credential or any local account password. Other active sessions are
          revoked when the change commits.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={submit} className="grid grid-cols-1 gap-3 md:grid-cols-[1fr_1fr_1fr_auto] md:items-end">
          <div className="space-y-1.5">
            <Label htmlFor="current-password" className="normal-case tracking-normal">
              Current password
            </Label>
            <Input
              id="current-password"
              type="password"
              autoComplete="current-password"
              value={current}
              onChange={(event) => setCurrent(event.target.value)}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="new-password" className="normal-case tracking-normal">
              New password
            </Label>
            <Input
              id="new-password"
              type="password"
              autoComplete="new-password"
              value={next}
              onChange={(event) => setNext(event.target.value)}
              placeholder="At least 15 characters"
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="confirm-password" className="normal-case tracking-normal">
              Confirm new password
            </Label>
            <Input
              id="confirm-password"
              type="password"
              autoComplete="new-password"
              value={confirm}
              onChange={(event) => setConfirm(event.target.value)}
            />
          </div>
          <Button type="submit" size="sm" disabled={mutation.isPending}>
            {mutation.isPending ? <Loader2 className="animate-spin" /> : <KeyRound />}
            Update password
          </Button>
        </form>
        {localError ? (
          <Alert variant="danger" className="mt-3">
            {localError}
          </Alert>
        ) : null}
        {mutation.isError ? (
          <Alert variant="danger" className="mt-3">
            {errorMessage(mutation.error)}
          </Alert>
        ) : null}
        {changed ? (
          <Alert variant="success" className="mt-3">
            Password changed. Other sessions were revoked and the event was audited.
          </Alert>
        ) : null}
      </CardContent>
    </Card>
  );
}
