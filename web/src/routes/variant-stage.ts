// Where a Variant stands on its journey (Shot, Produksi, Take, Video, Paket posting), the tab to open and the one next step,
// read from what the page already loaded. Roles that may not see production get no strip, only the next step.
import type { components } from "@/api/schema";
import { finalAspects } from "@/routes/final-qc-form";
import { retryIsSafe } from "@/routes/publication-form";
import { failReasons } from "@/routes/qc-form";
import type { GateGap } from "@/routes/storyboard-form";

type Production = components["schemas"]["StoryboardProduction"];
type Video = components["schemas"]["StoryboardVideo"];
type Take = components["schemas"]["ProductionTake"];
type Approval = components["schemas"]["PackageApproval"];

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
  { key: "paket", label: "Paket posting" },
];

type Input = {
  locked: boolean;
  /** False for a Brand Approver or Client Viewer, who see no production and so get no strip. */
  staff: boolean;
  canManage: boolean;
  canManagePackages: boolean;
  /** Unmet lock conditions of a draft (see lockConditions); leave it out when the role may not lock. */
  unmet?: number;
  shots: { id: number; position: number }[];
  production?: Pick<Production, "renderJobs" | "takes" | "pending" | "shots">;
  video?: Pick<Video, "versions" | "assembling" | "pending" | "failure" | "awaitingSpeech">;
  packages: PackageView[];
};

/** A Publication Package as the next step reads it: its approval, and the one status the server derives for it. */
export type PackageView = {
  status: "draft" | "submitted";
  approval?: { state: Approval["state"]; decisions: Pick<Approval["decisions"][number], "decision" | "comment">[] };
  publicationStatus: components["schemas"]["PublicationStatus"];
};

/** The Takes QC decides a Shot's progress on: its video Takes once it has any, its keyframes before that. */
function judgedTakes(takes: Take[], shotId: number) {
  const own = takes.filter((t) => t.shotId === shotId);
  const videos = own.filter((t) => t.kind === "video");
  return videos.length ? videos : own.filter((t) => t.kind === "image");
}

/** Where a Shot stands in Take QC. It failed only when nothing passed and nothing still waits. */
export function shotQC(takes: Take[], shotId: number): "none" | "waiting" | "passed" | "failed" {
  const judged = judgedTakes(takes, shotId);
  if (judged.length === 0) return "none";
  if (judged.some((t) => t.qc === "PASS")) return "passed";
  return judged.some((t) => !t.qc) ? "waiting" : "failed";
}

/** Whether an attempt of the Shot is still running, so another would race it. */
export const inFlight = (jobs: Production["renderJobs"], shotId: number) => jobs.some((j) => j.shotId === shotId && !["succeeded", "failed", "cancelled"].includes(j.status));

const sentence = (s: string) => (/[.!?]$/.test(s) ? s : `${s}.`);

/** The step after a package is submitted, the one that needs a person most first. A mix of packages shows the first that applies. */
const packageSteps = [
  { state: "revision_requested", title: "Perlu revisi", detail: "" }, // the detail is the Brand Approver's comment
  { state: "uncertain", title: "Status posting belum pasti", detail: `Hasil kiriman belum diketahui. Account Manager atau Publisher bisa mencoba ulang di Publikasi. ${retryIsSafe}` },
  { state: "on_hold", title: "Posting ditahan", detail: "Pemeriksaan sebelum tayang menemukan masalah. Lihat sebabnya di Publikasi." },
  { state: "failed", title: "Posting gagal dikirim", detail: "Lihat sebabnya di Publikasi." },
  { state: "waiting_for_approval", title: "Menunggu persetujuan", detail: "Brand Approver belum memutuskan. Anda akan melihat keputusannya di sini." },
  { state: "approved", title: "Disetujui", detail: "Account Manager atau Publisher bisa menjadwalkannya di Publikasi." },
  { state: "not_required", title: "Siap dijadwalkan", detail: "Brand ini tidak mewajibkan persetujuan. Account Manager atau Publisher bisa menjadwalkannya di Publikasi." },
  { state: "upload_ready", title: "Siap diunggah manual", detail: "Unduh paket postingnya di Publikasi, unggah ke channel, lalu catat buktinya." },
  { state: "sending", title: "Posting sedang dikirim", detail: "Channel sedang memproses posting ini." },
  { state: "scheduled", title: "Terjadwal", detail: "Lihat waktu tayangnya di Publikasi." },
  { state: "live", title: "Tayang", detail: "Lihat posting dan hasilnya di Publikasi." },
] as const;

