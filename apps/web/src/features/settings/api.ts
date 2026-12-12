import { request } from "../../lib/api/types";
import type { NotificationChannel, NotificationDelivery, SettingsResponse } from "../../lib/api/types";

export async function getSettings(): Promise<SettingsResponse> {
  return request("/api/v1/settings");
}

export async function updateSettings(values: Record<string, unknown>): Promise<SettingsResponse> {
  return request("/api/v1/settings", { method: "PATCH", body: JSON.stringify(values) });
}

export async function listNotificationChannels(): Promise<{ channels: NotificationChannel[] }> {
  return request("/api/v1/notifications");
}

export type NotificationInput = {
  name: string;
  kind: "webhook" | "slack" | "email";
  config: Record<string, unknown>;
  events: string[];
  enabled: boolean;
};

export async function createNotificationChannel(body: NotificationInput): Promise<NotificationChannel> {
  return request("/api/v1/notifications", { method: "POST", body: JSON.stringify(body) });
}

export async function updateNotificationChannel(id: string, body: NotificationInput): Promise<NotificationChannel> {
  return request(`/api/v1/notifications/${id}`, { method: "PATCH", body: JSON.stringify(body) });
}

export async function deleteNotificationChannel(id: string): Promise<void> {
  return request(`/api/v1/notifications/${id}`, { method: "DELETE" });
}

export async function testNotificationChannel(id: string): Promise<{ status: string }> {
  return request(`/api/v1/notifications/${id}/test`, { method: "POST" });
}

export async function listNotificationDeliveries(): Promise<{ deliveries: NotificationDelivery[] }> {
  return request("/api/v1/notifications/deliveries");
}

export async function mfaSetup(): Promise<{ secret: string; otpauth_url: string }> {
  return request("/api/v1/auth/mfa/setup", { method: "POST" });
}

export async function mfaEnable(code: string): Promise<{ recovery_codes: string[] }> {
  return request("/api/v1/auth/mfa/enable", { method: "POST", body: JSON.stringify({ code }) });
}

export async function mfaDisable(password: string, code: string): Promise<void> {
  return request("/api/v1/auth/mfa/disable", { method: "POST", body: JSON.stringify({ password, code }) });
}
