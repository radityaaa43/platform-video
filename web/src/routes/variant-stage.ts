// Where a Variant stands on its journey (Shot, Produksi, Take, Video, Paket), the tab to open and the one next step,
// read from what the page already loaded. Roles that may not see production get no strip, only the next step.
import type { components } from "@/api/schema";
import type { GateGap } from "@/routes/storyboard-form";

type Production = components["schemas"]["StoryboardProduction"];
type Video = components["schemas"]["StoryboardVideo"];

export type StageKey = "shot" | "produksi" | "take" | "video" | "paket";
export type StageState = "done" | "current" | "upcoming";
export type Stage = { key: StageKey; label: string; state: StageState };
/** `lock` is the lock panel on the Shot tab; `publication` is the Brand's Publikasi page. */
export type NextStep = { title: string; detail: string; action?: { label: string; target: StageKey | "lock" | "publication" } };

const order: { key: StageKey; label: string }[] = [
  { key: "shot", label: "Shot" },
  { key: "produksi", label: "Produksi" },
  { key: "take", label: "Take" },
  { key: "video", label: "Video" },
  { key: "paket", label: "Paket" },
];

type Input = {
  locked: boolean;
  /** False for a Brand Approver or Client Viewer, who see no production and so get no strip. */
  staff: boolean;
  canManage: boolean;
  canManagePackages: boolean;
  /** Unmet lock conditions of a draft (see lockConditions); leave it out when the role may not lock. */
  unmet?: number;
  shots: { id: number }[];
  production?: Pick<Production, "takes" | "pending" | "shots">;
  video?: Pick<Video, "versions" | "assembling" | "failure">;
  packages: { status: "draft" | "submitted" }[];
};

export function variantStage(i: Input): { stages: Stage[] | null; open: StageKey; next: NextStep } {
  if (!i.locked) {
    const unmet = i.unmet ?? 0;
    const next: NextStep = !i.canManage
      ? { title: "Menunggu Editor mengunci", detail: "Versi ini masih draf. Produksi dimulai setelah Editor mengunci." }
      : unmet > 0
        ? { title: `Selesaikan ${unmet} syarat penguncian`, detail: "Lengkapi Shot sampai semua syarat terpenuhi, lalu kunci versinya.", action: { label: "Lihat syarat", target: "lock" } }
        : { title: "Kunci Storyboard Version", detail: "Semua syarat terpenuhi. Produksi berjalan otomatis setelah dikunci.", action: { label: "Kunci versi", target: "lock" } };
    return { stages: i.staff ? stagesAt(0) : null, open: "shot", next };
  }
  const { production, video } = i;
  if (!production) return { stages: null, open: "shot", next: { title: "Versi terkunci", detail: "Produksi dan video diurus oleh tim Agency." } };

  const videoTakes = production.takes.filter((t) => t.kind === "video");
  const produced = !production.pending && i.shots.every((s) => videoTakes.some((t) => t.shotId === s.id));
  const unselected = i.shots.filter((s) => !videoTakes.some((t) => t.shotId === s.id && t.selected));
  const packageable = video?.versions.some((v) => v.packageable) ?? false;
  const drafts = i.packages.filter((p) => p.status === "draft").length;
  const done = [true, produced, produced && unselected.length === 0, packageable, packageable && i.packages.length > 0 && drafts === 0];
  const current = done.indexOf(false);
  const open = order[current === -1 ? 4 : current]!.key;
  const stages = stagesAt(current === -1 ? 5 : current);

  const manage = (action: NextStep["action"], allowed = i.canManage) => (allowed ? { action } : {});
  let next: NextStep;
  switch (open) {
    case "produksi":
      next = production.pending
        ? { title: "Produksi sedang berjalan", detail: "Render Job berjalan otomatis. Halaman ini diperbarui sendiri." }
        : { title: "Produksi perlu perhatian", detail: "Ada Shot yang belum punya Take. Buat ulang Shot itu atau naikkan batas percobaannya di tab Produksi.", ...manage({ label: "Buka Produksi", target: "produksi" }) };
      break;
    case "take":
      next = unselected.some((s) => videoTakes.some((t) => t.shotId === s.id && t.qc === "PASS"))
        ? { title: `Pilih Selected Take untuk ${unselected.length} Shot`, detail: "Hanya Take dengan QC lulus yang bisa dipilih.", ...manage({ label: "Pilih Take", target: "take" }) }
        : { title: "Take menunggu QC", detail: "Setiap Take dinilai QC Reviewer atau Automated QC lebih dulu." };
      break;
    case "video":
      next = video?.failure
        ? { title: "Perakitan video gagal", detail: "Lihat penyebabnya di tab Video.", action: { label: "Lihat Video", target: "video" } }
        : video?.versions.length
          ? { title: "Menunggu Final Video QC", detail: "Video Version perlu lulus Final Video QC sebelum dikemas.", action: { label: "Lihat Video", target: "video" } }
          : { title: "Video sedang dirakit", detail: "Perakitan berjalan otomatis setelah setiap Shot punya Selected Take." };
      break;
    default:
      next =
        i.packages.length === 0
          ? { title: "Belum ada Publication Package", detail: "Package dibuat per akun media sosial setelah video lulus Final Video QC. Sambungkan akun di Publikasi.", action: { label: "Buka Publikasi", target: "publication" } }
          : drafts > 0
            ? { title: `Ajukan ${drafts} Publication Package`, detail: "Periksa caption dan AI Disclosure, lalu ajukan.", ...manage({ label: "Buka Paket", target: "paket" }, i.canManagePackages) }
            : { title: "Semua Package sudah diajukan", detail: "Pantau persetujuan dan jadwal di Publikasi.", action: { label: "Buka Publikasi", target: "publication" } };
  }
  return { stages, open, next };
}

/** Stages before `current` are done, that one is the current stage, the rest are still ahead. */
function stagesAt(current: number): Stage[] {
  return order.map((s, n) => ({ ...s, state: n < current ? "done" : n === current ? "current" : "upcoming" }));
}

export const lockChecks = [
  { check: "timeline", label: "Total durasi sama dengan target" },
  { check: "shot_purpose", label: "Setiap Shot punya aksi atau dialog" },
  { check: "shot_assets", label: "Setiap Shot punya aset SKU" },
  { check: "voice", label: "Voice Version punya ElevenLabs voice ID" },
  { check: "claim", label: "Approved Claim yang dikutip masih berlaku" },
  { check: "hook", label: "Hook berbeda dari Variant lain" },
  { check: "cta", label: "CTA berbeda dari Variant lain" },
] as const;

/** The seven lock conditions with the server's unmet findings under each. A condition without a finding is done. */
export function lockConditions(gaps: GateGap[]) {
  return lockChecks.map((c) => {
    const found = gaps.filter((g) => g.check === c.check);
    return { ...c, done: found.length === 0, gaps: found };
  });
}
