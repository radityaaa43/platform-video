import { createMemoryRouter, redirect, type RouteObject } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ConnectionError } from "@/api/client";

// The browser: Vite's preload error event, the tab's storage, and an address to open.
const stored = new Map<string, string>();
const opened: string[] = [];
let serverUp = true;
vi.stubGlobal("window", Object.assign(new EventTarget(), {
    location: { assign: (url: string) => opened.push(new URL(url).pathname), reload: () => opened.push("reload") },
  }));
vi.stubGlobal("sessionStorage", {
  getItem: (k: string) => stored.get(k) ?? null,
  setItem: (k: string, v: string) => stored.set(k, v),
  removeItem: (k: string) => stored.delete(k),
});
vi.stubGlobal("fetch", () => (serverUp ? Promise.resolve(new Response("<!doctype html>")) : Promise.reject(new TypeError("Failed to fetch"))));

const { pageLoads, retryChunks } = await import("./page-loads");

/** Fails like a build's import() of a chunk that cannot be fetched: Vite reports the error, then throws it. */
function missingChunk(): Promise<never> {
  const error = new TypeError("Failed to fetch dynamically imported module");
  window.dispatchEvent(Object.assign(new Event("vite:preloadError"), { payload: error }));
  return Promise.reject(error);
}

const Page = () => null;

async function open(children: RouteObject[], at = "/") {
  const router = createMemoryRouter([{ id: "app", path: "/", Component: Page, ErrorBoundary: Page, children: [{ index: true, Component: Page }, ...children] }], {
    initialEntries: [at],
    dataStrategy: pageLoads(() => router.state),
  });
  await vi.waitFor(() => expect(router.state.initialized).toBe(true));
  return router;
}

beforeEach(() => {
  stored.clear();
  opened.length = 0;
  serverUp = true;
});

describe("a page chunk that is missing", () => {
  it("opens the page once from the new build, then shows the error instead of looping", async () => {
    const router = await open([{ id: "voices", path: "voices", lazy: missingChunk }]);
    void router.navigate("/voices");
    await vi.waitFor(() => expect(opened).toEqual(["/voices"]));

    // The document loads again at that address; the tab's storage survives.
    const reloaded = await open([{ id: "voices", path: "voices", lazy: missingChunk }], "/voices");
    expect(reloaded.state.errors).toBeTruthy();
    expect(opened).toEqual(["/voices"]);
  });

  it("may reload again after a page has loaded well", async () => {
    stored.set("chunk-reload", "1");
    const router = await open(
      [
        { id: "clients", path: "clients", lazy: () => Promise.resolve({ Component: Page, loader: () => "ok" }) },
        { id: "voices", path: "voices", lazy: missingChunk },
      ],
      "/clients",
    );
    void router.navigate("/voices");
    await vi.waitFor(() => expect(opened).toEqual(["/voices"]));
  });

  it("may reload again when the person asks for a retry", async () => {
    stored.set("chunk-reload", "1");
    const router = await open([{ id: "voices", path: "voices", lazy: missingChunk }], "/voices");
    expect(opened).toEqual([]);
    retryChunks();
    void router.revalidate();
    await vi.waitFor(() => expect(opened).toEqual(["reload"])); // a reload keeps the address, with an Invitation's #token
  });

  it("shows the error without leaving the page while offline, and a retry recovers", async () => {
    serverUp = false;
    let online = false;
    const router = await open([{ id: "voices", path: "voices", lazy: () => (online ? Promise.resolve({ Component: Page }) : missingChunk()) }]);
    await router.navigate("/voices");
    expect(router.state.errors).toBeTruthy();
    expect(opened).toEqual([]);
    online = true;
    await router.revalidate();
    expect(router.state.errors).toBeNull();
  });
});

