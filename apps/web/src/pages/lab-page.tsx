import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import {
  Ban, ExternalLink, FlaskConical, KeyRound, Loader2, Play, Plus, RefreshCw, ShieldAlert, Terminal, Trash2, Upload,
} from "lucide-react";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Checkbox } from "../components/ui/checkbox";
import { Field } from "../components/ui/field";
import { Input, Select, Textarea } from "../components/ui/input";
import { Skeleton } from "../components/ui/skeleton";
import { useAuth } from "../features/auth/useAuth";
import { cancelArtexRun, cancelStrixRun, clearLabLLM, createLabTarget, deleteLabTarget, importArtexFindings, importStrixFindings, labStatus, listArtexRuns, listLabTargets, listStrixRuns, saveLabLLM, startArtexRun, startStrixRun, strixEventURL } from "../features/lab/api";
import { errorMessage } from "../lib/api/client";
import { formatRelative } from "../lib/format";
import type { Artifact, LabRun } from "../lib/api/types";
import { PermissionDenied } from "./users-page";

export function LabPage() {
  const { can } = useAuth();
  const queryClient = useQueryClient();
  const [mode, setMode] = useState<"quick" | "standard" | "deep">("quick");
  const [target, setTarget] = useState("");
  const [newTargetURL, setNewTargetURL] = useState("");
  const [newTargetLabel, setNewTargetLabel] = useState("");
  const [selected, setSelected] = useState<string | null>(null);
  const [logs, setLogs] = useState<string[]>([]);
  const [streamState, setStreamState] = useState<"idle" | "connecting" | "live" | "closed" | "error">("idle");
  const [imported, setImported] = useState<Artifact | null>(null);
  const [llmModel, setLLMModel] = useState("deepseek-v4.1-flash");
  const [llmBase, setLLMBase] = useState("https://opencode.ai/inference/go/openai/v1");
  const [llmKey, setLLMKey] = useState("");
  const [llmLoaded, setLLMLoaded] = useState(false);
  const [maxTurns, setMaxTurns] = useState("");
  const [maxBudget, setMaxBudget] = useState("");
  const [failOn, setFailOn] = useState("info");
  const [instruction, setInstruction] = useState("");
  const [skills, setSkills] = useState("");
  const [artexTimeout, setArtexTimeout] = useState("900");
  const [artexTurbo, setArtexTurbo] = useState(true);
  const [artexCoverage, setArtexCoverage] = useState(true);
  const [artexTaskMode, setArtexTaskMode] = useState<"goal" | "coverage">("goal");
  const [artexCoverageProfile, setArtexCoverageProfile] = useState("web_api");
  const [artexPlanQuiet, setArtexPlanQuiet] = useState(true);
  const [artexImported, setArtexImported] = useState<Artifact | null>(null);

  const status = useQuery({ queryKey: ["lab-status"], queryFn: labStatus, refetchInterval: 15_000 });
  const labTargets = useQuery({ queryKey: ["lab-targets"], queryFn: listLabTargets, enabled: status.data?.enabled === true });
  const runs = useQuery({ queryKey: ["lab-runs"], queryFn: listStrixRuns, enabled: status.data?.controller === true, refetchInterval: 5000 });
  const artexRuns = useQuery({ queryKey: ["lab-artex-runs"], queryFn: listArtexRuns, enabled: status.data?.controller === true && status.data?.controller_status?.artex === true, refetchInterval: 8000 });
  const start = useMutation({
    mutationFn: () => startStrixRun(mode, {
      target,
      max_turns: maxTurns.trim() ? Number(maxTurns) : undefined,
      max_budget: maxBudget.trim() ? Number(maxBudget) : undefined,
      fail_on: failOn,
      instruction: instruction.trim() || undefined,
      skills: skills.split(",").map((value) => value.trim()).filter(Boolean),
    }),
    onSuccess: (run) => {
      setSelected(run.id);
      setLogs([]);
      setImported(null);
      void queryClient.invalidateQueries({ queryKey: ["lab-runs"] });
    },
  });
  const cancel = useMutation({
    mutationFn: (id: string) => cancelStrixRun(id),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["lab-runs"] }),
  });
  const startArtex = useMutation({
    mutationFn: () => startArtexRun({
      target,
      timeout_seconds: artexTimeout.trim() ? Number(artexTimeout) : 900,
      turbo: artexTurbo,
      coverage_enabled: artexCoverage,
      task_mode: artexTaskMode,
      coverage_profile: artexTaskMode === "coverage" ? artexCoverageProfile : undefined,
      plan_quiet_mode: artexPlanQuiet,
    }),
    onSuccess: () => {
      setArtexImported(null);
      void queryClient.invalidateQueries({ queryKey: ["lab-artex-runs"] });
    },
  });
  const pauseArtex = useMutation({
    mutationFn: (id: string) => cancelArtexRun(id),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["lab-artex-runs"] }),
  });
  const importArtex = useMutation({
    mutationFn: (id: string) => importArtexFindings(id),
    onSuccess: (report) => {
      setArtexImported(report);
      void queryClient.invalidateQueries({ queryKey: ["lab-artex-runs"] });
      void queryClient.invalidateQueries({ queryKey: ["reports"] });
      void queryClient.invalidateQueries({ queryKey: ["metrics-summary"] });
    },
  });
  const saveLLM = useMutation({
    mutationFn: () => saveLabLLM({ model: llmModel.trim(), base_url: llmBase.trim(), api_key: llmKey }),
    onSuccess: (config) => {
      setLLMKey("");
      if (config.model) setLLMModel(config.model);
      if (config.base_url) setLLMBase(config.base_url);
      void queryClient.invalidateQueries({ queryKey: ["lab-status"] });
    },
  });
  const clearLLM = useMutation({
    mutationFn: clearLabLLM,
    onSuccess: () => {
      setLLMKey("");
      void queryClient.invalidateQueries({ queryKey: ["lab-status"] });
    },
  });
  const importResults = useMutation({
    mutationFn: (id: string) => importStrixFindings(id),
    onSuccess: (report) => {
      setImported(report);
      void queryClient.invalidateQueries({ queryKey: ["reports"] });
      void queryClient.invalidateQueries({ queryKey: ["metrics-summary"] });
    },
  });
  const addTarget = useMutation({
    mutationFn: () => createLabTarget({ url: newTargetURL.trim(), label: newTargetLabel.trim() }),
    onSuccess: (created) => {
      setNewTargetURL("");
      setNewTargetLabel("");
      setTarget(created.url);
      void queryClient.invalidateQueries({ queryKey: ["lab-targets"] });
      void queryClient.invalidateQueries({ queryKey: ["lab-status"] });
    },
  });
  const removeTarget = useMutation({
    mutationFn: (id: string) => deleteLabTarget(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["lab-targets"] });
      void queryClient.invalidateQueries({ queryKey: ["lab-status"] });
    },
  });

  const selectedRun = useMemo(() => runs.data?.runs.find((run) => run.id === selected) ?? null, [runs.data, selected]);

  useEffect(() => {
    const configured = labTargets.data?.targets;
    const options = configured !== undefined
      ? configured.filter((item) => item.enabled).map((item) => item.url)
      : status.data?.allowed_targets ?? [];
    if (!options.length) {
      if (target) setTarget("");
      return;
    }
    if (target && options.includes(target)) return;
    const preferred = status.data?.controller_status?.target;
    setTarget(preferred && options.includes(preferred) ? preferred : options[0]);
  }, [status.data, labTargets.data, target]);

  useEffect(() => {
    if (llmLoaded || !status.data) return;
    const config = status.data.llm;
    if (!config) return;
    if (config.model) setLLMModel(config.model);
    if (config.base_url) setLLMBase(config.base_url);
    setLLMLoaded(true);
  }, [status.data, llmLoaded]);

  useEffect(() => {
    if (!selected) return;
    setStreamState("connecting");
    const source = new EventSource(strixEventURL(selected));
    source.addEventListener("open", () => setStreamState("live"));
    source.addEventListener("log", (event) => {
      try {
        const payload = JSON.parse((event as MessageEvent).data) as { line: string };
        setLogs((current) => [...current.slice(-799), payload.line]);
      } catch { /* ignore */ }
    });
    source.addEventListener("done", () => {
      setStreamState("closed");
      source.close();
      void queryClient.invalidateQueries({ queryKey: ["lab-runs"] });
    });
    source.addEventListener("error", () => setStreamState("error"));
    return () => source.close();
  }, [selected, queryClient]);

  if (!can("runs:execute")) return <PermissionDenied title="Lab" />;
  const controller = status.data?.controller_status;
  const labReady = status.data?.controller === true && controller?.strix_ready === true;
  const llm = status.data?.llm;
  const configuredTargets = labTargets.data?.targets ?? [];
  const targetURLs = labTargets.data?.targets !== undefined
    ? configuredTargets.filter((item) => item.enabled).map((item) => item.url)
    : status.data?.allowed_targets ?? [];
  const canManageLLM = can("settings:manage");
  const canManageTargets = can("settings:manage");
  const defaultTurns = mode === "quick" ? 150 : mode === "standard" ? 300 : 500;

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Lab"
        title="Adversarial Lab"
        description="Run Strix and Artex against operator-approved lab targets. Arbitrary URLs and commands are rejected by the controller allowlist."
        actions={<><Button variant="outline" size="sm" onClick={() => { void status.refetch(); void labTargets.refetch(); void runs.refetch(); }}><RefreshCw /> Refresh</Button>{status.data?.juice_shop_url ? <a href={status.data.juice_shop_url} target="_blank" rel="noreferrer"><Button variant="outline" size="sm"><ExternalLink /> Juice Shop</Button></a> : null}</>}
      />

      <Alert variant="warning" title="Lab-only profile">
        Strix and Artex require Docker socket access to create sandbox containers. They are isolated
        behind the lab Compose profile and must never be enabled in production. Targets are limited to
        the operator-configured allowlist; only use hosts you are authorized to test. Start the lab
        stack with <code className="font-mono">make lab-up</code>.
      </Alert>

      <Card>
        <CardHeader>
          <CardTitle>Targets</CardTitle>
          <CardDescription>
            Stored in PostgreSQL. <code className="font-mono">MONARCH_LAB_ALLOWED_TARGETS</code> seeds the first list on first start; later env changes are ignored. Add or remove targets here without restarting. The controller rejects URL credentials, queries and fragments.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            <Field label="Assessment target" hint={targetURLs.length ? "Select an approved origin." : "No targets are configured; launches are disabled."}>
              <Select value={target} onChange={(event) => setTarget(event.target.value)} disabled={!targetURLs.length}>
                {targetURLs.length ? targetURLs.map((value) => <option key={value} value={value}>{value}</option>) : <option value="">No approved targets</option>}
              </Select>
            </Field>
            <div className="flex items-end pb-1 text-[11px] text-zinc-500">
              {targetURLs.length === 1 ? "1 approved target." : `${targetURLs.length} approved targets.`}
            </div>
          </div>

          {configuredTargets.length ? (
            <div className="space-y-1">
              {configuredTargets.map((item) => {
                const busy = removeTarget.isPending && removeTarget.variables === item.id;
                return (
                  <div key={item.id} className="flex items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950/40 px-3 py-2">
                    <div className="min-w-0">
                      <p className="truncate font-mono text-[11px] text-zinc-300">{item.url}</p>
                      {item.label ? <p className="truncate text-[10px] text-zinc-600">{item.label}</p> : null}
                    </div>
                    <div className="flex items-center gap-2">
                      {!item.enabled ? <Badge variant="warning">Disabled</Badge> : null}
                      {canManageTargets ? (
                        <Button variant="ghost" size="sm" className="text-red-300" disabled={busy} aria-label={`Remove ${item.url}`} title={`Remove ${item.url}`} onClick={() => removeTarget.mutate(item.id)}>
                          {busy ? <Loader2 className="animate-spin" /> : <Trash2 />}
                        </Button>
                      ) : null}
                    </div>
                  </div>
                );
              })}
            </div>
          ) : (
            <p className="text-[11px] text-zinc-500">No targets are configured. Add one below; the environment seed is applied only on the first start.</p>
          )}

          {canManageTargets ? (
            <div className="grid gap-3 border-t border-zinc-800/60 pt-4 md:grid-cols-[1fr_1fr_auto]">
              <Field label="Target URL" hint="Absolute http(s) URL, for example http://dvwa:80.">
                <Input value={newTargetURL} onChange={(event) => setNewTargetURL(event.target.value)} placeholder="http://dvwa:80" />
              </Field>
              <Field label="Label (optional)" hint="Shown in the target list.">
                <Input value={newTargetLabel} onChange={(event) => setNewTargetLabel(event.target.value)} placeholder="DVWA lab" />
              </Field>
              <div className="flex items-end">
                <Button size="sm" disabled={addTarget.isPending || !newTargetURL.trim()} onClick={() => addTarget.mutate()}>
                  {addTarget.isPending ? <Loader2 className="animate-spin" /> : <Plus />} Add target
                </Button>
              </div>
            </div>
          ) : null}

          {addTarget.isError ? <Alert variant="danger">{errorMessage(addTarget.error)}</Alert> : null}
          {removeTarget.isError ? <Alert variant="danger">{errorMessage(removeTarget.error)}</Alert> : null}
          {addTarget.isSuccess ? <Alert variant="success">Target added to the runtime allowlist.</Alert> : null}
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex-row items-start justify-between gap-4 space-y-0">
          <div>
            <CardTitle className="flex items-center gap-2"><KeyRound className="size-4 text-amber-300" /> LLM credentials</CardTitle>
            <CardDescription>Encrypted with the Monarch encryption key and applied to Strix and Artex at launch. The saved key is never returned by the API.</CardDescription>
          </div>
          <Badge variant={llm?.configured ? "success" : "warning"}>
            {llm?.configured ? (llm.source === "database" ? "Saved" : "Environment") : "Not configured"}
          </Badge>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            <Field label="Model" hint="OpenCode Go default is deepseek-v4.1-flash. A provider prefix such as openai/ is accepted.">
              <Input value={llmModel} onChange={(event) => setLLMModel(event.target.value)} disabled={!canManageLLM} placeholder="deepseek-v4.1-flash" />
            </Field>
            <Field label="Base URL" hint="OpenAI-compatible endpoint used by both tools. Leave the path at /v1.">
              <Input value={llmBase} onChange={(event) => setLLMBase(event.target.value)} disabled={!canManageLLM} placeholder="https://opencode.ai/inference/go/openai/v1" />
            </Field>
          </div>
          <Field
            label={llm?.source === "database" ? "Replace API key" : "API key"}
            hint={llm?.source === "database" ? "Leave blank to keep the saved key. Saving a new key replaces it immediately." : "Create a key at opencode.ai. It is encrypted before it reaches PostgreSQL."}
          >
            <Input
              type="password"
              autoComplete="new-password"
              value={llmKey}
              onChange={(event) => setLLMKey(event.target.value)}
              disabled={!canManageLLM}
              placeholder={llm?.api_key_hint ? `Saved key ${llm.api_key_hint}` : "sk-…"}
            />
          </Field>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" disabled={!canManageLLM || saveLLM.isPending || !llmModel.trim() || !llmBase.trim()} onClick={() => saveLLM.mutate()}>
              {saveLLM.isPending ? <Loader2 className="animate-spin" /> : <KeyRound />} Save credentials
            </Button>
            {llm?.source === "database" ? (
              <Button variant="ghost" size="sm" className="text-red-300" disabled={!canManageLLM || clearLLM.isPending} onClick={() => clearLLM.mutate()}>
                {clearLLM.isPending ? <Loader2 className="animate-spin" /> : <Trash2 />} Remove saved key
              </Button>
            ) : null}
            {llm?.api_key_hint ? <span className="font-mono text-[10px] text-zinc-500">{llm.api_key_hint}</span> : null}
            {llm?.updated_at ? <span className="text-[10px] text-zinc-600">Updated {formatRelative(llm.updated_at)}</span> : null}
          </div>
          {!canManageLLM ? <p className="text-[10px] text-zinc-600">Saving credentials requires the settings:manage permission.</p> : null}
          {saveLLM.isError ? <Alert variant="danger">{errorMessage(saveLLM.error)}</Alert> : null}
          {clearLLM.isError ? <Alert variant="danger">{errorMessage(clearLLM.error)}</Alert> : null}
          {saveLLM.isSuccess ? <Alert variant="success">Credentials saved. New Strix and Artex launches use them immediately.</Alert> : null}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <Card>
          <CardHeader><CardTitle className="flex items-center gap-2"><FlaskConical className="size-4 text-amber-300" /> Juice Shop</CardTitle><CardDescription>Deliberately vulnerable local target.</CardDescription></CardHeader>
          <CardContent className="space-y-3">
            <StatusLine label="Target" value={controller?.target ?? "http://juice-shop:3000"} />
            <StatusLine label="Reachable" value={controller?.juice_shop ? "yes" : "no"} good={controller?.juice_shop} />
            {status.data?.juice_shop_url ? <a className="text-xs text-amber-300 hover:text-amber-200" href={status.data.juice_shop_url} target="_blank" rel="noreferrer">Open Juice Shop →</a> : null}
          </CardContent>
        </Card>
        <Card>
          <CardHeader><CardTitle className="flex items-center gap-2"><Terminal className="size-4 text-amber-300" /> Strix</CardTitle><CardDescription>Autonomous scan against the selected target.</CardDescription></CardHeader>
          <CardContent className="space-y-3">
            <StatusLine label="Controller" value={status.data?.controller ? "running" : "offline"} good={status.data?.controller} />
            <StatusLine label="Image" value={controller?.strix_image ? "built" : "missing"} good={controller?.strix_image} />
            <StatusLine label="LLM" value={controller?.strix_llm && controller?.llm_key ? "configured" : "add an API key"} good={controller?.strix_llm && controller?.llm_key} />
          </CardContent>
        </Card>
        <Card>
          <CardHeader><CardTitle className="flex items-center gap-2"><ShieldAlert className="size-4 text-amber-300" /> Artex</CardTitle><CardDescription>Separate lab console and task runner.</CardDescription></CardHeader>
          <CardContent className="space-y-3">
            <StatusLine label="Health" value={controller?.artex ? "reachable" : "not started"} good={controller?.artex} />
            <p className="text-[11px] leading-relaxed text-zinc-500">The task scope is approved automatically for the lab network and the selected target host (<span className="font-mono">{target || "no target"}</span>).</p>
            <p className="text-[10px] leading-relaxed text-zinc-600">Console login: <span className="font-mono">ARTEX</span> / password from <span className="font-mono">ARTEX_ADMIN_PASSWORD</span>.</p>
            <div className="flex flex-wrap gap-2">
              <Button size="sm" disabled={!controller?.artex || !llm?.configured || !target || startArtex.isPending} onClick={() => startArtex.mutate()}>{startArtex.isPending ? <Loader2 className="animate-spin" /> : <Play />} Start Artex</Button>
              {status.data?.artex_url ? <a href={status.data.artex_url} target="_blank" rel="noreferrer"><Button variant="outline" size="sm"><ExternalLink /> Console</Button></a> : null}
            </div>
            <details className="rounded-lg border border-zinc-800 bg-zinc-950/40 px-3 py-2">
              <summary className="cursor-pointer text-[11px] font-medium text-zinc-400">Advanced Artex options</summary>
              <div className="mt-3 space-y-3">
                <Field label="Timeout (seconds)" hint="60–3600. Default 900.">
                  <Input type="number" min={60} max={3600} value={artexTimeout} onChange={(event) => setArtexTimeout(event.target.value)} />
                </Field>
                <Field label="Task mode" hint="Coverage mode follows the Active-SLAM frontier.">
                  <Select value={artexTaskMode} onChange={(event) => setArtexTaskMode(event.target.value as "goal" | "coverage")}>
                    <option value="goal">Goal</option>
                    <option value="coverage">Coverage</option>
                  </Select>
                </Field>
                {artexTaskMode === "coverage" ? (
                  <Field label="Coverage profile">
                    <Select value={artexCoverageProfile} onChange={(event) => setArtexCoverageProfile(event.target.value)}>
                      <option value="web_api">Web API</option>
                      <option value="auth_access">Auth & access</option>
                      <option value="recon_surface">Recon surface</option>
                    </Select>
                  </Field>
                ) : null}
                <div className="space-y-2">
                  <label className="flex items-center gap-2 text-[11px] text-zinc-400"><Checkbox checked={artexTurbo} onChange={(event) => setArtexTurbo(event.target.checked)} /> Turbo mode</label>
                  <label className="flex items-center gap-2 text-[11px] text-zinc-400"><Checkbox checked={artexCoverage} onChange={(event) => setArtexCoverage(event.target.checked)} /> Coverage enabled</label>
                  <label className="flex items-center gap-2 text-[11px] text-zinc-400"><Checkbox checked={artexPlanQuiet} onChange={(event) => setArtexPlanQuiet(event.target.checked)} /> Quiet planner</label>
                </div>
              </div>
            </details>
            {startArtex.isError ? <Alert variant="danger">{errorMessage(startArtex.error)}</Alert> : null}
            {startArtex.isSuccess ? <Badge variant="success">Task {String(startArtex.data.id)} queued</Badge> : null}
            {!llm?.configured ? <p className="text-[10px] text-zinc-600">Save an API key above to enable Artex tasks.</p> : null}
          </CardContent>
        </Card>
      </div>

      {status.isError ? <ErrorState message={errorMessage(status.error)} onRetry={() => status.refetch()} /> : null}
      {!status.data?.controller ? (
        <Alert variant="info" title="Lab controller is not running">
          Start the lab profile with <code className="font-mono">make lab-up</code>, then refresh. Lab scans
          require an LLM key saved above (or <code className="font-mono">OPENCODE_API_KEY</code> /
          <code className="font-mono"> LLM_API_KEY</code> in <code className="font-mono">.env</code>).
        </Alert>
      ) : null}

      <Card>
        <CardHeader className="flex-row items-end justify-between space-y-0">
          <div><CardTitle>Launch Strix scan</CardTitle><CardDescription>Target: {target || "none selected"}. Quick limits turns; standard broadens; deep is the most thorough.</CardDescription></div>
          <div className="flex gap-2">
            <Select className="w-36" value={mode} onChange={(e) => setMode(e.target.value as "quick" | "standard" | "deep")}><option value="quick">Quick</option><option value="standard">Standard</option><option value="deep">Deep</option></Select>
            <Button size="sm" disabled={!labReady || !target || start.isPending} onClick={() => start.mutate()}>{start.isPending ? <Loader2 className="animate-spin" /> : <Play />} {targetURLs.length === 0 ? "No targets" : labReady ? "Start Strix" : "Add LLM key"}</Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          {start.isError ? <Alert variant="danger">{errorMessage(start.error)}</Alert> : null}
          {!labReady && status.data?.controller ? <p className="text-xs text-zinc-500">Configure the missing Strix prerequisites above before launching.</p> : null}
          <details className="rounded-lg border border-zinc-800 bg-zinc-950/40 px-4 py-3">
            <summary className="cursor-pointer text-xs font-medium text-zinc-400">Advanced Strix CLI options</summary>
            <div className="mt-4 grid gap-3 sm:grid-cols-2">
              <Field label="Max turns per agent" hint={`Blank uses the scan-mode default (${defaultTurns} for ${mode}).`}>
                <Input type="number" min={1} max={1000} value={maxTurns} onChange={(event) => setMaxTurns(event.target.value)} placeholder={String(defaultTurns)} />
              </Field>
              <Field label="Max budget (USD)" hint="Optional. Strix stops cleanly when the limit is reached.">
                <Input type="number" min={0} step="0.01" value={maxBudget} onChange={(event) => setMaxBudget(event.target.value)} placeholder="No limit" />
              </Field>
              <Field label="Fail on severity" hint="Exit code 2 is recorded as a completed scan with findings.">
                <Select value={failOn} onChange={(event) => setFailOn(event.target.value)}>
                  <option value="info">Info (any finding)</option>
                  <option value="low">Low</option>
                  <option value="medium">Medium</option>
                  <option value="high">High</option>
                  <option value="critical">Critical</option>
                </Select>
              </Field>
              <Field label="Skills" hint="Comma-separated skill names, e.g. idor, xss, authentication_jwt.">
                <Input value={skills} onChange={(event) => setSkills(event.target.value)} placeholder="idor, xss" />
              </Field>
              <Field label="Custom instruction" className="sm:col-span-2" hint="Optional focus for the scan. Maximum 4000 characters.">
                <Textarea rows={3} maxLength={4000} value={instruction} onChange={(event) => setInstruction(event.target.value)} placeholder="Focus on IDOR, authentication and access control." />
              </Field>
            </div>
          </details>
        </CardContent>
      </Card>

      {artexRuns.data?.runs.length ? (
        <Card>
          <CardHeader><CardTitle>Artex assessments</CardTitle><CardDescription>Recent tasks from the Artex console, linked to Monarch runs and reports.</CardDescription></CardHeader>
          <CardContent className="divide-y divide-zinc-800/60 p-0">
            {artexRuns.data.runs.slice(0, 8).map((run) => {
              const total = findingTotal(run.findings);
              const counts = run.findings ?? {};
              const severity = ["critical", "high", "medium", "low"]
                .map((level) => [level, Number(counts[level] ?? 0)] as const)
                .filter(([, count]) => count > 0)
                .map(([level, count]) => `${count} ${level}`)
                .join(" · ");
              const busyPause = pauseArtex.isPending && pauseArtex.variables === String(run.id);
              const busyImport = importArtex.isPending && importArtex.variables === String(run.id);
              return (
                <div key={String(run.id)} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3 text-xs">
                  <div className="min-w-0">
                    <p className="truncate text-zinc-300">#{String(run.id)} {run.description || "Monarch lab assessment"}</p>
                    <p className="text-[10px] text-zinc-600">
                      {run.created_at ? formatRelative(run.created_at) : ""}
                      {total ? ` · ${total} findings${severity ? ` · ${severity}` : ""}` : " · no findings yet"}
                    </p>
                  </div>
                  <div className="flex flex-wrap items-center gap-1">
                    {run.monarch_run_id ? <Link to={`/runs/${run.monarch_run_id}`}><Button variant="ghost" size="sm">Run</Button></Link> : null}
                    {["running", "created", "paused"].includes(run.status) ? <Button variant="ghost" size="sm" disabled={busyPause} onClick={() => pauseArtex.mutate(String(run.id))}>{busyPause ? <Loader2 className="animate-spin" /> : null} Pause</Button> : null}
                    {can("reports:import") && total > 0 ? <Button variant="ghost" size="sm" disabled={busyImport} onClick={() => importArtex.mutate(String(run.id))}>{busyImport ? <Loader2 className="animate-spin" /> : <Upload />} Import</Button> : null}
                    <Badge variant={run.status === "done" ? "success" : run.status === "failed" || run.status === "timeout" ? "danger" : run.status === "paused" ? "warning" : "info"}>{run.status}</Badge>
                  </div>
                </div>
              );
            })}
          </CardContent>
        </Card>
      ) : null}
      {artexImported ? <Alert variant="success"><div className="flex items-center justify-between gap-3"><span>Artex findings imported as a Monarch report.</span><Link to={`/reports/${artexImported.id}`} className="font-medium underline">Open report</Link></div></Alert> : null}
      {importArtex.isError ? <Alert variant="danger">{errorMessage(importArtex.error)}</Alert> : null}
      {pauseArtex.isError ? <Alert variant="danger">{errorMessage(pauseArtex.error)}</Alert> : null}

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-[1.2fr_1fr]">
        <Card>
          <CardHeader><CardTitle>Strix runs</CardTitle><CardDescription>Live container state and findings availability.</CardDescription></CardHeader>
          <CardContent className="p-0">
            {runs.isLoading ? <div className="p-5"><Skeleton className="h-24 w-full" /></div>
              : !runs.data?.runs.length ? <p className="p-5 text-xs text-zinc-500">No Strix runs yet.</p>
              : <div className="divide-y divide-zinc-800/60">{runs.data.runs.map((run) => <button key={run.id} type="button" onClick={() => { setSelected(run.id); setLogs([]); setImported(null); }} className={`flex w-full flex-col gap-2 px-5 py-3 text-left hover:bg-zinc-900/50 ${selected === run.id ? "bg-amber-400/[0.04]" : ""}`}><div className="flex items-center justify-between gap-3"><span className="font-mono text-xs text-zinc-200">{run.id}</span><RunBadge run={run} /></div><div className="flex items-center gap-2 text-[10px] text-zinc-600"><span>{run.mode || "quick"}</span><span>·</span><span>{formatRelative(run.created_at)}</span><span>·</span><span>{run.findings ? "findings available" : "no findings file"}</span></div></button>)}</div>}
          </CardContent>
        </Card>

        <Card className="overflow-hidden">
          <CardHeader className="flex-row items-center justify-between space-y-0 border-b border-zinc-800/70"><div><CardTitle>Run output</CardTitle><CardDescription>{selected ? `Live agent progress · ${streamState}` : "Select or start a run."}</CardDescription></div><div className="flex items-center gap-1">{selectedRun?.monarch_run_id ? <Link to={`/runs/${selectedRun.monarch_run_id}`}><Button variant="ghost" size="sm"><ExternalLink /> Run details</Button></Link> : null}{selectedRun && (selectedRun.status === "running" || selectedRun.status === "created") ? <Button variant="ghost" size="sm" className="text-red-300" disabled={cancel.isPending} onClick={() => cancel.mutate(selectedRun.id)}><Ban /> Cancel</Button> : null}</div></CardHeader>
          <div className="h-72 overflow-y-auto bg-zinc-950/80 p-4 font-mono text-[11px] leading-relaxed">
            {logs.length ? logs.map((line, index) => <div key={index} className="whitespace-pre-wrap text-zinc-300">{line}</div>) : <p className="text-zinc-600">No log output yet.</p>}
          </div>
          <div className="border-t border-zinc-800/70 p-4">
            {imported ? <Alert variant="success"><div className="flex items-center justify-between gap-3"><span>Findings imported as a Monarch report.</span><Link to={`/reports/${imported.id}`} className="font-medium underline">Open report</Link></div></Alert> : (
              <div className="flex items-center justify-between gap-3">
                <p className="text-[11px] text-zinc-500">Enable the Strix reporting integration before importing results.</p>
                <Button size="sm" disabled={!selectedRun?.findings || importResults.isPending} onClick={() => selectedRun && importResults.mutate(selectedRun.id)}>{importResults.isPending ? <Loader2 className="animate-spin" /> : <Upload />} Import findings</Button>
              </div>
            )}
            {importResults.isError ? <Alert variant="danger" className="mt-3">{errorMessage(importResults.error)}</Alert> : null}
          </div>
        </Card>
      </div>

      {selectedRun?.findings ? <Card><CardHeader><CardTitle>Findings preview</CardTitle><CardDescription>Raw Strix output; stored as inert JSON on import.</CardDescription></CardHeader><CardContent><pre className="max-h-96 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-4 font-mono text-[11px] text-zinc-300">{JSON.stringify(selectedRun.findings, null, 2)}</pre></CardContent></Card> : null}
    </div>
  );
}

function StatusLine({ label, value, good }: { label: string; value: string; good?: boolean }) {
  return <div className="flex items-center justify-between gap-3 text-xs"><span className="text-zinc-500">{label}</span><span className={good === undefined ? "text-zinc-300" : good ? "text-emerald-300" : "text-orange-300"}>{value}</span></div>;
}

function findingTotal(findings?: Record<string, number>): number {
  return Object.values(findings ?? {}).reduce((total, count) => total + (Number(count) || 0), 0);
}

function RunBadge({ run }: { run: LabRun }) {
  if (run.cancelled) return <Badge variant="warning">Cancelled</Badge>;
  if (run.status === "running") return <Badge variant="info">Running</Badge>;
  if (run.status === "created") return <Badge variant="muted">Starting</Badge>;
  if (run.status === "exited") {
    if (run.exit_code === 2) return <Badge variant="success">Findings</Badge>;
    return <Badge variant={run.exit_code === 0 ? "success" : "warning"}>Exited {run.exit_code}</Badge>;
  }
  return <StateBadge value={run.status} />;
}
