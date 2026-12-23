import type { ComponentProps } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createMemoryRouter, RouterProvider } from "react-router";
import { describe, expect, it } from "vitest";

import { FinalQCQueue } from "./final-qc";

const video: ComponentProps<typeof FinalQCQueue>["items"][number] = {
  id: 7,
  brandId: 3,
  brandName: "Brand Katalog",
  clientName: "Klien Contoh",
  campaignName: "Peluncuran",
  coreMessage: "Lembap seharian",
  storyboardVersionId: 5,
  variantPosition: 1,
  version: 1,
  origin: "assembled",
  durationMs: 30_000,
  sizeBytes: 1_000_000,
  createdAt: "2026-12-23T08:00:00Z",
  canReview: true,
  references: [
    { kind: "character", name: "Nadia", version: 2, media: "image", previewUrl: "/portrait" },
    { kind: "sku", name: "Serum 30 ml", version: 1, media: "image", previewUrl: "/sku" },
  ],
};

const render = (item: typeof video) => renderToStaticMarkup(<RouterProvider router={createMemoryRouter([{ path: "/", element: <FinalQCQueue items={[item]} more={false} /> }])} />);

describe("FinalQCQueue", () => {
  it("keeps the pass-all shortcut off, and says why, until the video is played", () => {
    const html = render(video);
    expect(html).toContain("Putar video ini dulu sebelum menandai semua aspek lulus.");
    expect(html).toMatch(/<button[^>]*\sdisabled=""[^>]*>(?:(?!<\/button>).)*Semua lulus/);
  });

  it("shows the pinned Character portrait and SKU reference with their versions", () => {
    const html = render(video);
    expect(html).toContain('src="/portrait"');
    expect(html).toContain('src="/sku"');
    expect(html).toContain("Nadia");
    expect(html).toContain("Character versi 2");
    expect(html).toContain("Serum 30 ml");
    expect(html).toContain("Referensi SKU versi 1");
  });

  it("names a reference whose file cannot be opened instead of leaving a gap", () => {
    const html = render({ ...video, references: [{ kind: "character", name: "Nadia", version: 2, media: "image" }] });
    expect(html).toContain("Nadia");
    expect(html).toContain("Berkas tidak tersedia");
    expect(html).not.toContain('src="/portrait"');
  });
});
