import { isRouteErrorResponse, type DataStrategyFunction, type DataStrategyResult, type RouterState } from "react-router";

import { ConnectionError } from "@/api/client";
import { errorMessage } from "@/messages";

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

/** Whether an action answered its form with a failure: every form result carries it as `error` or `errors`. */
const isFailure = ({ type, result }: DataStrategyResult) => {
  const answer = result as { error?: unknown; errors?: unknown } | null | undefined;
  return type === "data" && Boolean(answer?.error ?? answer?.errors);
};

const isRedirect = ({ result }: DataStrategyResult) => result instanceof Response && result.headers.has("Location");

/**
 * How the router runs loaders and actions: as it does by default, except that
 * - a page whose chunk is missing opens once more as a full load, which brings the new build. Offline it stays, with the error;
 * - a form whose action's chunk is missing gets an error to show, like any request that did not get through;
 * - what is on screen stays when loading it again fails, so an open dialog and what was typed in it survive. Not after a
 *   save: the page is then out of date, and says that it could not load;
 * - a page still loading when a fetcher's answer redirects elsewhere, such as to the sign-in page, is dropped. React Router
 *   (up to 8.5.5) does not abort that load, and its late answer would replace the page the person was sent to.
 * `state` is a function because the first load starts before createBrowserRouter returns.
 */
export function pageLoads(state: () => RouterState): DataStrategyFunction {
  let saved = false;
  let fetcherRedirects = 0;
  return async ({ matches, request, fetcherKey, runClientMiddleware }) => {
    const redirectsBefore = fetcherRedirects;
    const results = await runClientMiddleware(async () => {
      const called = matches.filter((m) => m.shouldCallHandler());
      const entries = called.map(async (m): Promise<[string, DataStrategyResult]> => [m.route.id, await m.resolve()]);
      return Object.fromEntries(await Promise.all(entries));
    });
    if (fetcherKey && Object.values(results).some(isRedirect)) fetcherRedirects++;
    const missing = ([, r]: [string, DataStrategyResult]) => r.type === "error" && chunkErrors.has(r.result as object);
    const lost = Object.entries(results).filter(missing);

    if (request.method !== "GET") {
      for (const [id] of lost) results[id] = { type: "data", result: { error: errorMessage("connection_lost") } };
      saved = !Object.values(results).some(isFailure);
      return results;
    }

    const { location, navigation, loaderData, errors, fetchers } = state();
    const isAt = (l: typeof location) => new URL(l.pathname + l.search, request.url).href === request.url;
    const samePage = isAt(location);
    if (!fetcherKey) {
      // Never answered, or the router would show this page. When the person moved on first, it ignores the redirect and wants the page.
      if (fetcherRedirects > redirectsBefore && !isAt(navigation.location ?? location)) return new Promise(() => {});
      if (lost.length === 0) retryChunks();
      else if ((await serverAnswers()) && claimReload()) {
        if (samePage) window.location.reload();
        else window.location.assign(request.url + (navigation.location?.hash ?? "")); // the request's URL has no hash
        return new Promise(() => {}); // the browser is leaving; keep the current page until it does
      }
    }

    const keep = !saved;
    if (!fetcherKey) saved = false;
    if (!keep) return results;
    // A page can also be a refusal with a form on it: a Brand the Agency Admin has no assignment on.
    const refused = samePage ? Object.values(errors ?? {}).find((e) => isRouteErrorResponse(e) && e.status < 500) : undefined;
    for (const [id, r] of Object.entries(results)) {
      if (r.type !== "error" || !isOutage(r.result)) continue;
      const shown: unknown = fetcherKey ? fetchers.get(fetcherKey)?.data : samePage ? loaderData[id] : undefined;
      if (shown !== undefined) results[id] = { type: "data", result: shown };
      else if (refused) results[id] = { type: "error", result: refused };
    }
    return results;
  };
}

/** Whether the server can be reached, asked before leaving a page that would otherwise become the browser's offline page. */
const serverAnswers = () => fetch("/", { cache: "no-store" }).then((r) => r.ok, () => false);
