import { request } from "../../lib/api/types";
import type { APIKey, APIKeyCreated, Role, ServiceAccount, UserSummary } from "../../lib/api/types";

export async function listUsers(): Promise<{ users: UserSummary[] }> {
  return request("/api/v1/users");
}

export async function listRoles(): Promise<{ roles: Role[] }> {
  return request("/api/v1/roles");
}

export async function createUser(body: {
  email: string;
  display_name: string;
  password: string;
  roles: string[];
}): Promise<UserSummary> {
  return request("/api/v1/users", { method: "POST", body: JSON.stringify(body) });
}

export async function updateUser(
  id: string,
  body: { display_name?: string; is_active?: boolean; roles?: string[] },
): Promise<UserSummary> {
  return request(`/api/v1/users/${id}`, { method: "PATCH", body: JSON.stringify(body) });
}

export async function resetUserPassword(id: string, password: string): Promise<void> {
  return request(`/api/v1/users/${id}/reset-password`, { method: "POST", body: JSON.stringify({ password }) });
}

export async function listServiceAccounts(): Promise<{ service_accounts: ServiceAccount[] }> {
  return request("/api/v1/service-accounts");
}

export async function createServiceAccount(body: { name: string; description: string }): Promise<ServiceAccount> {
  return request("/api/v1/service-accounts", { method: "POST", body: JSON.stringify(body) });
}

export async function updateServiceAccount(
  id: string,
  body: { name?: string; description?: string; is_active?: boolean },
): Promise<ServiceAccount> {
  return request(`/api/v1/service-accounts/${id}`, { method: "PATCH", body: JSON.stringify(body) });
}

export async function listAPIKeys(): Promise<{ api_keys: APIKey[] }> {
  return request("/api/v1/api-keys");
}

export async function createAPIKey(body: {
  name: string;
  owner_type: "service_account" | "user";
  service_account_id?: string;
  scopes: string[];
  expires_in_days: number;
  rate_limit_per_minute: number;
  allowed_cidrs: string[];
}): Promise<APIKeyCreated> {
  return request("/api/v1/api-keys", { method: "POST", body: JSON.stringify(body) });
}

export async function revokeAPIKey(id: string): Promise<APIKey> {
  return request(`/api/v1/api-keys/${id}`, { method: "DELETE" });
}

export async function rotateAPIKey(id: string): Promise<APIKeyCreated> {
  return request(`/api/v1/api-keys/${id}/rotate`, { method: "POST" });
}
