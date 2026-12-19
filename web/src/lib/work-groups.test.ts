import { describe, expect, it } from "vitest";

import { groupWork, type WorkItem } from "./work-groups";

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
});
