import type { components } from "@/api/schema";

export type WorkItem = components["schemas"]["WorkItem"];

/** What one row of "Perlu tindakan" stands for: every item of one Campaign (only then campaignId is set), the items of one QC or publishing kind of one Brand, one package to decide, or one post with an unknown result. */
export type WorkGroup = { key: string; brandId: number; brandName: string; campaignId?: number; campaignName?: string; first: WorkItem; items: WorkItem[]; total: number };

// Most urgent first. A Post to take down, then a package that waits for this Brand Approver, come before anything else. A QC Reviewer clears the
// queue next; everyone else first does what a Purge Deadline or a schedule waits for, then their drafts and Shots.
const publishing: WorkItem["kind"][] = ["publication_uncertain", "publication_hold", "manual_upload", "package_to_schedule"];
const making: WorkItem["kind"][] = ["revision_requested", "package_to_submit", "take_to_select"];
const reviewerOrder: WorkItem["kind"][] = ["takedown_task", "package_to_decide", "take_qc", "final_video_qc", ...publishing, ...making, "shot_without_pass", "storyboard_draft", "campaign_without_storyboard", "notification", "purge_overdue"];
const makerOrder: WorkItem["kind"][] = ["takedown_task", "package_to_decide", "purge_overdue", ...publishing, ...making, "storyboard_draft", "shot_without_pass", "campaign_without_storyboard", "notification", "take_qc", "final_video_qc"];

/** The kinds worked on the Publikasi page of a Brand, whatever the Campaign. */
const onPublication = (i: WorkItem) => i.kind === "takedown_task" || publishing.includes(i.kind);

const byCampaign = (i: WorkItem) => i.campaignId !== undefined && i.kind !== "package_to_decide" && !onPublication(i);

/** Groups the work queue by Campaign (the QC and publishing kinds by Brand, a post with an unknown result alone, as its row names it), most urgent for this role first, bigger groups before smaller ones. */
export function groupWork(items: WorkItem[], qcReviewer: boolean): WorkGroup[] {
  const order = qcReviewer ? reviewerOrder : makerOrder;
  const groups = new Map<string, WorkGroup>();
  for (const i of items) {
    const campaign = byCampaign(i) ? { campaignId: i.campaignId, campaignName: i.campaignName } : {};
    const key = campaign.campaignId ? `campaign-${i.campaignId}` : i.kind === "package_to_decide" ? `package-${i.packageId}` : i.kind === "publication_uncertain" ? `intent-${i.intentId}` : `${i.kind}-${i.brandId}`;
    const g = groups.get(key) ?? { key, brandId: i.brandId, brandName: i.brandName, ...campaign, first: i, items: [], total: 0 };
    g.items.push(i);
    g.total += i.count;
    groups.set(key, g);
  }
  const rank = (g: WorkGroup) => Math.min(...g.items.map((i) => order.indexOf(i.kind)));
  return [...groups.values()].sort((a, b) => rank(a) - rank(b) || b.total - a.total);
}

/** The page, and the place on it, where one item is done. */
export function itemLink(i: Pick<WorkItem, "kind" | "brandId" | "campaignId" | "adId" | "variantId" | "shotId" | "packageId" | "intentId">): string {
  const campaign = `/brands/${i.brandId}/campaigns/${i.campaignId}`;
  const variant = `${campaign}/storyboards/${i.adId}?variant=${i.variantId}`; // the Storyboard route keeps the Variant in ?variant=
  switch (i.kind) {
    case "take_qc":
    case "final_video_qc":
      return "/qc";
    case "campaign_without_storyboard":
      return campaign;
    case "storyboard_draft":
      return variant;
    case "shot_without_pass":
    case "take_to_select":
      return `${variant}&tab=take`;
    case "notification":
      return `${variant}#shot-${i.shotId}`;
    case "purge_overdue":
      return `${variant}&tab=video`;
    case "package_to_submit":
    case "revision_requested":
      return `${variant}&tab=paket`;
    case "package_to_decide":
      return `/brands/${i.brandId}/approvals/${i.packageId}`;
    case "package_to_schedule":
      return `/brands/${i.brandId}/publication?jadwalkan=${i.packageId}`;
    case "publication_uncertain":
    case "publication_hold":
    case "manual_upload":
    case "takedown_task":
      return `/brands/${i.brandId}/publication#intent-${i.intentId}`;
  }
}

/** Where a row leads: the place of its first item, or the Campaign page when its items are done in different places. The items of a publishing kind sit together on the Publikasi page. */
export function workLink(g: WorkGroup): string {
  const link = itemLink(g.first);
  return !g.campaignId || g.items.every((i) => itemLink(i) === link) ? link : `/brands/${g.brandId}/campaigns/${g.campaignId}`;
}
