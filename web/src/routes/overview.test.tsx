import { renderToStaticMarkup } from "react-dom/server";
import { createMemoryRouter, RouterProvider } from "react-router";
import { describe, expect, it } from "vitest";

import { OverviewPage } from "./overview";

const nothingYet = {
  brand: { id: 7, clientId: 1, name: "Kopi Pagi" },
  canManageCatalog: true,
  canManageCampaigns: true,
  campaigns: 0,
  skus: 0,
  hasLockedCharacter: false,
  hasVoice: false,
  hasTestScenes: false,
  hasSkuPhoto: false,
  hasClaim: false,
  hasAccount: false,
  approvalReady: false,
  variantsInProduction: 0,
  takesWaitingForQc: 0,
  variants: [],
  skuList: [] as { id: number; name: string; productName: string; referenceVersion: number }[],
  campaignList: [],
  characterList: [],
};
const allDone = { campaigns: 1, skus: 1, hasLockedCharacter: true, hasVoice: true, hasTestScenes: true, hasSkuPhoto: true, hasClaim: true, hasAccount: true, approvalReady: true };
const editor = { canManageCatalog: true, canManageCampaigns: false };
const looksOnly = { canManageCatalog: false, canManageCampaigns: false };

function render(overview: Partial<typeof nothingYet>, roles: string[]) {
  const router = createMemoryRouter([{ id: "app", path: "/", loader: () => null, children: [{ id: "overview", path: "brands/:brandId", loader: () => null, Component: OverviewPage }] }], {
    initialEntries: ["/brands/7"],
    hydrationData: { loaderData: { app: { brands: [{ id: 7, roles }] }, overview: { ...nothingYet, ...overview } } },
  });
  return renderToStaticMarkup(<RouterProvider router={router} />);
}

/** The setup checklist's rows: whether each is done, its title and where its action leads. */
function checklist(html: string) {
  const section = html.split("Siapkan Brand ini")[1]?.split("</section>")[0] ?? "";
  return section
    .split("<li")
    .slice(1)
    .map((row) => {
      const [, state, title] = row.match(/<span class="sr-only">(Selesai|Belum): <\/span>([^<]+)</)!;
      return { done: state === "Selesai", title, to: row.match(/href="([^"]+)"/)?.[1] };
    });
}

describe("the Brand setup checklist", () => {
  it("lists every prerequisite in the order it can be done, each with a link", () => {
    expect(checklist(render({}, ["account_manager"]))).toEqual([
      { done: false, title: "Tambah Voice", to: "/brands/7/voices" },
      { done: false, title: "Tambah dua Scene", to: "/brands/7/scenes" },
      { done: false, title: "Buat dan kunci Character pertama", to: "/brands/7/characters" },
      { done: false, title: "Tambah Product dan SKU dengan foto", to: "/brands/7/products" },
      { done: false, title: "Catat klaim yang disetujui", to: "/brands/7/claims" },
      { done: false, title: "Tambah akun media sosial", to: "/brands/7/settings" },
      { done: false, title: "Tetapkan Aturan persetujuan Brand", to: "/brands/7/settings" },
      { done: false, title: "Buat Campaign pertama", to: "/brands/7/campaigns" },
    ]);
  });

  it("keeps the SKU step open until a SKU has a reference photo, and leads to that SKU", () => {
    const sku = { id: 31, name: "Rose 02", productName: "Rose Lipstick", referenceVersion: 0 };
    const step = (o: Partial<typeof nothingYet>) => checklist(render(o, ["editor"])).find((s) => s.title?.startsWith("Tambah Product"));
    expect(step({ ...editor, skus: 1, skuList: [sku] })).toMatchObject({ done: false, to: "/brands/7/skus/31" });
    expect(step({ ...editor, skus: 1, skuList: [{ ...sku, referenceVersion: 1 }], hasSkuPhoto: true })).toMatchObject({ done: true, to: undefined });
  });

  it("counts Voice and Scene as done once a locked Character is usable, such as one of the Agency's", () => {
    expect(checklist(render({ hasLockedCharacter: true }, ["account_manager"])).slice(0, 3).map((s) => s.done)).toEqual([true, true, true]);
  });

  it("links each person only to what they may do", () => {
    const linked = (html: string) => checklist(html).flatMap((s) => (s.to ? [s.to] : []));
    expect(linked(render(editor, ["editor"]))).toEqual(["/brands/7/voices", "/brands/7/scenes", "/brands/7/characters", "/brands/7/products"]);
    expect(linked(render(looksOnly, ["publisher"]))).toEqual(["/brands/7/settings"]);
    expect(linked(render(looksOnly, ["qc_reviewer"]))).toEqual([]);
    expect(render(looksOnly, ["client_viewer"])).not.toContain("Siapkan Brand ini");
  });

  it("goes away only when every step is done", () => {
    expect(render(allDone, ["account_manager"])).not.toContain("Siapkan Brand ini");
    for (const step of ["hasLockedCharacter", "hasSkuPhoto", "hasClaim", "hasAccount", "approvalReady"] as const) {
      expect(render({ ...allDone, [step]: false }, ["account_manager"]), step).toContain("Siapkan Brand ini");
    }
  });
});
