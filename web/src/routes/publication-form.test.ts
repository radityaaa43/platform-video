import { describe, expect, it } from "vitest";

import { seconds } from "@/lib/format";
import { accountHandle, accountName, accountStatus, autoSkipped, coverMsFrom, invalidSchedule, invalidTime, localWhen, packageEdited, readPackage, readProof, readiness, publicationSummary, readSchedule, readTime, schedulable, showAttempts, splitSuperseded, type BrandAccount, type PublicationIntent, type PublicationPackage } from "@/routes/publication-form";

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
    expect(coverMsFrom(seconds(1500), 10_000)).toBe(1500);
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

describe("packageEdited", () => {
  const saved = { caption: "Halo", claims: [{ id: 4, version: 1, text: "Lembap 24 jam" }], coverMs: 1000, durationMs: 5000 } as PublicationPackage;
  const typed = (caption: string, claimIds: number[], cover: string) => {
    const f = new FormData();
    f.set("caption", caption);
    f.set("coverSeconds", cover);
    claimIds.forEach((id) => f.append("claimId", String(id)));
    return f;
  };
  it("is false for the saved values, however they are typed", () => {
    expect(packageEdited(typed("Halo ", [4], "1,0"), saved)).toBe(false);
  });
  it("is true for another caption, claim or cover, or one that cannot be saved", () => {
    for (const f of [typed("Hai", [4], "1"), typed("Halo", [], "1"), typed("Halo", [7], "1"), typed("Halo", [4], "2"), typed("Halo", [4], "9")]) expect(packageEdited(f, saved)).toBe(true);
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

const form = (o: Record<string, string>) => Object.entries(o).reduce((f, [k, v]) => (f.set(k, v), f), new FormData());
const now = new Date("2026-12-14T09:00:00Z");

describe("readSchedule", () => {
  it("reads a package and a future local time in an Indonesian zone", () => {
    expect(readSchedule(form({ packageId: "7", localTime: "2026-12-14T17:30", timeZone: "Asia/Jakarta" }), now)).toEqual({ packageId: 7, localTime: "2026-12-14T17:30", timeZone: "Asia/Jakarta" });
  });
  it("judges the time in its own zone: 17.00 WIT is already past when it is 09.00 UTC", () => {
    expect(readSchedule(form({ packageId: "7", localTime: "2026-12-14T17:00", timeZone: "Asia/Jayapura" }), now)).toEqual({ error: invalidSchedule });
    expect(readSchedule(form({ packageId: "7", localTime: "2026-12-14T17:00", timeZone: "Asia/Jakarta" }), now)).toMatchObject({ packageId: 7 });
  });
  it("refuses a past time, a missing package, a bad time and an unknown zone", () => {
    for (const o of [
      { packageId: "7", localTime: "2026-12-14T08:00", timeZone: "Asia/Jakarta" },
      { packageId: "", localTime: "2026-12-20T08:00", timeZone: "Asia/Jakarta" },
      { packageId: "7", localTime: "besok", timeZone: "Asia/Jakarta" },
      { packageId: "7", localTime: "2026-12-20T08:00", timeZone: "Europe/Paris" },
    ])
      expect(readSchedule(form(o), now)).toEqual({ error: invalidSchedule });
  });
});

describe("readTime", () => {
  it("reads the new time of a schedule that moves, and asks for a time only when it is refused", () => {
    expect(readTime(form({ localTime: "2026-12-14T17:30", timeZone: "Asia/Jakarta" }), now)).toEqual({ localTime: "2026-12-14T17:30", timeZone: "Asia/Jakarta" });
    expect(readTime(form({ localTime: "2026-12-14T15:59", timeZone: "Asia/Jakarta" }), now)).toEqual({ error: invalidTime });
  });
});

describe("accountName", () => {
  it("tells two accounts with the same handle apart by their channel", () => {
    expect(accountName({ account: { channel: "tiktok", handle: "lumbung.oat" } })).toBe("TikTok @lumbung.oat");
  });
});

describe("schedulable", () => {
  const pkg = (id: number, over: Partial<PublicationPackage> & { state?: string } = {}) =>
    ({ id, version: 1, status: "submitted", account: { id: 1, channel: "instagram", handle: "a", mode: "api" }, approval: { state: over.state ?? "approved" }, ...over }) as unknown as PublicationPackage;
  const intent = (packageId: number, status: PublicationIntent["status"]) => ({ packageId, version: 1, status }) as PublicationIntent;

  it("offers an approved package on a connected Instagram account", () => {
    expect(schedulable([pkg(1), pkg(2, { state: "not_required" })], []).map((p) => p.id)).toEqual([1, 2]);
  });
  it("leaves out drafts, pending approval and a manual Instagram account", () => {
    const manual = pkg(4, { account: { id: 2, channel: "instagram", handle: "b", mode: "manual" } });
    expect(schedulable([pkg(1, { status: "draft" }), pkg(2, { state: "pending" }), pkg(3, { state: "revision_requested" }), manual], [])).toEqual([]);
  });
  it("offers an approved package on a manual TikTok account, until its intent is upload-ready or proven", () => {
    const tiktok = pkg(5, { account: { id: 3, channel: "tiktok", handle: "c", mode: "manual" } });
    expect(schedulable([tiktok], []).map((p) => p.id)).toEqual([5]);
    expect(schedulable([tiktok], [intent(5, "upload_ready")])).toEqual([]);
  });
  it("leaves out a package version with a live intent but not one that was held, failed or cancelled", () => {
    expect(schedulable([pkg(1), pkg(2), pkg(3), pkg(4), pkg(5)], [intent(1, "scheduled"), intent(2, "uncertain"), intent(3, "held"), intent(4, "failed"), intent(5, "cancelled")]).map((p) => p.id)).toEqual([3, 4, 5]);
  });
});

describe("readProof", () => {
  const now = new Date("2026-12-14T10:00:00Z");
  const form = (postLink: string, postedAt: string) => {
    const f = new FormData();
    f.append("postLink", postLink);
    f.append("postedAt", postedAt);
    return f;
  };
  it("reads a TikTok link and the time as an instant", () => {
    expect(readProof(form(" https://www.tiktok.com/@a/video/1 ", "2026-12-14T15:45"), new Date("2026-12-15T00:00:00Z"))).toEqual({
      postLink: "https://www.tiktok.com/@a/video/1",
      postedAt: new Date("2026-12-14T15:45").toISOString(),
    });
    expect(readProof(form("https://vm.tiktok.com/abc", "2026-12-14T10:00:00Z"), now)).toHaveProperty("postLink");
  });
  it("refuses another site, a plain http link, a look-alike host, no time and a time in the future", () => {
    const cases: [string, string][] = [["https://example.com/a", "2026-12-14T09:00:00Z"], ["http://www.tiktok.com/a", "2026-12-14T09:00:00Z"], ["https://nottiktok.com/a", "2026-12-14T09:00:00Z"], ["tiktok.com", "2026-12-14T09:00:00Z"], ["https://www.tiktok.com/a", ""], ["https://www.tiktok.com/a", "2026-12-14T11:00:00Z"]];
    for (const [link, at] of cases) {
      expect(readProof(form(link, at), now), `${link} ${at}`).toHaveProperty("error");
    }
  });
});

describe("localWhen", () => {
  it("shows the wall-clock time the Publisher chose with its zone", () => {
    expect(localWhen({ localTime: "2026-12-15T10:00", timeZone: "Asia/Jakarta", scheduledAt: "2026-12-15T03:00:00Z" })).toMatch(/15 Des 2026.*10[.:]00 WIB/);
  });
  it("shows an automatic intent, stored in UTC, in WIB like a manual one", () => {
    expect(localWhen({ localTime: "2026-12-15T03:00", timeZone: "UTC", scheduledAt: "2026-12-15T03:00:00Z" })).toMatch(/15 Des 2026.*10[.:]00 WIB/);
  });
});

describe("showAttempts", () => {
  const at = (outcome?: string) => ({ number: 1, operationId: "op", startedAt: "2026-12-15T03:00:00Z", outcome });
  const intent = (channel: "instagram" | "tiktok", attempts: ReturnType<typeof at>[]) => ({ account: { channel }, attempts }) as unknown as PublicationIntent;

  it("stays quiet for one accepted send, and for a send still in flight", () => {
    expect(showAttempts(intent("instagram", [at("accepted")]))).toBe(false);
    expect(showAttempts(intent("instagram", [at()]))).toBe(false);
    expect(showAttempts(intent("instagram", []))).toBe(false);
  });
  it("speaks when there was more than one attempt or an API send that failed", () => {
    expect(showAttempts(intent("instagram", [at("unknown"), at("accepted")]))).toBe(true);
    expect(showAttempts(intent("instagram", [at("refused")]))).toBe(true);
    expect(showAttempts(intent("instagram", [at("unknown")]))).toBe(true);
  });
  it("never shows on a TikTok row, which is handed over by hand", () => {
    expect(showAttempts(intent("tiktok", [at("accepted")]))).toBe(false);
    expect(showAttempts(intent("tiktok", [at("refused"), at("accepted")]))).toBe(false);
  });
});

describe("autoSkipped", () => {
  const now = new Date("2026-12-15T09:00:00Z");
  const account = (id: number, over: Partial<BrandAccount>) => ({ id, channel: "instagram", handle: `a${id}`, mode: "manual", createdAt: "2026-12-01T00:00:00Z", ...over }) as BrandAccount;
  const pkg = (id: number, accountId: number, over: Partial<PublicationPackage> & { state?: string } = {}) =>
    ({ id, version: 1, status: "submitted", account: { id: accountId, channel: "instagram", handle: `a${accountId}`, mode: "manual" }, approval: { state: over.state ?? "approved" }, ...over }) as unknown as PublicationPackage;
  const intent = (packageId: number) => ({ packageId, version: 1, status: "held" }) as PublicationIntent;

  it("lists an approved package on a manual Instagram account, with what to do", () => {
    const [s] = autoSkipped([pkg(1, 1)], [], [account(1, {})], now);
    expect(s!.pack.id).toBe(1);
    expect(s!.todo).toMatch(/Hubungkan/);
  });
  it("lists a package on a connected account whose token has expired", () => {
    const expired = account(2, { mode: "api", tokenExpiresAt: "2026-12-01T00:00:00Z" });
    expect(autoSkipped([pkg(1, 2)], [], [expired], now)).toHaveLength(1);
  });
  it("leaves out what Auto Publication can send or a Publisher already handles", () => {
    const live = account(2, { mode: "api", tokenExpiresAt: "2027-02-01T00:00:00Z" });
    const tiktok = account(3, { channel: "tiktok" });
    expect(autoSkipped([pkg(1, 2), pkg(2, 3), pkg(3, 1, { status: "draft" }), pkg(4, 1, { state: "pending" }), pkg(5, 1)], [intent(5)], [account(1, {}), live, tiktok], now)).toEqual([]);
  });
});

describe("splitSuperseded", () => {
  const pkg = (id: number, variantId: number, videoVersionNumber: number) => ({ id, videoVersionNumber, variant: { id: variantId } }) as unknown as PublicationPackage;

  it("keeps each Variant's newest Video Version current and sets the older ones apart", () => {
    const { current, previous } = splitSuperseded([pkg(1, 1, 1), pkg(2, 1, 2), pkg(3, 1, 2), pkg(4, 2, 1)]);
    expect(current.map((p) => p.id)).toEqual([2, 3, 4]);
    expect(previous.map((p) => p.id)).toEqual([1]);
  });
});

describe("readiness", () => {
  const acc = (id: number, channel: "instagram" | "tiktok", mode: "api" | "manual", tokenExpiresAt?: string) => ({ id, channel, handle: `a${id}`, mode, tokenExpiresAt }) as unknown as BrandAccount;
  const at = new Date("2026-12-14T09:00:00Z");

  it("says per channel whether it sends through the API or waits for a manual upload", () => {
    expect(readiness([acc(1, "instagram", "api", "2027-01-01T00:00:00Z"), acc(2, "tiktok", "manual")], at)).toBe("Instagram API tersambung, TikTok manual");
  });
  it("says so when only some accounts of a channel are connected, or a token has expired", () => {
    expect(readiness([acc(1, "instagram", "api"), acc(2, "instagram", "manual")], at)).toBe("Instagram sebagian API tersambung");
    expect(readiness([acc(1, "instagram", "api", "2026-12-01T00:00:00Z")], at)).toBe("Instagram perlu dihubungkan ulang");
  });
});

describe("publicationSummary", () => {
  const acc = (id: number, channel: "instagram" | "tiktok", mode: "api" | "manual", tokenExpiresAt?: string) => ({ id, channel, handle: `a${id}`, mode, tokenExpiresAt }) as unknown as BrandAccount;
  const at = new Date("2026-12-14T09:00:00Z");
  const live = acc(1, "instagram", "api", "2027-01-01T00:00:00Z");
  const tiktok = acc(2, "tiktok", "manual");

  it("says where a video that passes goes: sent at once to Instagram, TikTok waits for a manual upload", () => {
    expect(publicationSummary([live, tiktok], { autoPublication: true, approvalAndQcRequired: true }, at)).toBe("Video yang lulus QC dan disetujui langsung dikirim ke Instagram; TikTok menunggu unggah manual.");
  });
  it("leaves the sending to a Publisher while Auto Publication is off, and names Automated QC when no human QC is required", () => {
    expect(publicationSummary([live], { autoPublication: false, approvalAndQcRequired: true }, at)).toBe("Publisher menjadwalkan pengiriman ke Instagram.");
    expect(publicationSummary([live], { autoPublication: true, approvalAndQcRequired: false }, at)).toBe("Video yang lulus Automated QC langsung dikirim ke Instagram.");
  });
  it("asks for a reconnect on an expired token, a manual upload on an unconnected account, and an account when there is none", () => {
    expect(publicationSummary([acc(1, "instagram", "api", "2026-12-01T00:00:00Z")], { autoPublication: true, approvalAndQcRequired: true }, at)).toBe("Instagram perlu dihubungkan ulang.");
    expect(publicationSummary([acc(1, "instagram", "manual")], { autoPublication: true, approvalAndQcRequired: true }, at)).toBe("Instagram menunggu unggah manual.");
    expect(publicationSummary([], { autoPublication: true, approvalAndQcRequired: true }, at)).toBe("Belum ada akun media sosial, jadi video yang lulus belum punya tujuan publikasi.");
  });
});
