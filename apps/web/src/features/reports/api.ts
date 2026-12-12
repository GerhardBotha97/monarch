import { request } from "../../lib/api/types";
import type { Artifact } from "../../lib/api/types";

export async function listReports(params: { q?: string; tool?: string; cursor?: string; limit?: number } = {}): Promise<{
  reports: Artifact[];
  next_cursor?: string;
}> {
  const search = new URLSearchParams();
  if (params.q) search.set("q", params.q);
  if (params.tool) search.set("tool", params.tool);
  if (params.cursor) search.set("cursor", params.cursor);
  if (params.limit) search.set("limit", String(params.limit));
  return request(`/api/v1/reports?${search.toString()}`);
}

export async function getReport(id: string): Promise<Artifact> {
  return request(`/api/v1/reports/${id}`);
}

export async function importReport(body: {
  tool_id: string;
  engagement_id?: string | null;
  report_schema_version: string;
  tool_version?: string | null;
  title: string;
  content: unknown;
  metadata?: Record<string, unknown>;
}, idempotencyKey: string): Promise<Artifact> {
  return request("/api/v1/reports/import", {
    method: "POST",
    headers: { "Idempotency-Key": idempotencyKey },
    body: JSON.stringify(body),
  });
}

export function reportExportURL(id: string): string {
  return `/api/v1/reports/${id}/export`;
}
