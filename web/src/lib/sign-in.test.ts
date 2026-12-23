import { createMemoryRouter, redirect, type RouteObject } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";

import { setCsrfToken } from "@/api/client";
import { askToSignIn, returnPath } from "./sign-in";

describe("the page sign-in returns to", () => {
  it.each(["/brands/7/publication", "/brands/1/campaigns/2/storyboards/3?variant=4&tab=take#shot-5", "/invitation#raw-token", "/search?q=https://evil.example"])("is the asked page %s", (next) => {
    expect(returnPath(next)).toBe(next);
  });

  it.each([
    ["nothing asked", null],
    ["an empty value", ""],
    ["an absolute URL", "https://evil.example/brands"],
    ["a script URL", "javascript:alert(1)"],
    ["a relative path", "brands"],
    ["a protocol-relative URL", "//evil.example"],
    ["a backslash host", "/\\evil.example"],
    ["a backslash pair", "\\\\evil.example"],
    ["a tab before the host", "/\t/evil.example"],
    ["a dot segment before the host", "/.//evil.example"],
    ["a parent segment before the host", "/brands/..//evil.example"],
    ["an encoded slash host", "/%2Fevil.example"],
    ["an encoded backslash host", "/%5Cevil.example"],
    ["a fully encoded host", "%2F%2Fevil.example"],
    ["a broken encoding", "/%zz"],
    ["the sign-in page", "/login"],
    ["the sign-in page with a query", "/login?next=/brands"],
    ["the sign-in page in another case", "/Login/"],
    ["the sign-in page, encoded", "/%6Cogin"],
    ["the sign-in page behind a dot segment", "/brands/../login"],
  ])("is the Dashboard for %s", (_, next) => {
    expect(returnPath(next)).toBe("/dashboard");
  });
});

describe("a page that answers 401", () => {
  let sessionEnded = false;
  afterEach(() => {
    setCsrfToken("");
    sessionEnded = false;
  });

  const signedOut = () => {
    throw redirect("/login");
  };
  // Like main.tsx: the session loader sits on the layout, and the page's own loader answers 401 as well.
  const open = async (at: string, routes: RouteObject[]) => {
    const router = createMemoryRouter(
      [
        { path: "/login", Component: () => null },
        { id: "app", path: "/", middleware: [askToSignIn(() => router)], loader: () => (sessionEnded ? signedOut() : null), children: routes },
      ],
      { initialEntries: [at] },
    );
    if (!router.state.initialized) await vi.waitFor(() => expect(router.state.initialized).toBe(true));
    return router;
  };
  const signInPage = (router: ReturnType<typeof createMemoryRouter>) => {
    const { pathname, search } = router.state.location;
    return { pathname, ...Object.fromEntries(new URLSearchParams(search)) };
  };

  it("asks for a sign-in that comes back to the opened address", async () => {
    const router = await open("/brands/7?tab=video#shot-5", [{ path: "brands/:brandId", loader: signedOut }]);
    expect(signInPage(router)).toEqual({ pathname: "/login", next: "/brands/7?tab=video#shot-5" });
  });

  it("says the session ended when this browser had one", async () => {
    setCsrfToken("csrf");
    sessionEnded = true;
    const router = await open("/brands/7", [{ path: "brands/:brandId", loader: signedOut }]);
    expect(signInPage(router)).toEqual({ pathname: "/login", next: "/brands/7", expired: "1" });
  });

  it("asks for a sign-in, not an error page, when the session ends halfway through a page's requests", async () => {
    setCsrfToken("csrf");
    const router = await open("/brands", [{ path: "brands" }, { path: "brands/:brandId", loader: () => Promise.reject(new Response(null, { status: 401 })) }]);
    await router.navigate("/brands/7?tab=paket");
    expect(signInPage(router)).toEqual({ pathname: "/login", next: "/brands/7?tab=paket", expired: "1" });
    expect(router.state.errors).toBeNull();
  });

  it("comes back to the page a link asked for, not the one it was on", async () => {
    const router = await open("/brands", [{ path: "brands" }, { path: "qc", loader: signedOut }]);
    await router.navigate("/qc");
    expect(signInPage(router)).toEqual({ pathname: "/login", next: "/qc" });
  });

  it("comes back to the open page when an action, which may have no page of its own, answers 401", async () => {
    const router = await open("/brands/7", [{ path: "brands/:brandId" }, { path: "brands/:brandId/purge", loader: signedOut, action: signedOut }]);
    const formData = new FormData();
    await router.navigate("/brands/7/purge", { formMethod: "post", formData });
    expect(signInPage(router)).toEqual({ pathname: "/login", next: "/brands/7" });
  });

  it("comes back to the open page when a background load answers 401", async () => {
    const router = await open("/brands/7", [{ path: "brands/:brandId" }, { path: "brands/:brandId/purge", loader: signedOut }]);
    await router.fetch("purge-preview", "app", "/brands/7/purge");
    expect(signInPage(router)).toEqual({ pathname: "/login", next: "/brands/7" });
  });

  it("leaves every other redirect alone", async () => {
    const router = await open("/", [{ index: true, loader: () => redirect("/dashboard") }, { path: "dashboard" }]);
    expect(router.state.location.pathname).toBe("/dashboard");
  });
});
