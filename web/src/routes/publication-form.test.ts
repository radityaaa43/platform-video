import { describe, expect, it } from "vitest";

import { accountHandle, coverMsFrom, coverSeconds, readPackage } from "@/routes/publication-form";

describe("accountHandle", () => {
  it("treats @name and name as one account", () => {
    expect(accountHandle(" @lumbung.oat ")).toBe("lumbung.oat");
    expect(accountHandle("lumbung.oat")).toBe("lumbung.oat");
  });
});

describe("coverMsFrom", () => {
  it("turns seconds into milliseconds, with a comma or a dot", () => {
    expect(coverMsFrom("1.5", 10_000)).toBe(1500);
    expect(coverMsFrom("2,25", 10_000)).toBe(2250);
    expect(coverMsFrom("0", 10_000)).toBe(0);
  });
  it("refuses what is not a number or lies past the end of the video", () => {
    expect(coverMsFrom("", 10_000)).toBeNull();
    expect(coverMsFrom("-1", 10_000)).toBeNull();
    expect(coverMsFrom("abc", 10_000)).toBeNull();
    expect(coverMsFrom("10.001", 10_000)).toBeNull();
    expect(coverMsFrom("10", 10_000)).toBe(10_000);
  });
  it("round-trips through the form field", () => {
    expect(coverMsFrom(coverSeconds(1500), 10_000)).toBe(1500);
  });
});

describe("readPackage", () => {
  const form = (entries: [string, string][]) => {
    const f = new FormData();
    entries.forEach(([k, v]) => f.append(k, v));
    return f;
  };
  it("reads the caption, the cited Approved Claims and the cover", () => {
    expect(readPackage(form([["caption", " Halo "], ["coverSeconds", "1"], ["claimId", "4"], ["claimId", "7"]]), 5000)).toEqual({ caption: "Halo", claimIds: [4, 7], coverMs: 1000 });
  });
  it("names the problem for a cover outside the video or a caption that is too long", () => {
    expect(readPackage(form([["caption", "x"], ["coverSeconds", "9"]]), 5000)).toHaveProperty("error");
    expect(readPackage(form([["caption", "x".repeat(2201)], ["coverSeconds", "1"]]), 5000)).toHaveProperty("error");
  });
});
