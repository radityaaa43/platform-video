import { describe, expect, it } from "vitest";

import { initialsOf } from "./monogram";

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
