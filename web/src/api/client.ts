// Typed client for /api/v1. Types come from api/openapi.yaml via `npm run gen:api`; never edit schema.d.ts.
import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Session = components["schemas"]["Session"];
export type Client = components["schemas"]["Client"];
export type ApiError = components["schemas"]["Error"];
export type BrandRole = components["schemas"]["BrandRole"];

export const api = createClient<paths>({ baseUrl: "/api/v1" });

/** No response came back: offline, or the server could not be reached. */
export class ConnectionError extends Error {}

const isRead = (request: Request) => ["GET", "HEAD", "OPTIONS"].includes(request.method);

let csrfToken = "";

/** Remember the session's CSRF token; every mutation sends it as X-CSRF-Token. */
export function setCsrfToken(token: string) {
  csrfToken = token;
}

api.use({
  onRequest({ request }) {
    if (csrfToken && !isRead(request)) {
      request.headers.set("X-CSRF-Token", csrfToken);
    }
    return request;
  },
  // A proxy's error body is empty or HTML; openapi-fetch leaves an empty one out, and a form would take that for success.
  onResponse({ request, response }) {
    if (response.ok || isRead(request) || response.headers.get("Content-Type")?.includes("application/json")) return;
    return Response.json({ error: "internal_error" } satisfies ApiError, { status: response.status });
  },
  // A lost read is the page's error; a lost mutation answers its form like any refusal. Never retried: it may have reached the server.
  onError({ request, error }) {
    return isRead(request) ? new ConnectionError("no response", { cause: error }) : Response.json({ error: "connection_lost" } satisfies ApiError, { status: 503 });
  },
});
