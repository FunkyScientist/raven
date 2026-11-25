import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

const authRedirect: Middleware = {
  onResponse({ response, request }) {
    if (response.status === 401 && !new URL(request.url).pathname.startsWith("/admin/api/auth/")) {
      const here = window.location.pathname;
      if (here !== "/login" && here !== "/setup") {
        window.location.href = `/login?next=${encodeURIComponent(here + window.location.search)}`;
      }
    }
    return response;
  },
};

export const api = createClient<paths>({ baseUrl: "/admin/api", credentials: "same-origin" });
api.use(authRedirect);

type Result<T> = { data?: T; error?: unknown; response: Response };

/** Unwraps an openapi-fetch result, throwing ApiError with the server's message. */
export async function unwrap<T>(p: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await p;
  if (!response.ok) {
    const e = error as { detail?: string; title?: string; errors?: { message?: string; location?: string }[] } | undefined;
    let msg = e?.detail || e?.title || response.statusText || "Request failed";
    const first = e?.errors?.[0];
    if (response.status === 422 && first?.message && msg.toLowerCase().includes("validation")) {
      msg = `${first.location ? first.location.replace(/^body\./, "") + ": " : ""}${first.message}`;
    }
    throw new ApiError(response.status, msg);
  }
  return data as T;
}

export function errorMessage(e: unknown): string {
  if (e instanceof Error) return e.message;
  return "Something went wrong";
}
