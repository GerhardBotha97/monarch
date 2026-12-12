import { api, unwrap, type Schemas } from "../../lib/api/client";

export type Tool = Schemas["Tool"];
export type ToolVersion = Schemas["ToolVersion"];

export type ToolStateAction = "enable" | "disable" | "archive";

export async function listTools(params?: { q?: string; state?: Schemas["AdminState"] }): Promise<Schemas["ToolList"]> {
  return unwrap(
    api.GET("/api/v1/tools", {
      params: {
        query: {
          q: params?.q || undefined,
          state: params?.state,
        },
      },
    }),
  );
}

export async function getTool(id: string): Promise<Tool> {
  return unwrap(
    api.GET("/api/v1/tools/{id}", {
      params: { path: { id } },
    }),
  );
}

export async function updateTool(id: string, body: Schemas["UpdateToolRequest"]): Promise<Tool> {
  return unwrap(
    api.PATCH("/api/v1/tools/{id}", {
      params: { path: { id } },
      body,
    }),
  );
}

export async function setToolState(id: string, action: ToolStateAction): Promise<Tool> {
  switch (action) {
    case "enable":
      return unwrap(
        api.POST("/api/v1/tools/{id}/enable", {
          params: { path: { id } },
        }),
      );
    case "disable":
      return unwrap(
        api.POST("/api/v1/tools/{id}/disable", {
          params: { path: { id } },
        }),
      );
    case "archive":
      return unwrap(
        api.POST("/api/v1/tools/{id}/archive", {
          params: { path: { id } },
        }),
      );
  }
}

export async function listToolVersions(id: string): Promise<Schemas["ToolVersionList"]> {
  return unwrap(
    api.GET("/api/v1/tools/{id}/versions", {
      params: { path: { id } },
    }),
  );
}

export async function createToolVersion(
  id: string,
  body: Schemas["CreateToolVersionRequest"],
): Promise<ToolVersion> {
  return unwrap(
    api.POST("/api/v1/tools/{id}/versions", {
      params: { path: { id } },
      body,
    }),
  );
}
