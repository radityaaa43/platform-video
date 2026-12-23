import { describe, expect, it } from "vitest";

import { byVideo, chosen, commentTooLong, maxComment, readDecision, revisionNeedsComment, videoOutcome } from "@/routes/approval-form";
import type { PublicationPackage } from "@/routes/publication-form";

const form = (decision: string, comment = "") => {
  const f = new FormData();
  f.set("decision", decision);
  f.set("comment", comment);
  return f;
};

describe("readDecision", () => {
  it("approves with or without a comment, trimming it", () => {
    expect(readDecision(form("approved"))).toEqual({ decision: "approved", comment: "" });
    expect(readDecision(form("approved", "  Sudah sesuai  "))).toEqual({ decision: "approved", comment: "Sudah sesuai" });
  });

  it("refuses a Revision Request without a comment, in Indonesian", () => {
    expect(readDecision(form("revision_requested"))).toEqual({ error: revisionNeedsComment });
    expect(readDecision(form("revision_requested", "   "))).toEqual({ error: revisionNeedsComment });
    expect(revisionNeedsComment).toBe("Isi komentar agar Editor tahu apa yang perlu diperbaiki.");
    expect(readDecision(form("revision_requested", "Ganti klaim"))).toEqual({ decision: "revision_requested", comment: "Ganti klaim" });
  });

  it("refuses a comment past the limit and an unknown decision", () => {
    expect(readDecision(form("approved", "a".repeat(maxComment + 1)))).toEqual({ error: commentTooLong });
    expect(readDecision(form("approved", "a".repeat(maxComment)))).toMatchObject({ decision: "approved" });
    expect(readDecision(form("maybe"))).toHaveProperty("error");
  });
});

const pack = (id: number, channel: "instagram" | "tiktok", state?: "pending" | "approved", videoVersionId = 1) =>
  ({ id, videoVersionId, account: { id, channel, handle: "lumbung.oat", mode: "manual" }, approval: state && { state } }) as PublicationPackage;

describe("videoOutcome", () => {
  it("names the accounts it was recorded for, and each refused one with its reason", () => {
    const got = videoOutcome("approved", [
      { outcome: "recorded", package: pack(1, "instagram") },
      { outcome: "refused", error: "package_changed", package: pack(2, "tiktok") },
    ]);
    expect(got).toEqual({
      ok: true,
      message: "Persetujuan Anda untuk Instagram @lumbung.oat tercatat.",
      refused: ["TikTok @lumbung.oat: Paket posting ini berubah setelah Anda membukanya, jadi tidak ikut dicatat. Periksa isinya yang terbaru, lalu ulangi."],
    });
  });

  it("names the accounts in the order the page shows them, not the order of the answer", () => {
    expect(videoOutcome("approved", [{ outcome: "recorded", package: pack(1, "tiktok") }, { outcome: "recorded", package: pack(2, "instagram") }])).toMatchObject({
      message: "Persetujuan Anda untuk Instagram @lumbung.oat dan TikTok @lumbung.oat tercatat.",
    });
  });

  it("counts what was on record already as recorded, and claims nothing when every account is refused", () => {
    expect(videoOutcome("submitted", [{ outcome: "already_recorded", package: pack(1, "instagram") }])).toMatchObject({ message: "Paket posting untuk Instagram @lumbung.oat diajukan.", refused: [] });
    expect(videoOutcome("revision_requested", [{ outcome: "refused", error: "already_decided", package: pack(1, "instagram") }])).toMatchObject({ message: undefined });
  });
});

describe("chosen", () => {
  const ids = (list: PublicationPackage[]) => list.map((p) => p.id);
  it("takes every waiting account until one is excluded, and an approved one only when picked", () => {
    const all = [pack(1, "instagram", "pending"), pack(2, "tiktok", "pending"), pack(3, "tiktok", "approved")];
    expect(ids(chosen(all, {}))).toEqual([1, 2]);
    expect(ids(chosen(all, { 1: false, 3: true }))).toEqual([2, 3]);
  });
  it("takes the only account, unless the person excluded it before", () => {
    expect(ids(chosen([pack(3, "tiktok", "approved")], {}))).toEqual([3]);
    expect(ids(chosen([pack(2, "tiktok", "pending")], { 2: false }))).toEqual([]);
  });
});

describe("byVideo", () => {
  it("puts the accounts of one video together, in the order the videos come", () => {
    const list = [pack(4, "tiktok", "pending", 2), pack(2, "tiktok", "pending", 1), pack(3, "instagram", "pending", 2)];
    expect(byVideo(list).map((v) => v.map((p) => p.id))).toEqual([[4, 3], [2]]);
  });
});
