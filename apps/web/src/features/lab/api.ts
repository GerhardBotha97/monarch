import { request } from "../../lib/api/types";
import type { ArtexAdvancedOptions, Artifact, LabArtexRun, LabFindingsSummary, LabLLMConfig, LabRun, LabStatus, LabTarget, StrixAdvancedOptions } from "../../lib/api/types";

export async function labStatus(): Promise<LabStatus> {
  return request("/api/v1/lab/status");
}

export async function listLabTargets(): Promise<{ targets: LabTarget[] }> {
  return request("/api/v1/lab/targets");
}

export async function createLabTarget(input: { url: string; label: string }): Promise<LabTarget> {
  return request("/api/v1/lab/targets", { method: "POST", body: JSON.stringify(input) });
}

export async function deleteLabTarget(id: string): Promise<void> {
  return request(`/api/v1/lab/targets/${id}`, { method: "DELETE" });
}

export async function labFindingsSummary(): Promise<LabFindingsSummary> {
  return request("/api/v1/lab/strix/findings");
}

export async function saveLabLLM(input: { model: string; base_url: string; api_key: string }): Promise<LabLLMConfig> {
  return request("/api/v1/lab/llm", { method: "PUT", body: JSON.stringify(input) });
}

export async function clearLabLLM(): Promise<void> {
  return request("/api/v1/lab/llm", { method: "DELETE" });
}

export async function listStrixRuns(): Promise<{ runs: LabRun[] }> {
  return request("/api/v1/lab/strix/runs");
}

export async function startStrixRun(mode: "quick" | "standard" | "deep", advanced: StrixAdvancedOptions = {}): Promise<LabRun> {
  return request("/api/v1/lab/strix/runs", { method: "POST", body: JSON.stringify({ mode, ...advanced }) });
}

export async function cancelStrixRun(id: string): Promise<LabRun> {
  return request(`/api/v1/lab/strix/runs/${id}/cancel`, { method: "POST" });
}

export async function importStrixFindings(id: string): Promise<Artifact> {
  return request(`/api/v1/lab/strix/runs/${id}/import`, { method: "POST" });
}

export async function listArtexRuns(): Promise<{ runs: LabArtexRun[] }> {
  return request("/api/v1/lab/artex/runs");
}

export async function startArtexRun(advanced: ArtexAdvancedOptions = {}): Promise<LabArtexRun> {
  return request("/api/v1/lab/artex/runs", { method: "POST", body: JSON.stringify(advanced) });
}

export async function cancelArtexRun(id: string): Promise<LabArtexRun> {
  return request(`/api/v1/lab/artex/runs/${id}/cancel`, { method: "POST" });
}

export async function importArtexFindings(id: string): Promise<Artifact> {
  return request(`/api/v1/lab/artex/runs/${id}/import`, { method: "POST" });
}

export function strixEventURL(id: string): string {
  return `/api/v1/lab/strix/runs/${id}/events`;
}
