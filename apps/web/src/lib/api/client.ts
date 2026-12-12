import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export const api = createClient<paths>({
  baseUrl: "/",
  credentials: "same-origin",
});

export type Schemas = components["schemas"];

export class ApiError extends Error {
  readonly status: number;
  readonly problem?: Schemas["Problem"];
  readonly requestId?: string;

  constructor(status: number, problem?: Schemas["Problem"], requestId?: string) {
    super(problem?.detail || problem?.title || `Request failed with status ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.problem = problem;
    this.requestId = requestId ?? problem?.request_id ?? undefined;
  }
}

type Result<T> = {
  data?: T;
  error?: unknown;
  response: Response;
};

/**
 * Normalizes openapi-fetch results into values or typed ApiError exceptions.
 */
export async function unwrap<T>(result: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await result;
  if (error) {
    const problem = isProblem(error) ? error : undefined;
    throw new ApiError(
      response.status,
      problem,
      response.headers.get("X-Request-ID") ?? undefined,
    );
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return data as T;
}

function isProblem(value: unknown): value is Schemas["Problem"] {
  return (
    typeof value === "object" &&
    value !== null &&
    "title" in value &&
    "status" in value &&
    "type" in value
  );
}

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message;
  }
  if (error instanceof Error) {
    return error.message;
  }
  return "An unexpected error occurred.";
}
