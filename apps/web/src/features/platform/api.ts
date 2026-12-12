import { api, unwrap, type Schemas } from "../../lib/api/client";
import { request } from "../../lib/api/types";
import type { DashboardMetrics } from "../../lib/api/types";

export async function fetchMetricsSummary(): Promise<DashboardMetrics> {
  return request("/api/v1/metrics/summary");
}

export async function fetchSystemInfo(): Promise<Schemas["SystemInfo"]> {
  return unwrap(api.GET("/api/v1/system/info"));
}

export async function fetchReadiness(): Promise<Schemas["ReadyResponse"]> {
  return unwrap(api.GET("/readyz"));
}
