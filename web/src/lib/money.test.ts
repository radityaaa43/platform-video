import { describe, expect, it } from "vitest";

import { money } from "@/lib/money";

describe("money", () => {
  it("shows two decimals", () => {
    expect(money(1_742_600).replace(/\s/g, " ")).toBe("US$1,74");
    expect(money(0)).toBe("US$0,00");
  });
  it("shows an amount under a cent as '< US$0,01', not as zero", () => {
    expect(money(1_400).replace(/\s/g, " ")).toBe("< US$0,01");
    expect(money(9_999).replace(/\s/g, " ")).toBe("< US$0,01");
    expect(money(10_000).replace(/\s/g, " ")).toBe("US$0,01");
  });
});
