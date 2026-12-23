import { describe, expect, it } from "vitest";

import type { PublicationStatus } from "@/lib/publication-status";
import { adProgress, createStoryboard, variantFacts, variantStage, draftCostText, emptyMessage, estimateText, readShot } from "@/routes/storyboard-form";

const form = (fields: Record<string, string | string[]>) => {
  const f = new FormData();
  for (const [k, v] of Object.entries(fields)) for (const x of [v].flat()) f.append(k, x);
  return f;
};

describe("readShot", () => {
  const valid = { durationSeconds: "5", framing: "wide", action: " Presenter menyapa ", dialogue: "", audioMode: "talking", productionRoute: "", skuId: "3", skuAssetId: "", sceneVersionId: "", sourceAssetId: ["7", "8"] };

  it("reads a complete Shot, trims text and turns an empty choice into none", () => {
    const read = readShot(form(valid));
    expect("body" in read && read.body).toMatchObject({ durationSeconds: 5, action: "Presenter menyapa", skuId: 3, skuAssetId: null, sceneVersionId: null, productionRoute: "", sourceAssetIds: [7, 8] });
  });

  it("reads the Approved Claims the script cites and refuses more than ten", () => {
    const read = readShot(form({ ...valid, claimId: ["4", "9"] }));
    expect("body" in read && read.body.claimIds).toEqual([4, 9]);
    const many = readShot(form({ ...valid, claimId: Array.from({ length: 11 }, (_, i) => String(i + 1)) }));
    expect("errors" in many && Object.keys(many.errors)).toEqual(["claimIds"]);
  });

  it("reads the Product State, and none when it is not chosen", () => {
    const open = readShot(form({ ...valid, productState: "open" }));
    expect("body" in open && open.body.productState).toBe("open");
    const none = readShot(form({ ...valid, productState: "" }));
    expect("body" in none && none.body.productState).toBeNull();
  });

  it("names the fields that are out of range", () => {
    const read = readShot(form({ ...valid, durationSeconds: "61", action: "a".repeat(1001) }));
    expect("errors" in read && Object.keys(read.errors).sort()).toEqual(["action", "durationSeconds"]);
  });
});

describe("estimateText", () => {
  it("charges the shared Shots once and each Variant its own, in US dollars", () => {
    // 1,416,800 + 3 * 607,200 micros = US$3.238400
    expect(estimateText({ currency: "USD", sharedMicros: 1_416_800, perVariantMicros: 607_200 }, 3)).toMatch(/^US\$\s?3,24$/);
  });
});

describe("createStoryboard", () => {
  it("asks for a core message when it is empty and for a shorter one when it is too long, without calling the API", async () => {
    const empty = await createStoryboard(1, 2, form({ coreMessage: "  ", variants: "2" }));
    expect(empty.errors.coreMessage).toBe(emptyMessage);
    const long = await createStoryboard(1, 2, form({ coreMessage: "a".repeat(501), variants: "2" }));
    expect(long.errors.coreMessage).toBe("Pesan inti paling banyak 500 karakter.");
  });
});

describe("draftCostText", () => {
  it("shows the actual price first and the estimate beside it, in US dollars", () => {
    expect(draftCostText({ estimatedMicros: 40_000, actualMicros: 45_000 })).toMatch(/^US\$\s?0,05 \(perkiraan US\$\s?0,04\)$/);
  });
});

describe("adProgress", () => {
  const of = (...states: ("draft" | "locked" | "video_ready")[]) => states.map((state) => ({ state }));

  it("is a draft while any Variant is, and counts what is left to lock", () => {
    expect(adProgress(of("draft", "locked", "video_ready"), true)).toEqual({ label: "1 video siap, 1 produksi, 1 draf", tone: "waiting", next: "1 dari 3 Variant belum dikunci. Lengkapi Shot, lalu kunci versinya." });
  });

  it("tells a role that cannot edit to wait for the Editor", () => {
    expect(adProgress(of("draft", "draft"), false).next).toBe("2 dari 2 Variant menunggu Editor mengunci.");
  });

  it("is locked once every Variant is, then says how many Video Versions are there", () => {
    expect(adProgress(of("locked", "locked"), true)).toMatchObject({ label: "2 produksi", tone: "info", next: "Sudah dikunci dan masuk produksi." });
    expect(adProgress(of("locked", "video_ready"), true).next).toBe("1 dari 2 Variant punya Video Version.");
  });

  it("is ready once every Variant has a Video Version", () => {
    expect(adProgress(of("video_ready", "video_ready"), true)).toMatchObject({ label: "2 video siap", tone: "pass" });
  });

  it("agrees with the Deliverable count for a Client role", () => {
    const locked = (publicationStatus?: PublicationStatus) => ({ state: "locked" as const, publicationStatus });
    expect(adProgress([locked("live"), locked()], false)).toEqual({ label: "1 terkirim, 1 produksi", tone: "info" });
    expect(adProgress([locked("approved"), locked("revision_requested")], false)).toMatchObject({ label: "1 terkirim, 1 dalam persetujuan", tone: "info" });
    expect(adProgress([locked("scheduled"), locked("approved")], false)).toEqual({ label: "2 terkirim", tone: "pass" });
  });
});

