import { describe, expect, it } from "vitest";

import { notificationItem, type Notification } from "@/lib/notifications";

const base = { id: 1, brandId: 2, brandName: "Kopi Pagi", campaignId: 3, campaignName: "Serum", adId: 4, variantId: 5, variantPosition: 1, createdAt: "2026-12-23T03:00:00Z" };
const shot = { versionId: 6, shotId: 7, shotPosition: 2 };
const pack = { packageId: 8, channel: "tiktok", accountHandle: "kopipagi" } as const;
const variant = "/brands/2/campaigns/3/storyboards/4?variant=5";

describe("notificationItem", () => {
  it.each<[Partial<Notification> & Pick<Notification, "kind">, string, string]>([
    [{ kind: "generation_limit_reached", ...shot, step: "action" }, "Shot 2 mencapai batas generasi", `${variant}#shot-7`],
    [{ kind: "purge_deadline", videoVersion: 3, stage: "overdue" }, "Video Version 3 melewati batas hapus permanen", `${variant}&tab=video`],
    [{ kind: "purge_deadline", videoVersion: 3, stage: "day_5" }, "Video Version 3 harus dihapus permanen dalam 2 hari", `${variant}&tab=video`],
    [{ kind: "take_failed", ...shot }, "Take Shot 2 gagal QC", `${variant}#shot-7`],
    [{ kind: "video_failed", videoVersion: 3 }, "Video Version 3 gagal Final Video QC", `${variant}&tab=video`],
    [{ kind: "revision_requested", ...pack }, "Paket posting perlu direvisi", `${variant}&tab=paket`],
    [{ kind: "package_to_decide", ...pack }, "Paket posting menunggu keputusan Anda", "/brands/2/approvals/8"],
    [{ kind: "package_to_schedule", ...pack }, "Paket posting disetujui, menunggu dijadwalkan", "/brands/2/publication?jadwalkan=8"],
    [{ kind: "publication_hold", ...pack, intentId: 9 }, "Posting ditahan", "/brands/2/publication#intent-9"],
    [{ kind: "manual_upload", ...pack, intentId: 9 }, "Paket posting siap diunggah ke TikTok", "/brands/2/publication#intent-9"],
    [{ kind: "takedown_task", ...pack, intentId: 9 }, "Posting harus diturunkan", "/brands/2/publication#intent-9"],
  ])("words %o and links it to the item", (n, title, to) => {
    expect(notificationItem({ ...base, ...n })).toMatchObject({ title, to, read: false });
  });

  it("names the account of a package, and only then", () => {
    expect(notificationItem({ ...base, kind: "publication_hold", ...pack, intentId: 9 }).detail).toBe("TikTok @kopipagi, Variant 1, Serum, Kopi Pagi");
    expect(notificationItem({ ...base, kind: "take_failed", ...shot }).detail).toBe("Variant 1, Serum, Kopi Pagi");
  });
});
