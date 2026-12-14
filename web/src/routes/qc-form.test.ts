import { describe, expect, it } from "vitest";

import { aspects, outcome, type Judgement } from "@/routes/qc-form";

const allPass = Object.fromEntries(aspects.map((a) => [a.key, "PASS"])) as Judgement;

describe("Take QC outcome", () => {
  it("passes only when every aspect passed", () => {
    expect(outcome(allPass)).toEqual({ result: "PASS", missing: 0 });
  });

  it("is undecided while an aspect is not judged and nothing failed", () => {
    expect(outcome({ ...allPass, lip_sync: undefined })).toEqual({ result: null, missing: 1 });
    expect(outcome({})).toEqual({ result: null, missing: 7 });
  });

  it("fails on one FAIL, even before the other aspects are judged", () => {
    expect(outcome({ ...allPass, claims: "FAIL" })).toEqual({ result: "FAIL", missing: 0 });
    expect(outcome({ identity: "FAIL" })).toEqual({ result: "FAIL", missing: 6 });
  });
});
