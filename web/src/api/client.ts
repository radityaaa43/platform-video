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

/** localStorage key that outlives the tab and the session cookie: this browser signed in and has not signed out. */
const SIGNED_IN = "studio-signed-in";

/** Remember the session's CSRF token; every mutation sends it as X-CSRF-Token. An empty token means signed out. */
export function setCsrfToken(token: string) {
  csrfToken = token;
  try {
    if (token) localStorage.setItem(SIGNED_IN, "1");
    else localStorage.removeItem(SIGNED_IN);
  } catch {
    /* storage blocked: only this page load remembers */
  }
}

/** Whether a 401 now means a session ended, rather than that nobody signed in here. */
export function hadSession(): boolean {
  try {
    return csrfToken !== "" || localStorage.getItem(SIGNED_IN) !== null;
  } catch {
    return csrfToken !== "";
  }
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
