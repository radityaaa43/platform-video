import { describe, expect, it } from "vitest";

import { buildCrumbs, type CrumbHandle } from "./crumbs";

const named = (label: string | undefined): CrumbHandle => ({ crumb: () => label });

describe("buildCrumbs", () => {
  it("lists the routes that name themselves, outermost first", () => {
    const trail = buildCrumbs([
      { pathname: "/", handle: undefined, loaderData: undefined },
      { pathname: "/clients", handle: named("Client"), loaderData: undefined },
      { pathname: "/clients/4", handle: { crumb: (d: unknown) => (d as { name: string }).name }, loaderData: { name: "Kopi Lereng" } },
    ]);
    expect(trail).toEqual([
      { to: "/clients", label: "Client" },
      { to: "/clients/4", label: "Kopi Lereng" },
    ]);
  });

  it("skips a route whose loader failed, so it has no label", () => {
    expect(buildCrumbs([{ pathname: "/clients/9", handle: named(undefined), loaderData: undefined }])).toEqual([]);
  });
});
