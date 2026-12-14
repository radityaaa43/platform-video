import { describe, expect, it } from "vitest";

import { estimateText, readShot } from "@/routes/storyboard-form";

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
