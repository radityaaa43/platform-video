import { describe, expect, it } from "vitest";

import { initialsOf, monogramTiles } from "./monogram";

describe("initialsOf", () => {
  it("takes the first letter of the first two words", () => {
    expect(initialsOf("Kopi Lereng Nusantara")).toBe("KL");
    expect(initialsOf("glow lab")).toBe("GL");
  });

  it("handles one word, extra spaces and emoji", () => {
    expect(initialsOf("  Nusa  ")).toBe("N");
    expect(initialsOf("😀 Lab")).toBe("😀L");
  });

  it("falls back to ? for a blank name", () => {
    expect(initialsOf("   ")).toBe("?");
  });
});

describe("monogramTiles", () => {
  it("gives the same initials different tiles even when their ids collide", () => {
    // ids 1 and 7 both map to tile 1 (7 % 6), and both names are "BK".
    const tiles = monogramTiles([
      { id: 1, name: "Brand Katalog" },
      { id: 7, name: "Brand Kosong" },
    ]);
    expect(tiles.get(1)).not.toBe(tiles.get(7));
  });

  it("gives six Brands with the same initials six different tiles, however their ids fall", () => {
    // ids 1, 7, 13 ... all map to tile 1.
    const ids = [1, 7, 13, 19, 25, 31];
    const tiles = monogramTiles(ids.map((id) => ({ id, name: "Batik Kopi" })));
    expect(new Set(ids.map((id) => tiles.get(id))).size).toBe(6);
  });

  it("keeps the id's own tile when nothing collides", () => {
    const tiles = monogramTiles([
      { id: 1, name: "Brand Katalog" },
      { id: 7, name: "Glow Lab" },
    ]);
    expect(tiles.get(1)).toBe(1);
    expect(tiles.get(7)).toBe(1);
  });
});
