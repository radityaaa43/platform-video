import { describe, expect, it } from "vitest";

import { saveIdentity } from "./character-identity-form";

const path = { brandId: 1, characterId: 2, version: 1 };

function form(subject: string, pronouns: string, physicalDescription: string) {
  const f = new FormData();
  f.set("subject", subject);
  f.set("pronouns", pronouns);
  f.set("physicalDescription", physicalDescription);
  return f;
}

// The limits are checked before the API call, so a mistake never leaves the browser (the server checks again).
describe("saveIdentity", () => {
  it("refuses a subject over 100 characters, on the subject field", async () => {
    expect(await saveIdentity(path, form("a".repeat(101), "she_her", ""))).toEqual({ error: "Subjek paling banyak 100 karakter.", field: "subject" });
  });

  it("refuses a physical description over 4000 characters, on its field", async () => {
    expect(await saveIdentity(path, form("woman", "she_her", "é".repeat(4001)))).toEqual({
      error: "Deskripsi fisik paling banyak 4000 karakter.",
      field: "physicalDescription",
    });
  });

  it("refuses pronouns outside the three sets", async () => {
    expect(await saveIdentity(path, form("woman", "it_its", ""))).toEqual({ error: "Pilih kata ganti.", field: "pronouns" });
  });
});
