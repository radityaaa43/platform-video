import { describe, expect, it } from "vitest";

import { finalAspects, finalOutcome, parseAssets } from "./final-qc-form";

describe("finalOutcome", () => {
  it("needs all seven aspects judged for a PASS", () => {
    const all = Object.fromEntries(finalAspects.map((a) => [a.key, "PASS"]));
    expect(finalOutcome(all)).toEqual({ result: "PASS", missing: 0 });
    expect(finalOutcome({ audio: "PASS" })).toEqual({ result: null, missing: 6 });
  });

  it("fails on one FAIL whatever else is missing", () => {
    expect(finalOutcome({ cta: "FAIL" })).toEqual({ result: "FAIL", missing: 6 });
  });
});

describe("parseAssets", () => {
  it("reads one asset per line as name | license", () => {
    expect(parseAssets("Musik latar | Lisensi stok #7\n\nFont Inter | OFL")).toEqual([
      { label: "Musik latar", license: "Lisensi stok #7" },
      { label: "Font Inter", license: "OFL" },
    ]);
    expect(parseAssets("")).toEqual([]);
  });

  it("refuses a line without a license", () => {
    expect(parseAssets("Musik latar")).toBeNull();
    expect(parseAssets("| OFL")).toBeNull();
  });
});
