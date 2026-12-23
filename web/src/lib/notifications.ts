import type { components } from "@/api/schema";
import type { NotificationItem } from "@/design-system/components/notification-bell";
import { itemLink } from "@/lib/work-groups";
import { channelLabel } from "@/routes/publication-form";

export type Notification = components["schemas"]["Notification"];

function title(n: Notification): string {
  switch (n.kind) {
    case "generation_limit_reached":
      return `Shot ${n.shotPosition} mencapai batas generasi`;
    case "purge_deadline":
      return n.stage === "overdue" ? `Video Version ${n.videoVersion} melewati batas hapus permanen` : `Video Version ${n.videoVersion} harus dihapus permanen dalam 2 hari`;
    case "take_failed":
      return `Take Shot ${n.shotPosition} gagal QC`;
    case "video_failed":
      return `Video Version ${n.videoVersion} gagal Final Video QC`;
    case "revision_requested":
      return "Paket posting perlu direvisi";
    case "package_to_decide":
      return "Paket posting menunggu keputusan Anda";
    case "package_to_schedule":
      return "Paket posting disetujui, menunggu dijadwalkan";
    case "publication_hold":
      return "Posting ditahan";
    case "manual_upload":
      return "Paket posting siap diunggah ke TikTok";
    case "takedown_task":
      return "Posting harus diturunkan";
  }
}

/** A handoff leads where its work item of the same kind does; the others borrow the link of the work item on the same Shot or Video Version. */
function link(n: Notification): string {
  switch (n.kind) {
    case "generation_limit_reached":
    case "take_failed":
      return itemLink({ ...n, kind: "notification" });
    case "purge_deadline":
    case "video_failed":
      return itemLink({ ...n, kind: "purge_overdue" });
    default:
      return itemLink({ ...n, kind: n.kind });
  }
}

/** One notification as the bell shows it: what happened, where, and the page that holds the item. */
export function notificationItem(n: Notification): NotificationItem {
  const account = n.channel ? `${channelLabel[n.channel]} @${n.accountHandle}, ` : "";
  return { id: n.id, title: title(n), detail: `${account}Variant ${n.variantPosition}, ${n.campaignName}, ${n.brandName}`, createdAt: n.createdAt, to: link(n), read: n.readAt != null };
}