describe("a page that is already open", () => {
  const send = (router: Awaited<ReturnType<typeof open>>, to: string) => {
    const formData = new FormData();
    formData.set("name", "Lumbung");
    return router.fetch("form", "app", to, { formMethod: "post", formData });
  };
  const failWith = async (failure: unknown, answer: object = { error: "Koneksi terputus." }) => {
    let fail = false;
    const router = await open([
      {
        id: "clients",
        path: "clients",
        Component: Page,
        loader: () => {
          if (fail) throw failure;
          return { clients: ["Lumbung"] };
        },
        action: () => answer,
      },
    ]);
    await router.navigate("/clients");
    fail = true;
    return router;
  };

  it("keeps its data when a form fails offline and the reload of the data fails too", async () => {
    const router = await failWith(new ConnectionError("no response"));
    await send(router, "/clients");
    expect(router.state.errors).toBeNull();
    expect(router.state.loaderData.clients).toEqual({ clients: ["Lumbung"] });
  });

  it("shows the error after a save, because the data on screen is then out of date", async () => {
    const router = await failWith(new ConnectionError("no response"), { ok: true });
    await send(router, "/clients");
    expect(router.state.errors).toBeTruthy();
  });

  it("answers the form when the code of its action cannot be fetched, and never leaves the page", async () => {
    const router = await open([
      { id: "clients", path: "clients", Component: Page, loader: () => "ok" },
      { id: "assign", path: "assign", lazy: missingChunk },
    ]);
    await router.navigate("/clients");
    let answer: unknown;
    router.subscribe((s) => (answer = s.fetchers.get("form")?.data ?? answer));
    await send(router, "/assign");
    expect(answer).toEqual({ error: expect.stringContaining("Koneksi terputus") });
    expect(router.state.errors).toBeNull();
    expect(opened).toEqual([]);
  });

  it("keeps a not-found page, which may offer a form, when loading it again fails", async () => {
    let failure: unknown = new Response(null, { status: 404 });
    const router = await open([{ id: "brand", path: "brand", Component: Page, loader: () => Promise.reject(failure), action: () => ({ error: "Koneksi terputus." }) }]);
    await router.navigate("/brand");
    failure = new ConnectionError("no response");
    await send(router, "/brand");
    expect(Object.values(router.state.errors ?? {})).toMatchObject([{ status: 404 }]);
  });

  it("keeps its data when the server fails", async () => {
    const router = await failWith(new Response(null, { status: 502 }));
    await router.revalidate();
    expect(router.state.errors).toBeNull();
  });

  it("still shows a page that is gone or no longer allowed", async () => {
    const router = await failWith(new Response(null, { status: 404 }));
    await router.revalidate();
    expect(router.state.errors).toBeTruthy();
  });

  it("shows the error of a different page that fails to load", async () => {
    const router = await open([{ id: "brand", path: "brands/:id", Component: Page, loader: ({ params }) => (params.id === "1" ? "Lumbung" : Promise.reject(new ConnectionError("no response"))) }]);
    await router.navigate("/brands/1");
    await router.navigate("/brands/2");
    expect(router.state.errors).toBeTruthy();
  });
});

describe("a page still loading when a form is sent to another page", () => {
  it.each([
    ["loads", () => "the tab"],
    ["asks for a sign-in", () => redirect("/login?next=/login")],
  ])("stays on the other page when the first one %s later", async (_, answer) => {
    let finish = () => {};
    const loading = new Promise<void>((resolve) => (finish = resolve));
    const late = vi.fn(() => loading.then<unknown>(answer));
    const router = await open([
      { path: "tab", loader: late },
      { path: "save", action: () => redirect("/login?next=/tab") },
      { path: "login" },
    ]);
    void router.navigate("/tab");
    await vi.waitFor(() => expect(late).toHaveBeenCalled());
    await router.fetch("save", "app", "/save", { formMethod: "post", formData: new FormData() });
    const address = () => router.state.location.pathname + router.state.location.search;
    expect(address()).toBe("/login?next=/tab");

    finish();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(address()).toBe("/login?next=/tab");
  });

  it("still opens when the person asked for it after sending the form", async () => {
    let refuse = () => {};
    let finish = () => {};
    const refused = new Promise<void>((resolve) => (refuse = resolve));
    const loading = new Promise<void>((resolve) => (finish = resolve));
    const router = await open([
      { path: "tab", loader: () => loading.then(() => "the tab") },
      { path: "save", action: () => refused.then(() => redirect("/login")) },
      { path: "login" },
    ]);
    void router.fetch("save", "app", "/save", { formMethod: "post", formData: new FormData() });
    const opening = router.navigate("/tab");
    refuse();
    await new Promise((resolve) => setTimeout(resolve, 20));
    finish();
    await opening;
    expect(router.state.location.pathname).toBe("/tab");
  });
});
