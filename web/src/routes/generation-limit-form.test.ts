import { describe, expect, it } from "vitest";

import { expressivenessOf, extendLimit } from "./generation-limit-form";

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
