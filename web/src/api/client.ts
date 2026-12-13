// Typed client for /api/v1. Types come from api/openapi.yaml via `npm run gen:api`; never edit schema.d.ts.
import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Session = components["schemas"]["Session"];
export type Client = components["schemas"]["Client"];
export type ApiError = components["schemas"]["Error"];
export type BrandRole = components["schemas"]["BrandRole"];

export const api = createClient<paths>({ baseUrl: "/api/v1" });

let csrfToken = "";

/** Remember the session's CSRF token; every mutation sends it as X-CSRF-Token. */
export function setCsrfToken(token: string) {
  csrfToken = token;
}

api.use({
  onRequest({ request }) {
    if (csrfToken && !["GET", "HEAD", "OPTIONS"].includes(request.method)) {
      request.headers.set("X-CSRF-Token", csrfToken);
    }
    return request;
  },
});