describe("variantStage", () => {
  type V = Parameters<typeof variantStage>[0];
  const video = (v: NonNullable<V["video"]>): V => ({ state: "video_ready", video: v });
  const base = { id: 1, version: 1 };

  it("follows a Variant from draft to production to its Video Version, each to the tab that holds the work", () => {
    expect(variantStage({ state: "draft" })).toEqual({ label: "Draf", tone: "waiting", tab: "shot" });
    expect(variantStage({ state: "locked" })).toEqual({ label: "Produksi", tone: "info", tab: "produksi" });
    expect(variantStage(video(base))).toEqual({ label: "Menunggu QC", tone: "waiting", tab: "video" });
    expect(variantStage(video({ ...base, qc: "FAIL" }))).toEqual({ label: "QC gagal", tone: "fail", tab: "video" });
  });

  it("reads a passed Video Version through its approval, then through the status of its packages", () => {
    const pass = { ...base, qc: "PASS" as const };
    const packaged = (v: object, status: PublicationStatus) => variantStage({ ...video({ ...pass, ...v }), publicationStatus: status });
    expect(variantStage(video(pass))).toMatchObject({ label: "Paket belum diajukan", tone: "waiting", tab: "paket" });
    expect(packaged({ approval: "pending" }, "waiting_for_approval")).toMatchObject({ label: "Menunggu persetujuan", tone: "waiting" });
    expect(packaged({ approval: "revision_requested" }, "revision_requested")).toMatchObject({ label: "Perlu revisi", tone: "fail" });
    expect(packaged({ approval: "approved" }, "approved")).toMatchObject({ label: "Disetujui", tone: "pass" });
    expect(packaged({ approval: "not_required" }, "approved")).toMatchObject({ label: "Disetujui", tone: "pass" });
    expect(packaged({ approval: "approved", publication: "scheduled" }, "scheduled")).toMatchObject({ label: "Terjadwal", tone: "info", tab: "paket" });
    expect(packaged({ approval: "approved", publication: "scheduled" }, "on_hold")).toMatchObject({ label: "Posting ditahan", tone: "waiting" });
    expect(packaged({ approval: "approved", publication: "published" }, "live")).toMatchObject({ label: "Tayang", tone: "pass" });
  });

  it("keeps the package that still needs work in front until something is scheduled", () => {
    const pass = { ...base, qc: "PASS" as const };
    expect(variantStage({ ...video({ ...pass, approval: "pending" }), publicationStatus: "approved" }).label).toBe("Menunggu persetujuan");
    expect(variantStage({ ...video({ ...pass, approval: "pending", publication: "published" }), publicationStatus: "live" }).label).toBe("Tayang");
  });

  it("gives a Client role, who gets no Video Version, the status of the packages", () => {
    expect(variantStage({ state: "locked", publicationStatus: "approved" })).toMatchObject({ label: "Disetujui", tone: "pass", tab: "paket" });
    expect(variantStage({ state: "locked", publicationStatus: "live" })).toMatchObject({ label: "Tayang", tone: "pass" });
    expect(variantStage({ state: "locked" })).toMatchObject({ label: "Produksi" });
  });
});

describe("variantFacts", () => {
  it("has none before a Video Version and states QC, approval and publication after", () => {
    expect(variantFacts({ state: "locked" })).toEqual([]);
    expect(variantFacts({ state: "video_ready", video: { id: 1, version: 2, qc: "PASS", approval: "approved" } })).toEqual([
      { label: "QC", value: "Lulus" },
      { label: "Persetujuan", value: "Disetujui" },
      { label: "Publikasi", value: "Belum" },
    ]);
    const published = (publicationStatus: PublicationStatus) => variantFacts({ state: "video_ready", video: { id: 1, version: 2 }, publicationStatus }).at(-1)!.value;
    expect(published("approved")).toBe("Belum");
    expect(published("upload_ready")).toBe("Siap diunggah manual");
    expect(published("live")).toBe("Tayang");
    expect(variantFacts({ state: "video_ready", video: { id: 1, version: 1 } })).toEqual([
      { label: "QC", value: "Belum ditinjau" },
      { label: "Persetujuan", value: "Belum diajukan" },
      { label: "Publikasi", value: "Belum" },
    ]);
  });
});
