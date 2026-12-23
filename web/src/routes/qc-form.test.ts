import { describe, expect, it } from "vitest";

import { aspects, aspectsFor, failReasons, heldLine, outcome, type Judgement } from "@/routes/qc-form";

const allPass = Object.fromEntries(aspects.map((a) => [a.key, "PASS"])) as Judgement;

describe("Take QC outcome", () => {
  it("passes only when every aspect passed", () => {
    expect(outcome(allPass, true)).toEqual({ result: "PASS", missing: 0 });
  });

  it("does not ask for lip-sync of a Take that is not of a Talking Shot", () => {
    const withoutLipSync: Judgement = { ...allPass };
    delete withoutLipSync.lip_sync;
    expect(aspectsFor(false).map((a) => a.key)).not.toContain("lip_sync");
    expect(outcome(withoutLipSync, false)).toEqual({ result: "PASS", missing: 0 });
    expect(outcome(withoutLipSync, true)).toEqual({ result: null, missing: 1 });
  });

  it("is undecided while an aspect is not judged and nothing failed", () => {
    expect(outcome({ ...allPass, lip_sync: undefined }, true)).toEqual({ result: null, missing: 1 });
    expect(outcome({}, true)).toEqual({ result: null, missing: 7 });
  });

  it("fails on one FAIL, even before the other aspects are judged", () => {
    expect(outcome({ ...allPass, claims: "FAIL" }, true)).toEqual({ result: "FAIL", missing: 0 });
    expect(outcome({ identity: "FAIL" }, true)).toEqual({ result: "FAIL", missing: 6 });
  });
});

describe("Take QC fail reasons", () => {
  it("names each failed aspect with its reason, in the order of the gate", () => {
    expect(failReasons({ qcFailed: ["anatomy", "lip_sync"], qcReasons: { lip_sync: "Bibir tertinggal dari suara.", anatomy: "Enam jari di tangan kiri." } })).toEqual([
      "Anatomi: Enam jari di tangan kiri.",
      "Sinkronisasi bibir: Bibir tertinggal dari suara.",
    ]);
  });

  it("is empty for a Take with no reasons", () => {
    expect(failReasons({})).toEqual([]);
  });

  it("names the aspects a QC Reviewer failed and their note", () => {
    expect(failReasons({ qcFailed: ["claims", "anatomy"], qcNotes: "Enam jari" })).toEqual(["Aspek gagal: Anatomi, Klaim", "Catatan QC Reviewer: Enam jari"]);
  });
});

describe("Automated QC holds", () => {
  it("names the aspects a QC Reviewer must check", () => {
    expect(heldLine(["audio", "subtitles"])).toBe("Menunggu QC Reviewer: Automated QC tidak bisa memastikan Audio, Subtitel.");
  });

  it("says nothing when nothing waits", () => {
    expect(heldLine(undefined)).toBeUndefined();
  });
});
