import type { components } from "@/api/schema";

export type WorkItem = components["schemas"]["WorkItem"];

/** What one row of "Perlu tindakan" stands for: every item of one Campaign, or the QC item of one Brand. */
export type WorkGroup = { key: string; brandId: number; brandName: string; campaignId?: number; campaignName?: string; first: WorkItem; items: WorkItem[]; total: number };

// Most urgent first. A QC Reviewer clears the queue before anything else; everyone else works their drafts and Shots first, after an overdue Purge (a Purge Deadline has passed).
const reviewerOrder: WorkItem["kind"][] = ["take_qc", "final_video_qc", "shot_without_pass", "storyboard_draft", "notification", "purge_overdue"];
const makerOrder: WorkItem["kind"][] = ["purge_overdue", "storyboard_draft", "shot_without_pass", "notification", "take_qc", "final_video_qc"];

/** Groups the work queue by Campaign (the two QC kinds by Brand), most urgent for this role first, bigger groups before smaller ones. */
export function groupWork(items: WorkItem[], qcReviewer: boolean): WorkGroup[] {
  const order = qcReviewer ? reviewerOrder : makerOrder;
  const groups = new Map<string, WorkGroup>();
  for (const i of items) {
    const key = i.campaignId ? `campaign-${i.campaignId}` : `${i.kind}-${i.brandId}`;
    const g = groups.get(key) ?? { key, brandId: i.brandId, brandName: i.brandName, campaignId: i.campaignId, campaignName: i.campaignName, first: i, items: [], total: 0 };
    g.items.push(i);
    g.total += i.count;
    groups.set(key, g);
  }
  const rank = (g: WorkGroup) => Math.min(...g.items.map((i) => order.indexOf(i.kind)));
  return [...groups.values()].sort((a, b) => rank(a) - rank(b) || b.total - a.total);
}