/** The package's status, except that a waived Approval is not worded as one given. */
const packageState = (p: PackageView) => (p.publicationStatus === "approved" && p.approval?.state === "not_required" ? "not_required" : p.publicationStatus);

/** What the Brand Approvers wrote on the packages they sent back; a Revision Request always carries a comment. */
function revisionDetail(packages: PackageView[]) {
  const comments = new Set(packages.flatMap((p) => p.approval?.decisions ?? []).flatMap((d) => (d.decision === "revision_requested" ? [d.comment] : [])));
  return `Komentar Brand Approver: ${[...comments].map((c) => `“${sentence(c)}”`).join(" ")} Buat versi baru, lalu ajukan lagi.`;
}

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
  const waitingTakes = (shots: Input["shots"]) => shots.flatMap((s) => (shotQC(production.takes, s.id) === "waiting" ? judgedTakes(production.takes, s.id).filter((t) => !t.qc) : []));
  const failedShots = unselected.filter((s) => shotQC(production.takes, s.id) === "failed" && !inFlight(production.renderJobs, s.id));
  const packageable = video?.versions.some((v) => v.packageable) ?? false;
  const drafts = i.packages.filter((p) => p.status === "draft").length;
  const submitted = i.packages.filter((p) => p.status === "submitted");
  const approved = drafts === 0 && submitted.length > 0 && !submitted.some((p) => ["waiting_for_approval", "revision_requested"].includes(packageState(p)));
  const done = [true, produced, produced && unselected.length === 0, packageable, packageable && approved];
  const current = done.indexOf(false);
  const open = order[current === -1 ? 4 : current]!.key;
  const stages = stagesAt(current === -1 ? 5 : current);

  const manage = (action: NextStep["action"], allowed = i.canManage) => (allowed ? { action } : {});
  const waitStep = (takes: Take[]): NextStep => ({
    title: `${takes.length} ${takes[0]!.kind === "image" ? "gambar awal Shot" : "Take"} menunggu QC`,
    // `pending` is true while an Automated QC decision is due; otherwise, or once it held a Take, only a person moves it on.
    detail: `${video?.pending && !takes.some((t) => t.qcHeld?.length) ? "Automated QC sedang menilainya." : "Menunggu keputusan QC Reviewer."} Anda tidak perlu membuat ulang Shot.`,
  });
  const failStep = (shots: Input["shots"]): NextStep => {
    const shot = shots[0]!;
    const take = judgedTakes(production.takes, shot.id).at(-1)!;
    const reasons = failReasons(take).map(sentence).join(" ");
    return {
      title: shots.length > 1 ? `${shots.length} Shot gagal QC` : `${take.kind === "image" ? "Gambar awal" : "Take"} Shot ${shot.position} gagal QC`,
      detail: `${shots.length > 1 ? `Shot ${shot.position}: ` : ""}${reasons} ${i.canManage ? "Buat ulang Shot itu atau tambah percobaannya di tab Produksi." : "Editor perlu membuat ulang Shot itu."}`,
      ...manage({ label: "Buka Produksi", target: "produksi" }),
    };
  };
  const finalFailStep = (qc: components["schemas"]["FinalVideoQC"]): NextStep => {
    const qcFailed = finalAspects.filter((a) => qc.aspects[a.key] === "FAIL").map((a) => a.key);
    const reasons = failReasons({ qcFailed, qcReasons: qc.reasons, qcNotes: qc.notes }, finalAspects).map(sentence).join(" ");
    return {
      title: "Final Video QC gagal",
      detail: `${reasons} ${i.canManage ? "Pilih Selected Take lain agar video dirakit ulang, atau unggah External Finish di tab Video." : "Editor perlu memperbaiki videonya."}`,
      action: i.canManage ? { label: "Pilih Take", target: "take" } : { label: "Lihat Video", target: "video" },
    };
  };
  let next: NextStep;
  switch (open) {
    case "produksi": {
      const missing = i.shots.filter((s) => !videoTakes.some((t) => t.shotId === s.id));
      next = failedShots.length
        ? failStep(failedShots)
        : production.pending
          ? { title: "Produksi sedang berjalan", detail: "Proses pembuatan berjalan otomatis. Halaman ini diperbarui sendiri." }
          : missing.every((s) => shotQC(production.takes, s.id) === "waiting")
            ? waitStep(waitingTakes(missing))
            : { title: "Produksi perlu perhatian", detail: "Ada Shot yang belum punya Take. Buat ulang Shot itu atau naikkan batas percobaannya di tab Produksi.", ...manage({ label: "Buka Produksi", target: "produksi" }) };
      break;
    }
    case "take": {
      const selectable = unselected.filter((s) => shotQC(production.takes, s.id) === "passed").length;
      next = selectable
        ? { title: `Pilih Selected Take untuk ${selectable} Shot`, detail: "Hanya Take dengan QC lulus yang bisa dipilih.", ...manage({ label: "Pilih Take", target: "take" }) }
        : failedShots.length
          ? failStep(failedShots)
          : waitStep(waitingTakes(unselected));
      break;
    }
    case "video": {
      const newest = video?.versions[0];
      next = video?.failure
        ? { title: "Perakitan video gagal", detail: "Lihat penyebabnya di tab Video.", action: { label: "Lihat Video", target: "video" } }
        : !newest && video?.awaitingSpeech?.length
          ? { title: "Video menunggu suara", detail: "Lihat Shot yang ditunggu di tab Video.", action: { label: "Lihat Video", target: "video" } }
          : !newest || video?.assembling
            ? { title: "Video sedang dirakit", detail: "Perakitan berjalan otomatis setelah setiap Shot punya Selected Take." }
            : newest.qc?.result === "FAIL"
              ? finalFailStep(newest.qc)
              : { title: "Menunggu Final Video QC", detail: "Video Version perlu lulus Final Video QC sebelum dikemas.", action: { label: "Lihat Video", target: "video" } };
      break;
    }
    default: {
      const step = packageSteps.find((s) => submitted.some((p) => packageState(p) === s.state));
      const here = submitted.filter((p) => packageState(p) === step?.state);
      const title = step && `${step.title}${here.length < i.packages.length ? ` (${here.length} dari ${i.packages.length} paket posting)` : ""}`;
      next =
        i.packages.length === 0
          ? { title: "Belum ada paket posting", detail: "Paket posting dibuat per akun media sosial setelah video lulus Final Video QC. Sambungkan akun di Publikasi.", action: { label: "Buka Publikasi", target: "publication" } }
          : step?.state === "revision_requested"
            ? { title: title!, detail: revisionDetail(here), ...manage({ label: "Buka Paket posting", target: "paket" }, i.canManagePackages) }
            : drafts > 0
              ? { title: `Ajukan ${drafts} paket posting`, detail: "Periksa caption dan AI Disclosure, lalu ajukan.", ...manage({ label: "Buka Paket posting", target: "paket" }, i.canManagePackages) }
              : { title: title!, detail: step!.detail, action: { label: "Buka Publikasi", target: "publication" } };
    }
  }
  return { stages, open, next };
}

