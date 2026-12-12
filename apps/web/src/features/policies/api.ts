import { request } from "../../lib/api/types";
import type { Allowlist, Engagement, Policy, PolicyVersion } from "../../lib/api/types";

export async function listAllowlists(): Promise<{ allowlists: Allowlist[] }> {
  return request("/api/v1/allowlists");
}

export async function createAllowlist(body: {
  name: string;
  type: "client_ip" | "user" | "tool";
  description: string;
  enabled: boolean;
  entries: string[];
}): Promise<Allowlist> {
  return request("/api/v1/allowlists", { method: "POST", body: JSON.stringify(body) });
}

export async function updateAllowlist(
  id: string,
  body: {
    name: string;
    type: "client_ip" | "user" | "tool";
    description: string;
    enabled: boolean;
    entries: string[];
  },
): Promise<Allowlist> {
  return request(`/api/v1/allowlists/${id}`, { method: "PATCH", body: JSON.stringify(body) });
}

export async function deleteAllowlist(id: string): Promise<void> {
  return request(`/api/v1/allowlists/${id}`, { method: "DELETE" });
}

export async function listEngagements(): Promise<{ engagements: Engagement[] }> {
  return request("/api/v1/engagements");
}

export type EngagementInput = {
  name: string;
  client_name: string;
  owner_id?: string | null;
  status: "draft" | "approved" | "rejected" | "expired";
  authorization_evidence: string;
  scope: string;
  valid_from: string;
  valid_until: string;
  review_notes: string;
};

export async function createEngagement(body: EngagementInput): Promise<Engagement> {
  return request("/api/v1/engagements", { method: "POST", body: JSON.stringify(body) });
}

export async function updateEngagement(id: string, body: EngagementInput): Promise<Engagement> {
  return request(`/api/v1/engagements/${id}`, { method: "PATCH", body: JSON.stringify(body) });
}

export async function listPolicies(): Promise<{ policies: Policy[] }> {
  return request("/api/v1/policies");
}

export type PolicyInput = {
  name: string;
  type: string;
  description: string;
  enabled: boolean;
  document: unknown;
  note: string;
};

export async function createPolicy(body: PolicyInput): Promise<Policy> {
  return request("/api/v1/policies", { method: "POST", body: JSON.stringify(body) });
}

export async function updatePolicy(id: string, body: PolicyInput): Promise<Policy> {
  return request(`/api/v1/policies/${id}`, { method: "PATCH", body: JSON.stringify(body) });
}

export async function listPolicyVersions(id: string): Promise<{ versions: PolicyVersion[] }> {
  return request(`/api/v1/policies/${id}/versions`);
}
