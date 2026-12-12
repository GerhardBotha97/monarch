import { request } from "../../lib/api/types";
import type { Run, RunLog, RunEvent, SimulationDefinition, Artifact } from "../../lib/api/types";

export async function listRuns(params: { type?: string; status?: string; cursor?: string; limit?: number } = {}): Promise<{
  runs: Run[];
  next_cursor?: string;
}> {
  const search = new URLSearchParams();
  if (params.type) search.set("type", params.type);
  if (params.status) search.set("status", params.status);
  if (params.cursor) search.set("cursor", params.cursor);
  if (params.limit) search.set("limit", String(params.limit));
  return request(`/api/v1/runs?${search.toString()}`);
}

export async function getRun(id: string): Promise<{ run: Run; events: RunEvent[] }> {
  return request(`/api/v1/runs/${id}`);
}

export async function getRunLogs(id: string, afterId = 0): Promise<{ logs: RunLog[] }> {
  return request(`/api/v1/runs/${id}/logs?after_id=${afterId}&limit=1000`);
}

export async function getRunArtifacts(id: string): Promise<{ artifacts: Artifact[] }> {
  return request(`/api/v1/runs/${id}/artifacts`);
}

export async function cancelRun(id: string): Promise<Run> {
  return request(`/api/v1/simulations/${id}/cancel`, { method: "POST" });
}

export async function listSimulationDefinitions(): Promise<{ definitions: SimulationDefinition[] }> {
  return request("/api/v1/simulations/definitions");
}

export async function startSimulation(body: { definition: string; engagement_id?: string | null }): Promise<Run> {
  return request("/api/v1/simulations", { method: "POST", body: JSON.stringify(body) });
}
