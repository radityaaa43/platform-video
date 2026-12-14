import { describe, expect, it } from "vitest";

import { adProgress, createStoryboard, draftCostText, emptyMessage, estimateText, readShot } from "@/routes/storyboard-form";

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
    expect(adProgress(of("draft", "locked", "video_ready"), true)).toEqual({ label: "Draf", tone: "waiting", next: "1 dari 3 Variant belum dikunci. Lengkapi Shot, lalu kunci versinya." });
  });

  it("tells a role that cannot edit to wait for the Editor", () => {
    expect(adProgress(of("draft", "draft"), false).next).toBe("2 dari 2 Variant menunggu Editor mengunci.");
  });

  it("is locked once every Variant is, then says how many Video Versions are there", () => {
    expect(adProgress(of("locked", "locked"), true)).toMatchObject({ label: "Terkunci", tone: "info", next: "Sudah dikunci dan masuk produksi." });
    expect(adProgress(of("locked", "video_ready"), true).next).toBe("1 dari 2 Variant punya Video Version.");
  });

  it("is ready once every Variant has a Video Version", () => {
    expect(adProgress(of("video_ready", "video_ready"), true)).toMatchObject({ label: "Video siap", tone: "pass" });
  });
});
