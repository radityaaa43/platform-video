import { redirect, type DataRouter, type DataStrategyResult, type MiddlewareFunction } from "react-router";

import { hadSession } from "@/api/client";

/** The page to open after sign-in: the asked one if it is a path in this app, else the Dashboard. */
export function returnPath(next: string | null): string {
  const home = "/dashboard";
  if (!next?.startsWith("/")) return home;
  try {
    // The URL parser reads the value as the browser will (dot segments, backslashes, tabs); any host works as the base.
    const base = "http://studio.invalid";
    const url = new URL(next, base);
    const path = decodeURIComponent(url.pathname);
    if (url.origin !== base || /^\/[/\\]/.test(path) || /^\/login\/?$/i.test(path)) return home;
    return url.pathname + url.search + url.hash;
  } catch {
    return home;
  }
}

/**
 * Loaders and actions answer a 401 with redirect("/login"). This adds, in one place, the page to come back to and whether
 * a session ended, which the sign-in page explains. A session can also end between two requests of one loader, whose 401 then
 * arrives as the page's error: shown as such it would take a half-filled form off the screen and lose it.
 */
export function askToSignIn(router: () => Pick<DataRouter, "state">): MiddlewareFunction {
  return async (_, next) => {
    const results = (await next()) as Record<string, DataStrategyResult>;
    for (const entry of Object.values(results)) {
      if (entry.result instanceof Response && entry.result.status === 401) entry.result = redirect("/login");
      const { result } = entry;
      if (!(result instanceof Response) || result.headers.get("Location") !== "/login") continue;
      const { navigation, location } = router().state;
      // A link is on its way to the page asked for. An action or a background load may have no page of its own: stay with the open one.
      const { pathname, search, hash } = navigation.state === "loading" ? navigation.location : location;
      const params = new URLSearchParams({ next: pathname + search + hash });
      if (hadSession()) params.set("expired", "1");
      // Changed in place: a redirect thrown from here would lose to the page's own.
      result.headers.set("Location", `/login?${params}`);
    }
  };
}
