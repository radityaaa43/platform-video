import { describe, expect, it } from "vitest";

import { generateStudies } from "./character-study-form";

const path = { brandId: 1, characterId: 2, version: 1 };

function form(source: string, count: string) {
  const f = new FormData();
  f.set("source", source);
  f.set("count", count);
  return f;
}

// The choices are checked before the API call, so a mistake never leaves the browser (the server checks again).
describe("generateStudies", () => {
  it("refuses a count outside 1 to 4, on the count field", async () => {
    for (const count of ["0", "5", "2.5", ""]) {
      expect(await generateStudies(path, form("description", count))).toEqual({ error: "Pilih jumlah Study, 1 sampai 4.", field: "count" });
    }
  });

  it("refuses an unknown source, on the source field", async () => {
    expect(await generateStudies(path, form("selfie", "1"))).toEqual({ error: "Pilih sumber Study.", field: "source" });
  });
});
