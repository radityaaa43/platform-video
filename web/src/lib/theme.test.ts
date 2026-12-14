import { describe, expect, it } from "vitest";

import { nextTheme, resolveTheme } from "./theme";

describe("resolveTheme", () => {
  it("is dark when the system has no light preference", () => {
    expect(resolveTheme(null, false)).toBe("dark");
  });

  it("follows a system that asks for light", () => {
    expect(resolveTheme(null, true)).toBe("light");
  });

  it("lets the saved choice beat the system", () => {
    expect(resolveTheme("dark", true)).toBe("dark");
    expect(resolveTheme("light", false)).toBe("light");
  });

  it("ignores a saved value it does not know", () => {
    expect(resolveTheme("sepia", true)).toBe("light");
    expect(resolveTheme("", false)).toBe("dark");
  });
});

describe("nextTheme", () => {
  it("flips between the two themes", () => {
    expect(nextTheme("dark")).toBe("light");
    expect(nextTheme("light")).toBe("dark");
  });
});
