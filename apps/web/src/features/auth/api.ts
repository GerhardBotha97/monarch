import { api, unwrap, type Schemas } from "../../lib/api/client";
import { request } from "../../lib/api/types";
import type { LoginResponse } from "../../lib/api/types";

export async function fetchMe(): Promise<Schemas["IdentityResponse"]> {
  return unwrap(api.GET("/api/v1/auth/me"));
}

export async function login(input: Schemas["LoginRequest"]): Promise<LoginResponse> {
  return request<LoginResponse>("/api/v1/auth/login", { method: "POST", body: JSON.stringify(input) });
}

export async function verifyMFA(challengeToken: string, code: string): Promise<Exclude<LoginResponse, { mfa_required: true }>> {
  return request("/api/v1/auth/mfa/verify", {
    method: "POST",
    body: JSON.stringify({ challenge_token: challengeToken, code }),
  });
}

export async function oidcEnabled(): Promise<{ enabled: boolean }> {
  return request("/api/v1/auth/oidc/enabled");
}

export async function logout(): Promise<void> {
  return unwrap(api.POST("/api/v1/auth/logout"));
}

export async function changePassword(input: Schemas["ChangePasswordRequest"]): Promise<void> {
  return unwrap(api.POST("/api/v1/auth/password", { body: input }));
}

export async function fetchSessions(): Promise<Schemas["SessionList"]> {
  return unwrap(api.GET("/api/v1/auth/sessions"));
}

export async function revokeSession(id: string): Promise<void> {
  return unwrap(
    api.DELETE("/api/v1/auth/sessions/{id}", {
      params: { path: { id } },
    }),
  );
}