/** Stages before `current` are done, that one is the current stage, the rest are still ahead. */
function stagesAt(current: number): Stage[] {
  return order.map((s, n) => ({ ...s, state: n < current ? "done" : n === current ? "current" : "upcoming" }));
}

export const lockChecks = [
  { check: "timeline", label: "Total durasi sama dengan target" },
  { check: "shot_purpose", label: "Setiap Shot punya aksi atau dialog, dan Shot bersuara punya dialog" },
  { check: "shot_assets", label: "Setiap Shot punya aset SKU" },
  { check: "sku_image", label: "Aset SKU Shot yang digenerate berupa gambar" },
  { check: "motion_reference", label: "Shot Motion Transfer punya video referensi gerakan" },
  { check: "voice", label: "Voice Version punya ElevenLabs voice ID" },
  { check: "claim", label: "Klaim disetujui yang dikutip masih berlaku" },
  { check: "hook", label: "Hook berbeda dari Variant lain" },
  { check: "cta", label: "CTA berbeda dari Variant lain" },
] as const;

/** The nine lock conditions with the server's unmet findings under each. A condition without a finding is done. */
export function lockConditions(gaps: GateGap[]) {
  return lockChecks.map((c) => {
    const found = gaps.filter((g) => g.check === c.check);
    return { ...c, done: found.length === 0, gaps: found };
  });
}
