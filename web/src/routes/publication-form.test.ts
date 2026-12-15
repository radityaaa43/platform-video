import { describe, expect, it } from "vitest";

import { accountHandle, accountStatus, coverMsFrom, coverSeconds, readPackage } from "@/routes/publication-form";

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

describe("accountStatus", () => {
  const now = new Date("2026-12-15T09:00:00Z");
  const account = { id: 1, channel: "instagram", handle: "lumbung.oat", createdAt: "2026-12-01T00:00:00Z" } as const;

  it("says a connected account is connected through the API, with when its token expires", () => {
    const s = accountStatus({ ...account, mode: "api", tokenExpiresAt: "2027-02-13T09:00:00Z" }, now);
    expect(s.label).toBe("Tersambung, lewat API");
    expect(s.tone).toBe("pass");
    expect(s.note).toMatch(/^Token berlaku sampai .*2027/);
  });

  it("warns, in words, that an expired token needs a new connection", () => {
    const s = accountStatus({ ...account, mode: "api", tokenExpiresAt: "2026-12-01T09:00:00Z" }, now);
    expect(s).toMatchObject({ label: "Tersambung, lewat API", tone: "fail", note: "Token sudah kedaluwarsa. Hubungkan ulang akun ini." });
  });

  it("keeps a manual TikTok account manual until the Direct Post audit passes", () => {
    expect(accountStatus({ ...account, channel: "tiktok", mode: "manual" }, now).label).toBe("Manual sampai audit TikTok lolos");
    expect(accountStatus({ ...account, mode: "manual" }, now).label).toBe("Manual");
  });
});
