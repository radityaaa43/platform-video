import type { components } from "@/api/schema";
import type { Tone } from "@/design-system/components/status-badge";

export type PublicationStatus = components["schemas"]["PublicationStatus"];

/** The one name and tone of each status a package can have, from draft to live. Every page that shows a package or a Variant's packages reads it from here. */
export const publicationStatus: Record<PublicationStatus, { label: string; tone: Tone }> = {
  draft: { label: "Draf", tone: "waiting" },
  waiting_for_approval: { label: "Menunggu persetujuan", tone: "waiting" },
  revision_requested: { label: "Perlu revisi", tone: "fail" },
  approved: { label: "Disetujui", tone: "pass" },
  scheduled: { label: "Terjadwal", tone: "info" },
  upload_ready: { label: "Siap diunggah manual", tone: "waiting" },
  sending: { label: "Sedang dikirim", tone: "info" },
  uncertain: { label: "Belum pasti", tone: "waiting" },
  failed: { label: "Gagal dikirim", tone: "fail" },
  on_hold: { label: "Posting ditahan", tone: "waiting" },
  live: { label: "Tayang", tone: "pass" },
  cancelled: { label: "Dibatalkan", tone: "neutral" }, // a schedule only: its package is approved again
};
