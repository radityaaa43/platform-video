import { renderToStaticMarkup } from "react-dom/server";
import { createMemoryRouter, RouterProvider } from "react-router";
import { expect, it } from "vitest";

import type { WorkItem } from "@/lib/work-groups";

import { DashboardPage } from "./dashboard";

/** The rows of "Perlu tindakan Anda" ("Needs your action"): the text of each and where it leads. */
function rows(workQueue: WorkItem[]) {
  const router = createMemoryRouter([{ id: "app", path: "/", loader: () => null, children: [{ id: "dashboard", path: "dashboard", loader: () => null, Component: DashboardPage }] }], {
    initialEntries: ["/dashboard"],
    hydrationData: { loaderData: { app: { user: {}, brands: [], workQueue }, dashboard: { costs: null, board: null, brands: [], query: {} } } },
  });
  return renderToStaticMarkup(<RouterProvider router={router} />)
    .split("<li")
    .slice(1)
    .map((row) => ({ to: row.match(/href="([^"]+)"/)?.[1], text: row.slice(row.indexOf(">") + 1).replace(/<[^>]+>/g, "|").replace(/\|+/g, "|") }));
}

it("names every post with an unknown result on a row of its own that opens the post and says a retry is safe", () => {
  const post = (intentId: number, variantPosition: number): WorkItem => ({
    kind: "publication_uncertain", count: 1, brandId: 2, brandName: "Kopi Pagi", campaignId: 3, campaignName: "Serum", adId: 4, variantId: 5, variantPosition,
    packageId: intentId, intentId, coreMessage: "Pesan", channel: "instagram", accountHandle: "kopipagi",
  });
  const got = rows([post(9, 1), post(8, 2)]);
  expect(got.map((r) => r.to)).toEqual(["/brands/2/publication#intent-9", "/brands/2/publication#intent-8"]);
  expect(got[0]!.text).toContain("Hasil kiriman belum diketahui");
  expect(got[0]!.text).toContain("Kopi Pagi, Serum, Instagram @kopipagi, Variant 1. Coba ulang memeriksa channel lebih dulu, jadi tidak tayang dua kali.");
  expect(got[1]!.text).toContain("Variant 2.");
});
