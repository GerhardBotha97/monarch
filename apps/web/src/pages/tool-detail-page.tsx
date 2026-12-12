import { useEffect, useState, type FormEvent } from "react";
import type * as React from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  Archive,
  BookOpen,
  CheckCircle2,
  ExternalLink,
  FileCode2,
  FileWarning,
  Loader2,
  Lock,
  Pencil,
  Power,
  PowerOff,
  ShieldCheck,
  Tag,
  X,
} from "lucide-react";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { ErrorState, EmptyState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Input } from "../components/ui/input";
import { Label } from "../components/ui/label";
import { Skeleton } from "../components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";
import { Textarea } from "../components/ui/input";
import { listAuditEvents } from "../features/audit/api";
import { useAuth } from "../features/auth/useAuth";
import {
  createToolVersion,
  getTool,
  listToolVersions,
  setToolState,
  updateTool,
  type Tool,
  type ToolStateAction,
} from "../features/tools/api";
import { errorMessage, type Schemas } from "../lib/api/client";
import { formatRelative, formatUTC, humanizeAction } from "../lib/format";
import { cn } from "../lib/utils";

export function ToolDetailPage() {
  const { id = "" } = useParams<{ id: string }>();
  const { can } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const canManage = can("tools:manage");
  const canAudit = can("audit:read");

  const [notice, setNotice] = useState<string | null>(null);
  const [archiveConfirm, setArchiveConfirm] = useState(false);
  const [showVersionForm, setShowVersionForm] = useState(false);
  const [editingMetadata, setEditingMetadata] = useState(false);

  const tool = useQuery({
    queryKey: ["tool", id],
    queryFn: () => getTool(id),
    enabled: Boolean(id),
  });
  const versions = useQuery({
    queryKey: ["tool", id, "versions"],
    queryFn: () => listToolVersions(id),
    enabled: Boolean(id),
  });
  const audit = useQuery({
    queryKey: ["audit", "tool", tool.data?.id],
    queryFn: () => listAuditEvents({ resourceType: "tool", resourceId: tool.data!.id, limit: 8 }),
    enabled: canAudit && Boolean(tool.data?.id),
  });

  useEffect(() => {
    setNotice(null);
    setArchiveConfirm(false);
    setShowVersionForm(false);
    setEditingMetadata(false);
  }, [id]);

  function refreshAfterChange() {
    void queryClient.invalidateQueries({ queryKey: ["tool", id] });
    void queryClient.invalidateQueries({ queryKey: ["tools"] });
    void queryClient.invalidateQueries({ queryKey: ["metrics-summary"] });
    void queryClient.invalidateQueries({ queryKey: ["audit"] });
  }

  const stateMutation = useMutation({
    mutationFn: (action: ToolStateAction) => {
      if (!tool.data) throw new Error("Tool is not loaded");
      return setToolState(tool.data.id, action);
    },
    onSuccess: (updated, action) => {
      queryClient.setQueryData(["tool", id], updated);
      refreshAfterChange();
      setArchiveConfirm(false);
      setNotice(
        action === "enable"
          ? "Reporting integration enabled. The change was recorded in the audit log."
          : action === "disable"
            ? "Reporting integration disabled. Existing history remains available."
            : "Tool archived. Historical versions and audit records were retained.",
      );
    },
  });

  const updateMutation = useMutation({
    mutationFn: (body: Schemas["UpdateToolRequest"]) => updateTool(id, body),
    onSuccess: (updated) => {
      queryClient.setQueryData(["tool", id], updated);
      refreshAfterChange();
      setEditingMetadata(false);
      setNotice("Tool metadata updated.");
    },
  });

  const versionMutation = useMutation({
    mutationFn: (body: Schemas["CreateToolVersionRequest"]) => createToolVersion(id, body),
    onSuccess: (created) => {
      refreshAfterChange();
      void queryClient.invalidateQueries({ queryKey: ["tool", id, "versions"] });
      setShowVersionForm(false);
      setNotice(`Version ${created.version} registered as unverified.`);
    },
  });

  if (tool.isLoading) {
    return (
      <div className="space-y-6">
        <Skeleton className="h-28 w-full" />
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-[1.6fr_1fr]">
          <Skeleton className="h-80 w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      </div>
    );
  }

  if (tool.isError || !tool.data) {
    return (
      <div className="space-y-6">
        <Button variant="ghost" size="sm" onClick={() => navigate("/tools")}>
          <ArrowLeft /> Back
        </Button>
        <ErrorState
          title="Tool not found"
          message={errorMessage(tool.error)}
          onRetry={() => tool.refetch()}
        />
        <Link to="/tools" className="text-sm text-amber-300 hover:text-amber-200">
          Return to the tool registry
        </Link>
      </div>
    );
  }

  const item = tool.data;
  const archived = item.admin_state === "archived";

  return (
    <div className="space-y-6">
      <div>
        <Button variant="ghost" size="sm" className="-ml-2 mb-4 text-zinc-400" onClick={() => navigate("/tools")}>
          <ArrowLeft /> Tool Registry
        </Button>
        <PageHeader
          eyebrow={`${item.integration_type} · ${item.slug}`}
          title={item.name}
          description={item.description || "No description recorded."}
          actions={
            canManage && !archived ? (
              <>
                {item.admin_state === "enabled" ? (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={stateMutation.isPending}
                    onClick={() => stateMutation.mutate("disable")}
                  >
                    <PowerOff /> Disable integration
                  </Button>
                ) : (
                  <Button
                    size="sm"
                    disabled={stateMutation.isPending}
                    onClick={() => stateMutation.mutate("enable")}
                  >
                    <Power /> Enable integration
                  </Button>
                )}
                <Button
                  variant="ghost"
                  size="sm"
                  className="text-red-300 hover:bg-red-500/10 hover:text-red-200"
                  disabled={stateMutation.isPending}
                  onClick={() => setArchiveConfirm(true)}
                >
                  <Archive /> Archive
                </Button>
              </>
            ) : (
              <Badge variant={archived ? "outline" : "muted"}>
                {archived ? "Archived · immutable" : "Read only"}
              </Badge>
            )
          }
        />
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <StateBadge value={item.admin_state} />
        <StateBadge value={item.installation_state} />
        <StateBadge value={item.health_state} />
        <StateBadge value={item.version_state} />
        <Badge variant="outline">License: {item.license}</Badge>
        <span className="ml-auto text-[11px] text-zinc-600">
          Updated <span title={formatUTC(item.updated_at)}>{formatRelative(item.updated_at)}</span>
        </span>
      </div>
      <p className="text-[11px] text-zinc-500">
        Report imports require Admin state Enabled. Installation and health states are advisory and do not block imports.
      </p>

      {notice ? (
        <Alert variant="success">
          <div className="flex items-start justify-between gap-3">
            <span>{notice}</span>
            <button
              type="button"
              className="rounded p-0.5 text-emerald-300/70 hover:text-emerald-200"
              onClick={() => setNotice(null)}
              aria-label="Dismiss message"
            >
              <X className="size-3.5" />
            </button>
          </div>
        </Alert>
      ) : null}

      {stateMutation.isError ? <Alert variant="danger" title="State change failed">{errorMessage(stateMutation.error)}</Alert> : null}

      {archiveConfirm ? (
        <Card className="border-red-400/30 bg-red-400/[0.04] p-4">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
            <div className="flex gap-3">
              <AlertTriangle className="mt-0.5 size-4 shrink-0 text-red-300" />
              <div>
                <p className="text-sm font-medium text-red-100">Archive {item.name}?</p>
                <p className="mt-1 max-w-xl text-xs leading-relaxed text-red-200/70">
                  The tool becomes immutable and its reporting integration is disabled. Versions,
                  reports and audit history are retained. This action cannot be reversed through the
                  API.
                </p>
              </div>
            </div>
            <div className="flex shrink-0 gap-2">
              <Button variant="ghost" size="sm" onClick={() => setArchiveConfirm(false)}>
                Cancel
              </Button>
              <Button
                variant="destructive"
                size="sm"
                disabled={stateMutation.isPending}
                onClick={() => stateMutation.mutate("archive")}
              >
                {stateMutation.isPending ? <Loader2 className="animate-spin" /> : <Archive />}
                Confirm archive
              </Button>
            </div>
          </div>
        </Card>
      ) : null}

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-[1.6fr_1fr]">
        <div className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>Integration record</CardTitle>
              <CardDescription>Declarative metadata and current lifecycle state.</CardDescription>
            </CardHeader>
            <CardContent>
              <dl className="grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2">
                <Detail label="Integration type" value={item.integration_type} mono />
                <Detail label="Vendor" value={item.vendor || "—"} />
                <Detail label="License" value={item.license} />
                <Detail label="Report schema" value={item.report_schema_version || "—"} mono />
                <Detail label="Current version" value={item.current_version ?? "Not reported"} mono />
                <Detail label="Supported formats" value={item.supported_formats.join(", ") || "—"} />
                <Detail label="Tool ID" value={item.id} mono className="sm:col-span-2" />
              </dl>
              <div className="mt-6 border-t border-zinc-800/70 pt-4">
                <p className="text-[11px] font-medium uppercase tracking-[0.14em] text-zinc-500">
                  Capabilities
                </p>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {item.capabilities.length ? (
                    item.capabilities.map((capability) => (
                      <Badge key={capability} variant="outline">
                        {capability}
                      </Badge>
                    ))
                  ) : (
                    <span className="text-xs text-zinc-500">None declared.</span>
                  )}
                </div>
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="flex-row items-start justify-between space-y-0">
              <div>
                <CardTitle>Version history</CardTitle>
                <CardDescription>
                  Versions are recorded at registration time and remain historical records.
                </CardDescription>
              </div>
              {canManage && !archived ? (
                <Button variant="outline" size="sm" onClick={() => setShowVersionForm((value) => !value)}>
                  {showVersionForm ? <X /> : <Tag />}
                  {showVersionForm ? "Close" : "Register version"}
                </Button>
              ) : null}
            </CardHeader>
            <CardContent className="space-y-4">
              {showVersionForm && canManage && !archived ? (
                <VersionForm
                  defaultSchema={item.report_schema_version}
                  pending={versionMutation.isPending}
                  error={versionMutation.error}
                  onCancel={() => setShowVersionForm(false)}
                  onSubmit={(body) => versionMutation.mutate(body)}
                />
              ) : null}

              {versions.isLoading ? (
                <Skeleton className="h-28 w-full" />
              ) : versions.isError ? (
                <ErrorState message={errorMessage(versions.error)} onRetry={() => versions.refetch()} />
              ) : !versions.data?.versions.length ? (
                <EmptyState
                  icon={<FileCode2 className="size-7" />}
                  title="No versions registered"
                  description="The upstream version is pending independent validation. Register a version only when it has been confirmed."
                />
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Version</TableHead>
                      <TableHead>Verification</TableHead>
                      <TableHead>Report schema</TableHead>
                      <TableHead>Source</TableHead>
                      <TableHead>Registered</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {versions.data.versions.map((version) => (
                      <TableRow key={version.id}>
                        <TableCell>
                          <span className="font-mono text-xs text-zinc-200">{version.version}</span>
                          {version.container_image ? (
                            <p className="mt-1 max-w-48 truncate font-mono text-[10px] text-zinc-600">
                              {version.container_image}
                            </p>
                          ) : null}
                        </TableCell>
                        <TableCell>
                          <StateBadge value={version.verification_status} />
                        </TableCell>
                        <TableCell>
                          <span className="font-mono text-xs text-zinc-400">{version.report_schema_version || "—"}</span>
                        </TableCell>
                        <TableCell>
                          {version.source_repository ? (
                            <a
                              href={version.source_repository}
                              target="_blank"
                              rel="noreferrer noopener"
                              className="inline-flex items-center gap-1 text-xs text-amber-300 hover:text-amber-200"
                            >
                              Repository <ExternalLink className="size-3" />
                            </a>
                          ) : (
                            <span className="text-xs text-zinc-600">—</span>
                          )}
                        </TableCell>
                        <TableCell title={formatUTC(version.registered_at)}>
                          <span className="text-xs text-zinc-500">{formatRelative(version.registered_at)}</span>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Audit trail</CardTitle>
              <CardDescription>Administrative events recorded against this tool.</CardDescription>
            </CardHeader>
            <CardContent>
              {!canAudit ? (
                <div className="flex items-center gap-2 text-xs text-zinc-500">
                  <Lock className="size-4" /> Your role does not include audit:read.
                </div>
              ) : audit.isLoading ? (
                <Skeleton className="h-24 w-full" />
              ) : audit.isError ? (
                <ErrorState message={errorMessage(audit.error)} onRetry={() => audit.refetch()} />
              ) : !audit.data?.events.length ? (
                <p className="py-4 text-xs text-zinc-500">No events recorded for this tool yet.</p>
              ) : (
                <div className="divide-y divide-zinc-800/60">
                  {audit.data.events.map((event) => (
                    <div key={event.id} className="flex items-center gap-3 py-2.5">
                      <Activity className="size-3.5 shrink-0 text-zinc-600" />
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-xs text-zinc-300">{humanizeAction(event.action)}</p>
                        <p className="mt-0.5 text-[11px] text-zinc-500">
                          {event.actor_email ?? event.actor_type}
                          {" · "}
                          <span title={formatUTC(event.created_at)}>{formatRelative(event.created_at)}</span>
                        </p>
                      </div>
                      <StateBadge value={event.outcome} />
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>
        </div>

        <div className="space-y-4">
          <Card>
            <CardHeader className="flex-row items-start justify-between space-y-0">
              <div>
                <CardTitle>Documentation</CardTitle>
                <CardDescription>Upstream references require independent validation.</CardDescription>
              </div>
              {canManage && !archived ? (
                <Button variant="ghost" size="icon" onClick={() => setEditingMetadata((value) => !value)} aria-label="Edit metadata">
                  {editingMetadata ? <X /> : <Pencil />}
                </Button>
              ) : null}
            </CardHeader>
            <CardContent className="space-y-4">
              {!editingMetadata ? (
                item.homepage || item.user_guide ? (
                  <div className="space-y-2">
                    {item.homepage ? <DocLink label="Homepage" href={item.homepage} /> : null}
                    {item.user_guide ? <DocLink label="User guide" href={item.user_guide} /> : null}
                  </div>
                ) : (
                  <div className="flex items-start gap-2.5 rounded-lg border border-orange-400/20 bg-orange-400/[0.04] p-3">
                    <FileWarning className="mt-0.5 size-4 shrink-0 text-orange-300" />
                    <div>
                      <p className="text-xs font-medium text-orange-200">Documentation pending validation</p>
                      <p className="mt-1 text-[11px] leading-relaxed text-orange-200/60">
                        No upstream documentation links have been verified for this registration.
                      </p>
                    </div>
                  </div>
                )
              ) : (
                <MetadataForm
                  tool={item}
                  pending={updateMutation.isPending}
                  error={updateMutation.error}
                  onCancel={() => setEditingMetadata(false)}
                  onSubmit={(body) => updateMutation.mutate(body)}
                />
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Governance posture</CardTitle>
              <CardDescription>Controls applied to this registration.</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <GovernanceRow label="Registration source" value="Declarative manifest" />
              <GovernanceRow label="Execution interface" value="None exposed" />
              <GovernanceRow label="State changes" value="Audited in transaction" />
              <GovernanceRow label="Archived history" value="Retained" />
              <GovernanceRow label="Manifest mutation" value="Administrative state preserved" />
            </CardContent>
          </Card>

          <Card className="border-zinc-800/80">
            <CardHeader>
              <CardTitle>Boundary</CardTitle>
              <CardDescription>
                This record is metadata only. Monarch does not execute Strix or dispatch it against
                external targets.
              </CardDescription>
            </CardHeader>
            <CardContent className="flex items-start gap-2 text-[11px] leading-relaxed text-zinc-500">
              <ShieldCheck className="mt-0.5 size-4 shrink-0 text-emerald-300/70" />
              Imported reports and tool output are treated as untrusted data in later phases.
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}

function Detail({
  label,
  value,
  mono,
  className,
}: {
  label: string;
  value: string;
  mono?: boolean;
  className?: string;
}) {
  return (
    <div className={className}>
      <dt className="text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500">{label}</dt>
      <dd className={cn("mt-1 break-all text-sm text-zinc-200", mono && "font-mono text-xs")}>{value}</dd>
    </div>
  );
}

function DocLink({ label, href }: { label: string; href: string }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer noopener"
      className="flex items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950/50 px-3 py-2.5 text-xs text-zinc-300 transition-colors hover:border-zinc-700 hover:text-amber-200"
    >
      <span className="flex items-center gap-2">
        <BookOpen className="size-3.5 text-zinc-500" />
        {label}
      </span>
      <ExternalLink className="size-3.5 text-zinc-600" />
    </a>
  );
}

function GovernanceRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-4 text-xs">
      <span className="text-zinc-500">{label}</span>
      <span className="text-right font-medium text-zinc-300">{value}</span>
    </div>
  );
}

function VersionForm({
  defaultSchema,
  pending,
  error,
  onSubmit,
  onCancel,
}: {
  defaultSchema: string;
  pending: boolean;
  error: unknown;
  onSubmit: (body: Schemas["CreateToolVersionRequest"]) => void;
  onCancel: () => void;
}) {
  const [version, setVersion] = useState("");
  const [sourceRepository, setSourceRepository] = useState("");
  const [releaseNotes, setReleaseNotes] = useState("");
  const [schema, setSchema] = useState(defaultSchema);
  const [containerImage, setContainerImage] = useState("");
  const [containerDigest, setContainerDigest] = useState("");

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!version.trim()) return;
    onSubmit({
      version: version.trim(),
      source_repository: sourceRepository.trim() || null,
      release_notes_url: releaseNotes.trim() || null,
      report_schema_version: schema.trim(),
      container_image: containerImage.trim() || null,
      container_digest: containerDigest.trim() || null,
    });
  }

  return (
    <form onSubmit={submit} className="space-y-4 rounded-lg border border-zinc-800 bg-zinc-950/50 p-4">
      <div className="flex items-center justify-between">
        <p className="text-xs font-medium uppercase tracking-[0.14em] text-zinc-400">Register version</p>
        <Badge variant="muted">Unverified by default</Badge>
      </div>
      {error ? <Alert variant="danger">{errorMessage(error)}</Alert> : null}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Field label="Version" required>
          <Input value={version} onChange={(event) => setVersion(event.target.value)} placeholder="1.0.0" required />
        </Field>
        <Field label="Report schema">
          <Input value={schema} onChange={(event) => setSchema(event.target.value)} placeholder="1.0" />
        </Field>
        <Field label="Source repository">
          <Input
            value={sourceRepository}
            onChange={(event) => setSourceRepository(event.target.value)}
            placeholder="https://…"
            type="url"
          />
        </Field>
        <Field label="Release notes URL">
          <Input value={releaseNotes} onChange={(event) => setReleaseNotes(event.target.value)} placeholder="https://…" type="url" />
        </Field>
        <Field label="Container image">
          <Input value={containerImage} onChange={(event) => setContainerImage(event.target.value)} placeholder="registry/image:tag" />
        </Field>
        <Field label="Container digest">
          <Input value={containerDigest} onChange={(event) => setContainerDigest(event.target.value)} placeholder="sha256:…" />
        </Field>
      </div>
      <div className="flex justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={onCancel} disabled={pending}>
          Cancel
        </Button>
        <Button type="submit" size="sm" disabled={pending || !version.trim()}>
          {pending ? <Loader2 className="animate-spin" /> : <CheckCircle2 />}
          Register version
        </Button>
      </div>
    </form>
  );
}

function MetadataForm({
  tool,
  pending,
  error,
  onSubmit,
  onCancel,
}: {
  tool: Tool;
  pending: boolean;
  error: unknown;
  onSubmit: (body: Schemas["UpdateToolRequest"]) => void;
  onCancel: () => void;
}) {
  const [name, setName] = useState(tool.name);
  const [description, setDescription] = useState(tool.description);
  const [vendor, setVendor] = useState(tool.vendor);
  const [license, setLicense] = useState(tool.license);
  const [homepage, setHomepage] = useState(tool.homepage ?? "");
  const [userGuide, setUserGuide] = useState(tool.user_guide ?? "");

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onSubmit({
      name: name.trim(),
      description: description.trim(),
      vendor: vendor.trim(),
      license: license.trim(),
      homepage: homepage.trim(),
      user_guide: userGuide.trim(),
    });
  }

  return (
    <form onSubmit={submit} className="space-y-3.5">
      {error ? <Alert variant="danger">{errorMessage(error)}</Alert> : null}
      <Field label="Name" required>
        <Input value={name} onChange={(event) => setName(event.target.value)} required maxLength={120} />
      </Field>
      <Field label="Description">
        <Textarea value={description} onChange={(event) => setDescription(event.target.value)} maxLength={2000} rows={4} />
      </Field>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Field label="Vendor">
          <Input value={vendor} onChange={(event) => setVendor(event.target.value)} />
        </Field>
        <Field label="License">
          <Input value={license} onChange={(event) => setLicense(event.target.value)} />
        </Field>
      </div>
      <Field label="Homepage">
        <Input value={homepage} onChange={(event) => setHomepage(event.target.value)} placeholder="https://…" type="url" />
      </Field>
      <Field label="User guide">
        <Input value={userGuide} onChange={(event) => setUserGuide(event.target.value)} placeholder="https://…" type="url" />
      </Field>
      <p className="text-[10px] leading-relaxed text-zinc-600">
        Leave a documentation field empty to record that it is still pending validation.
      </p>
      <div className="flex justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={onCancel} disabled={pending}>
          Cancel
        </Button>
        <Button type="submit" size="sm" disabled={pending || !name.trim()}>
          {pending ? <Loader2 className="animate-spin" /> : <CheckCircle2 />}
          Save metadata
        </Button>
      </div>
    </form>
  );
}

function Field({
  label,
  required,
  children,
}: {
  label: string;
  required?: boolean;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-1.5">
      <Label className="normal-case tracking-normal text-zinc-400">
        {label}
        {required ? <span className="ml-1 text-amber-400">*</span> : null}
      </Label>
      {children}
    </div>
  );
}
