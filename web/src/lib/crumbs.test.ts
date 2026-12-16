import { describe, expect, it } from "vitest";

import { buildCrumbs, buildTitle, type CrumbHandle } from "./crumbs";

describe("buildTitle", () => {
  const trail = (...labels: string[]) => labels.map((label) => ({ to: "/", label }));

  it("names the page, then its Brand, then Studio", () => {
    expect(buildTitle(trail("Kopi Pagi", "Product"), "Kopi Pagi")).toBe("Product, Kopi Pagi, Studio");
    expect(buildTitle(trail("Kopi Pagi", "Campaign", "Ramadan"), "Kopi Pagi")).toBe("Ramadan, Kopi Pagi, Studio");
  });

  it("falls back to the crumb above when the page is the Brand itself or nothing is Brand-scoped", () => {
    expect(buildTitle(trail("Brand saya", "Kopi Pagi"), "Kopi Pagi")).toBe("Kopi Pagi, Brand saya, Studio");
    expect(buildTitle(trail("Client", "Mitra"))).toBe("Mitra, Client, Studio");
    expect(buildTitle(trail("Dashboard"))).toBe("Dashboard, Studio");
  });

  it("is just Studio when no route names itself", () => {
    expect(buildTitle([])).toBe("Studio");
  });
});

const named = (label: string | undefined): CrumbHandle => ({ crumb: () => label });

describe("buildCrumbs", () => {
  it("lists the routes that name themselves, outermost first", () => {
    const trail = buildCrumbs([
      { pathname: "/", params: {}, handle: undefined, loaderData: undefined },
      { pathname: "/clients", params: {}, handle: named("Client"), loaderData: undefined },
      { pathname: "/clients/4", params: {}, handle: { crumb: (d: unknown) => (d as { name: string }).name }, loaderData: { name: "Kopi Lereng" } },
    ]);
    expect(trail).toEqual([
      { to: "/clients", label: "Client" },
      { to: "/clients/4", label: "Kopi Lereng" },
    ]);
  });

  it("skips a route whose loader failed, so it has no label", () => {
    expect(buildCrumbs([{ pathname: "/clients/9", params: {}, handle: named(undefined), loaderData: undefined }])).toEqual([]);
  });

  it("puts a route's named parents before it", () => {
    const sku: CrumbHandle = { crumb: () => "Rose 02", parents: (p) => [{ to: `/brands/${p.brandId}/products`, label: "Product dan SKU" }] };
    expect(buildCrumbs([{ pathname: "/brands/3/skus/8", params: { brandId: "3" }, handle: sku, loaderData: undefined }])).toEqual([
      { to: "/brands/3/products", label: "Product dan SKU" },
      { to: "/brands/3/skus/8", label: "Rose 02" },
    ]);
  });

  it("gives parents the loader data, so a parent can carry a name the route loaded", () => {
    const scenes: CrumbHandle = {
      crumb: () => "Scene",
      parents: (p, d) => [{ to: `/brands/${p.brandId}/products`, label: (d as { brand: { name: string } }).brand.name }],
    };
    expect(buildCrumbs([{ pathname: "/brands/3/scenes", params: { brandId: "3" }, handle: scenes, loaderData: { brand: { name: "Kopi Pagi" } } }])).toEqual([
      { to: "/brands/3/products", label: "Kopi Pagi" },
      { to: "/brands/3/scenes", label: "Scene" },
    ]);
  });
});
