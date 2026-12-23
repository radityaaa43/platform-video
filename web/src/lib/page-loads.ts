import type { DataStrategyFunction, DataStrategyResult, RouterState } from "react-router";

import { ConnectionError } from "@/api/client";
import { toast } from "@/design-system/ui/sonner";

// The import() failures Vite reported: chunks that could not be fetched, because of the connection or because a new build replaced them.
const chunkErrors = new WeakSet<object>();
window.addEventListener("vite:preloadError", (event) => chunkErrors.add(event.payload));

/** sessionStorage key: this tab already reloaded for a missing chunk and no page has loaded well since. */
const reloadedKey = "chunk-reload";

/** Claims the tab's one reload; false when it is used up, or when storage is blocked and a loop could not be stopped. */
function claimReload(): boolean {
  try {
    if (sessionStorage.getItem(reloadedKey)) return false;
    sessionStorage.setItem(reloadedKey, "1");
    return true;
  } catch {
    return false;
  }
}

/** Gives the tab its reload back: after a good page load, or when the person asks to try again. */
export function retryChunks() {
  try {
    sessionStorage.removeItem(reloadedKey);
  } catch {
    // storage blocked: claimReload never reloads either
  }
}

const isOutage = (error: unknown) => error instanceof ConnectionError || (error instanceof Response && error.status >= 500);

/**
 * How the router runs loaders and actions: as it does by default, except that
 * - a page whose chunk is missing opens once more as a full load, which brings the new build. Offline it stays, with the error;
 * - data that is already on screen stays when loading it again fails, so an open dialog and what was typed in it survive.
 * `state` is a function because the first load starts before createBrowserRouter returns.
 */
export function pageLoads(state: () => RouterState): DataStrategyFunction {
  return async ({ matches, request, fetcherKey, runClientMiddleware }) => {
    const results = await runClientMiddleware(async () => {
      const called = matches.filter((m) => m.shouldCallHandler());
      const entries = called.map(async (m): Promise<[string, DataStrategyResult]> => [m.route.id, await m.resolve()]);
      return Object.fromEntries(await Promise.all(entries));
    });
    if (request.method !== "GET") return results;

    if (!fetcherKey) {
      if (!Object.values(results).some((r) => r.type === "error" && chunkErrors.has(r.result as object))) retryChunks();
      else if ((await serverAnswers()) && claimReload()) {
        window.location.assign(request.url);
        return new Promise(() => {}); // the browser is leaving; keep the current page until it does
      }
    }

    const { location, loaderData, fetchers } = state();
    const samePage = new URL(location.pathname + location.search, request.url).href === request.url;
    for (const [id, r] of Object.entries(results)) {
      const shown: unknown = fetcherKey ? fetchers.get(fetcherKey)?.data : samePage ? loaderData[id] : undefined;
      if (r.type !== "error" || !isOutage(r.result) || shown === undefined) continue;
      results[id] = { type: "data", result: shown };
      toast("Data terbaru belum bisa dimuat. Halaman ini menampilkan data terakhir.", { id: "stale-data" });
    }
    return results;
  };
}

/** Whether the server can be reached, asked before leaving a page that would otherwise become the browser's offline page. */
const serverAnswers = () => fetch("/", { cache: "no-store" }).then((r) => r.ok, () => false);
