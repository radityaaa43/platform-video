import { describe, expect, it } from "vitest";

import { extendLimit } from "./generation-limit-form";

// The range is checked before the API call, so a mistake never leaves the browser (the server checks again).
describe("extendLimit", () => {
  it.each([0, 11, 1.5, Number.NaN])("asks for 1 to 10 extra attempts, not %s", async (attempts) => {
    expect(await extendLimit(1, 2, "action", attempts)).toEqual({ error: "Isi jumlah percobaan tambahan antara 1 dan 10." });
  });
});
