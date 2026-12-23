import { describe, expect, it } from "vitest";

import { groupWork, workLink, type WorkItem } from "./work-groups";

const lock = (variant: number, campaignId = 1): WorkItem => ({
  kind: "storyboard_draft",
  count: 1,
  brandId: 1,
  brandName: "Katalog",
  campaignId,
  campaignName: `Campaign ${campaignId}`,
  adId: 1,
  variantId: variant,
  variantPosition: variant,
});
const qc = (brandId: number): WorkItem => ({ kind: "take_qc", count: 3, brandId, brandName: `Brand ${brandId}` });
const pack = (kind: WorkItem["kind"], packageId: number, campaignId = 1): WorkItem => ({ ...lock(1, campaignId), kind, packageId, coreMessage: "Pesan", channel: "tiktok", accountHandle: "katalog" });
const stuck = (campaignId: number): WorkItem => ({ ...lock(1, campaignId), kind: "shot_without_pass", count: 2 });

describe("groupWork", () => {
  it("collapses the lock rows of one Campaign into a single group with their total", () => {
    const groups = groupWork([1, 2, 3, 4, 5, 6, 7].map((v) => lock(v)), false);
    expect(groups).toHaveLength(1);
    expect(groups[0]).toMatchObject({ campaignName: "Campaign 1", total: 7 });
    expect(groups[0]?.items).toHaveLength(7);
  });

  it("keeps the items of different Campaigns, and the QC item of each Brand, in groups of their own", () => {
    expect(groupWork([lock(1, 1), lock(1, 2), qc(1), qc(2)], false)).toHaveLength(4);
  });

  it("puts QC first for a QC Reviewer and production work first for everyone else", () => {
    const items = [lock(1, 1), qc(1)];
    expect(groupWork(items, true).map((g) => g.first.kind)).toEqual(["take_qc", "storyboard_draft"]);
    expect(groupWork(items, false).map((g) => g.first.kind)).toEqual(["storyboard_draft", "take_qc"]);
  });

  it("puts an overdue Purge first for an Agency Admin and last for a QC Reviewer", () => {
    const overdue: WorkItem = { ...lock(1, 2), kind: "purge_overdue", videoVersionId: 9, videoVersion: 2 };
    const items = [lock(1, 1), qc(1), overdue];
    expect(groupWork(items, false).map((g) => g.first.kind)).toEqual(["purge_overdue", "storyboard_draft", "take_qc"]);
    expect(groupWork(items, true).map((g) => g.first.kind)).toEqual(["take_qc", "storyboard_draft", "purge_overdue"]);
  });

  it("puts the bigger group first among equals", () => {
    const groups = groupWork([lock(1, 1), lock(1, 2), lock(2, 2)], false);
    expect(groups.map((g) => g.campaignId)).toEqual([2, 1]);
  });

  it("ranks a group by its most urgent item", () => {
    // Campaign 1 has 2 Shots without a PASS Take (bigger, but less urgent); Campaign 2 has one draft to lock.
    expect(groupWork([stuck(1), lock(1, 2)], false).map((g) => g.campaignId)).toEqual([2, 1]);
  });

  it("gives each post with an unknown result a group of its own, after a takedown and before a hold", () => {
    const post = (kind: WorkItem["kind"], intentId: number): WorkItem => ({ ...pack(kind, intentId), intentId });
    const items = [post("publication_hold", 1), post("publication_uncertain", 2), post("publication_uncertain", 3), post("takedown_task", 4)];
    for (const reviewer of [true, false]) expect(groupWork(items, reviewer).map((g) => g.first.intentId)).toEqual([4, 2, 3, 1]);
  });

  it("gives each package to decide a group of its own, and each publishing job one group per Brand", () => {
    const groups = groupWork([pack("package_to_decide", 1), pack("package_to_decide", 2), pack("package_to_schedule", 3, 1), pack("package_to_schedule", 4, 2), pack("takedown_task", 5)], false);
    expect(groups.map((g) => [g.first.kind, g.total])).toEqual([
      ["takedown_task", 1],
      ["package_to_decide", 1],
      ["package_to_decide", 1],
      ["package_to_schedule", 2],
    ]);
  });
});

describe("workLink", () => {
  const link = (...items: WorkItem[]) => workLink(groupWork(items, false)[0]!);
  const variant = "/brands/1/campaigns/1/storyboards/1?variant=1";

  it("opens the exact place of a lone item", () => {
    expect(link({ kind: "campaign_without_storyboard", count: 1, brandId: 1, brandName: "Katalog", campaignId: 1, campaignName: "Campaign 1" })).toBe("/brands/1/campaigns/1");
    expect(link(lock(1))).toBe(variant);
    expect(link({ ...lock(1), kind: "take_to_select", count: 2 })).toBe(`${variant}&tab=take`);
    expect(link(pack("package_to_submit", 7))).toBe(`${variant}&tab=paket`);
    expect(link(pack("revision_requested", 7))).toBe(`${variant}&tab=paket`);
    expect(link(pack("package_to_decide", 7))).toBe("/brands/1/approvals/7");
    expect(link(pack("package_to_schedule", 7))).toBe("/brands/1/publication?jadwalkan=7");
    for (const kind of ["publication_uncertain", "publication_hold", "manual_upload", "takedown_task"] as const) expect(link({ ...pack(kind, 7), intentId: 9 })).toBe("/brands/1/publication#intent-9");
    expect(link(qc(1))).toBe("/qc");
  });

  it("opens that place too when every item of a Campaign is there, else the Campaign; a publishing job opens on its first item", () => {
    expect(link(pack("package_to_submit", 7), pack("package_to_submit", 8))).toBe(`${variant}&tab=paket`);
    expect(link(lock(1), lock(2))).toBe("/brands/1/campaigns/1");
    expect(link(pack("package_to_schedule", 7), pack("package_to_schedule", 8, 2))).toBe("/brands/1/publication?jadwalkan=7");
  });
});
