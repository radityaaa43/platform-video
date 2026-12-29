import { describe, expect, it } from "vitest";

import { expressivenessOf, extendLimit, regenerateCopy } from "./generation-limit-form";

// The range is checked before the API call, so a mistake never leaves the browser (the server checks again).
describe("extendLimit", () => {
  it.each([0, 11, 1.5, Number.NaN])("asks for 1 to 10 extra attempts, not %s", async (attempts) => {
    expect(await extendLimit(1, 2, "action", attempts)).toEqual({ error: "Isi jumlah percobaan tambahan antara 1 dan 10.", field: "attempts" });
  });
});

// A talking Shot's Regenerate and limit extension carry the SOP's setting; any other Shot sends none.
describe("expressivenessOf", () => {
  it.each([
    ["high", "high"],
    ["low", "low"],
    ["loud", undefined],
  ])("reads %s as %s", (value, want) => {
    const form = new FormData();
    form.set("expressiveness", value);
    expect(expressivenessOf(form)).toBe(want);
  });
  it("sends nothing when the form has no choice", () => {
    expect(expressivenessOf(new FormData())).toBeUndefined();
  });
});

describe("regenerateCopy", () => {
  it("offers the speech again when the voice job failed, with no attempt count", () => {
    expect(regenerateCopy({ step: "voice", attempts: 1, limit: 0 })).toEqual({ button: "Buat ulang suara", count: "Suara gagal dibuat" });
  });
  it("counts attempts against the limit for every other step", () => {
    expect(regenerateCopy({ step: "talking", attempts: 2, limit: 3 })).toEqual({ button: "Buat ulang", count: "Percobaan 2 dari 3" });
  });
});
