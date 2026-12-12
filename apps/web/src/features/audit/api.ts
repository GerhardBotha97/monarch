import { api, unwrap, type Schemas } from "../../lib/api/client";

export type AuditEvent = Schemas["AuditEvent"];

export type AuditQuery = {
  limit?: number;
  cursor?: string;
  action?: string;
  outcome?: Schemas["AuditOutcome"];
  resourceType?: string;
  resourceId?: string;
};

export async function listAuditEvents(query: AuditQuery = {}): Promise<Schemas["AuditEventList"]> {
  return unwrap(
    api.GET("/api/v1/audit", {
      params: {
        query: {
          limit: query.limit,
          cursor: query.cursor || undefined,
          action: query.action || undefined,
          outcome: query.outcome,
          resource_type: query.resourceType || undefined,
          resource_id: query.resourceId || undefined,
        },
      },
    }),
  );
}
