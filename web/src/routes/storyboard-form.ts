// Shared by the Campaign page (Buat storyboard) and the Storyboard page (Shot form, reorder, duplicate, remove): reading and
// checking forms, saving them, and the labels of Shot fields. Domain terms stay in English; the rest is Indonesian.
import { redirect, type ActionFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import type { Tone } from "@/design-system/components/status-badge";
import { money } from "@/lib/format";
import { publicationStatus } from "@/lib/publication-status";
import { errorMessage } from "@/messages";

export type Shot = components["schemas"]["Shot"];
export type StoryboardOptions = components["schemas"]["StoryboardOptions"];
export type StoryboardEstimate = components["schemas"]["StoryboardEstimate"];
export type ShotBase = components["schemas"]["ShotBase"];
export type StoryboardPlan = components["schemas"]["StoryboardPlan"];
export type GateGap = components["schemas"]["StoryboardGateGap"];
type Variant = components["schemas"]["Variant"];
type ShotInput = components["schemas"]["ShotInput"];

export const roleLabels: Record<string, string> = {
  hook: "Hook",
  product_reveal: "Product reveal",
  demonstration: "Demonstration",
  result_detail: "Result detail",
  cta: "CTA",
};
export const framingLabels: Record<string, string> = { "": "Belum dipilih", wide: "Wide", medium: "Medium", close_up: "Close-up" };
export const audioLabels: Record<string, string> = { talking: "Bicara ke kamera", voice_over: "Voice-over", silent: "Tanpa suara" };
export const routeLabels: Record<string, string> = { full_ai: "Full-AI", hybrid: "Hybrid", real_footage: "Real Footage", motion_transfer: "Motion Transfer" };
export const productStateLabels: Record<string, string> = { "": "Belum dipilih", closed: "Tertutup", open: "Terbuka", in_use: "Sedang dipakai" };

export const emptyMessage = "Tulis pesan inti untuk Ad ini.";
const longMessage = "Pesan inti paling banyak 500 karakter.";
const variantsMessage = "Isi jumlah Variant antara 1 dan 10.";

export type CreateResult = { errors: { coreMessage?: string; variants?: string; form?: string }; retry?: boolean };

// A failed AI draft left nothing behind, so the Editor may press "Coba lagi"; the server never retries a paid call itself.
// Not draft_outcome_unknown: the Provider may have charged, so the Editor checks first and then submits on purpose.
const retryable = ["claim_not_approved", "draft_provider_failed", "draft_invalid_plan"];

/** Creates the Ad and its Variants, then opens the storyboard. Answers with the form's errors otherwise. */
export async function createStoryboard(brandId: number, campaignId: number, form: FormData): Promise<CreateResult> {
  const coreMessage = String(form.get("coreMessage") ?? "").trim();
  const variants = Number(form.get("variants"));
  const errors: CreateResult["errors"] = {};
  if (coreMessage === "") errors.coreMessage = emptyMessage;
  else if (coreMessage.length > 500) errors.coreMessage = longMessage;
  if (!Number.isInteger(variants) || variants < 1 || variants > 10) errors.variants = variantsMessage;
  if (errors.coreMessage || errors.variants) return { errors };
  const { data, error, response } = await api.POST("/brands/{brandId}/campaigns/{campaignId}/ads", {
    params: { path: { brandId, campaignId } },
    body: { coreMessage, mode: form.get("mode") === "ai" ? "ai" : "manual", variants },
  });
  if (response.status === 401) throw redirect("/login");
  if (data) throw redirect(`/brands/${brandId}/campaigns/${campaignId}/storyboards/${data.ad.id}`);
  const fields = (error && "fields" in error ? error.fields : undefined) ?? [];
  if (fields.includes("coreMessage")) errors.coreMessage = longMessage;
  if (fields.includes("variants")) errors.variants = variantsMessage;
  if (!errors.coreMessage && !errors.variants) errors.form = errorMessage(error?.error);
  return { errors, retry: retryable.includes(error?.error ?? "") };
}

/** "Buat storyboard" posts here; success opens the new storyboard. It lives here, with the Campaign page's own code, so an offline submit does not need another chunk. */
export async function createStoryboardAction({ params, request }: ActionFunctionArgs): Promise<CreateResult> {
  return createStoryboard(Number(params.brandId), Number(params.campaignId), await request.formData());
}

/** What an AI draft cost, for Agency staff: the actual price and the estimate, information only. */
export function draftCostText(d: { estimatedMicros: number; actualMicros: number }) {
  return `${money(d.actualMicros)} (perkiraan ${money(d.estimatedMicros)})`;
}

export type ShotField = "durationSeconds" | "action" | "dialogue" | "skuId" | "skuAssetId" | "sourceAssetIds" | "sceneVersionId" | "claimIds" | "productState";
/** `forked`: the Shot was already used by a locked Storyboard Version, so the change made a new Shot in its place. `stale`: someone saved it since this form opened; nothing changed. */
export type ShotResult = { ok: true; forked: boolean } | { errors: Partial<Record<ShotField | "form", string>> } | { stale: true };

export const staleShotMessage = "Belum tersimpan: Shot ini sudah diubah orang lain";

const shotMessages: Record<ShotField, string> = {
  durationSeconds: "Isi durasi target antara 1 dan 60 detik.",
  action: "Aksi paling banyak 1.000 karakter.",
  dialogue: "Dialog atau voice-over paling banyak 1.000 karakter.",
  skuId: "Pilih SKU dari daftar SKU Ad ini.",
  skuAssetId: "Pilih aset dari Reference Pack SKU yang dipilih.",
  sourceAssetIds: "Pilih paling banyak 10 aset sumber dari SKU yang dipilih.",
  sceneVersionId: "Pilih versi Scene dari daftar Brand ini.",
  claimIds: "Pilih paling banyak 10 klaim yang disetujui dari daftar Brand ini.",
  productState: "Pilih Product State dari daftar.",
};

const text = (form: FormData, name: string) => String(form.get(name) ?? "").trim();
const optionalId = (form: FormData, name: string) => {
  const v = Number(text(form, name));
  return v > 0 ? v : null;
};

/** The Shot the form holds, or a message for each field that is out of range. The server checks again. */
export function readShot(form: FormData): { body: ShotInput } | { errors: Partial<Record<ShotField, string>> } {
  const body: ShotInput = {
    baseVersion: Number(text(form, "baseVersion")),
    durationSeconds: Number(text(form, "durationSeconds")),
    framing: text(form, "framing") as ShotInput["framing"],
    action: text(form, "action"),
    dialogue: text(form, "dialogue"),
    audioMode: text(form, "audioMode") as ShotInput["audioMode"],
    productionRoute: text(form, "productionRoute") as ShotInput["productionRoute"],
    skuId: optionalId(form, "skuId"),
    skuAssetId: optionalId(form, "skuAssetId"),
    sceneVersionId: optionalId(form, "sceneVersionId"),
    sourceAssetIds: form.getAll("sourceAssetId").map(Number),
    claimIds: form.getAll("claimId").map(Number),
    productState: (text(form, "productState") || null) as ShotInput["productState"],
  };
  const bad: ShotField[] = [];
  if (!Number.isInteger(body.durationSeconds) || body.durationSeconds < 1 || body.durationSeconds > 60) bad.push("durationSeconds");
  if (body.action.length > 1000) bad.push("action");
  if (body.dialogue.length > 1000) bad.push("dialogue");
  if ((body.claimIds?.length ?? 0) > 10) bad.push("claimIds");
  return bad.length === 0 ? { body } : { errors: Object.fromEntries(bad.map((f) => [f, shotMessages[f]])) };
}

/** The form of a Shot with only its duration changed, for an edit on the timeline; saveShot reads it like the dialog's. */
export function durationForm(versionId: number, shot: Shot, seconds: number): FormData {
  const form = new FormData();
  const fields = {
    intent: "update",
    versionId,
    shotId: shot.id,
    baseVersion: shot.version,
    durationSeconds: seconds,
    framing: shot.framing,
    action: shot.action,
    dialogue: shot.dialogue,
    audioMode: shot.audioMode,
    productionRoute: shot.routeChosen ? shot.productionRoute : "",
    skuId: shot.sku?.id ?? "",
    skuAssetId: shot.skuAsset?.id ?? "",
    sceneVersionId: shot.scene?.versionId ?? "",
    productState: shot.productState ?? "",
  };
  for (const [name, value] of Object.entries(fields)) form.set(name, String(value));
  for (const a of shot.sourceAssets) form.append("sourceAssetId", String(a.id));
  for (const c of shot.claims) form.append("claimId", String(c.id));
  return form;
}

export async function saveShot(brandId: number, versionId: number, form: FormData): Promise<ShotResult> {
  const read = readShot(form);
  if ("errors" in read) return read;
  const shotId = Number(form.get("shotId"));
  const { data, error, response } = await api.PUT("/brands/{brandId}/storyboard-versions/{versionId}/shots/{shotId}", {
    params: { path: { brandId, versionId, shotId } },
    body: read.body,
  });
  if (response.status === 401) throw redirect("/login");
  if (data) return { ok: true, forked: data.id !== shotId };
  if (error.error === "storyboard_changed") return { stale: true };
  const fields = ("fields" in error ? error.fields : undefined)?.filter((f): f is ShotField => f in shotMessages) ?? [];
  if (error.error === "invalid_input" && fields.length > 0) return { errors: Object.fromEntries(fields.map((f) => [f, shotMessages[f]])) };
  return { errors: { form: errorMessage(error.error) } };
}

/** What a reorder, a duplicate, a removal or a spread answers with: nothing on success, a message when it was refused. */
export type MoveResult = { error?: string };

export async function duplicateShot(brandId: number, versionId: number, shotId: number): Promise<MoveResult> {
  const { error, response } = await api.POST("/brands/{brandId}/storyboard-versions/{versionId}/shots/{shotId}/duplicate", { params: { path: { brandId, versionId, shotId } } });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : {};
}

export async function removeShot(brandId: number, versionId: number, shotId: number): Promise<MoveResult> {
  const { error, response } = await api.DELETE("/brands/{brandId}/storyboard-versions/{versionId}/shots/{shotId}", { params: { path: { brandId, versionId, shotId } } });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : {};
}

/** Spreads the difference between the draft's total and the Campaign target over its Shots, in one request. `shots`: the draft as the person saw it. */
export async function spreadDuration(brandId: number, versionId: number, shots: ShotBase[]): Promise<MoveResult> {
  const { error, response } = await api.POST("/brands/{brandId}/storyboard-versions/{versionId}/spread", { params: { path: { brandId, versionId } }, body: { shots } });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : {};
}

/** What locking answers with: done, the unmet Step 06 conditions, or a message for any other refusal. */
export type LockResult = { ok: true } | { gaps: GateGap[] } | { error: string };

export async function lockStoryboard(brandId: number, versionId: number): Promise<LockResult> {
  const { error, response } = await api.POST("/brands/{brandId}/storyboard-versions/{versionId}/lock", { params: { path: { brandId, versionId } } });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  if (error.error === "gate_failed") return { gaps: "missing" in error ? (error.missing ?? []) : [] };
  return { error: errorMessage(error.error) };
}

export async function reorderShots(brandId: number, versionId: number, baseVersion: number, shotIds: number[]): Promise<MoveResult> {
  const { error, response } = await api.PUT("/brands/{brandId}/storyboard-versions/{versionId}/order", { params: { path: { brandId, versionId } }, body: { baseVersion, shotIds } });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : {};
}


type VariantView = Pick<Variant, "state" | "video" | "publicationStatus">;

/** What a Client role knows of a Variant whose packages were submitted: it is delivered or still in approval, exactly as the Deliverable count reads it. Staff see its Video Version instead. */
function deliveryOf(v: VariantView): "delivered" | "deciding" | undefined {
  if (v.video || !v.publicationStatus) return undefined;
  return v.publicationStatus === "waiting_for_approval" || v.publicationStatus === "revision_requested" ? "deciding" : "delivered";
}

/** Where an Ad stands, read from its Variants: a roll-up badge ("3 video siap, 1 draf") and the one-line next step on the Campaign page. The least advanced Variant sets the tone. */
export function adProgress(variants: VariantView[], canManage: boolean): { label: string; tone: Tone; next?: string } {
  const total = variants.length;
  const count = (stage: string) => variants.filter((v) => (deliveryOf(v) ?? v.state) === stage).length;
  const drafts = count("draft");
  const videos = count("video_ready");
  const delivered = count("delivered");
  const deciding = count("deciding");
  const label = [`${delivered} terkirim`, `${deciding} dalam persetujuan`, `${videos} video siap`, `${count("locked")} produksi`, `${drafts} draf`].filter((p) => !p.startsWith("0 ")).join(", ");
  if (drafts > 0) return { label, tone: "waiting", next: canManage ? `${drafts} dari ${total} Variant belum dikunci. Lengkapi Shot, lalu kunci versinya.` : `${drafts} dari ${total} Variant menunggu Editor mengunci.` };
  if (delivered + deciding > 0) return { label, tone: delivered === total ? "pass" : "info" };
  if (videos === total) return { label, tone: "pass", next: "Buka Variant untuk melihat Video Version." };
  return { label, tone: "info", next: videos > 0 ? `${videos} dari ${total} Variant punya Video Version.` : "Sudah dikunci dan masuk produksi." };
}

/** The stage of one Variant for its card, and the Variant page tab (`?tab=`) that holds the next work. A Video Version is read through QC, then the approval its packages still need, then their status. */
export function variantStage(v: VariantView): { label: string; tone: Tone; tab: "shot" | "produksi" | "video" | "paket" } {
  const video = v.video;
  if (!video && v.publicationStatus) return { ...publicationStatus[v.publicationStatus], tab: "paket" };
  if (v.state === "draft") return { label: "Draf", tone: "waiting", tab: "shot" };
  if (v.state === "locked" || !video) return { label: "Produksi", tone: "info", tab: "produksi" };
  if (video.qc === "FAIL") return { label: "QC gagal", tone: "fail", tab: "video" };
  if (!video.qc) return { label: "Menunggu QC", tone: "waiting", tab: "video" };
  if (!video.approval || !v.publicationStatus) return { label: "Paket posting belum diajukan", tone: "waiting", tab: "paket" };
  // One package may be approved while another still waits; until something is scheduled, staff see the one that needs work.
  if (!video.publication && video.approval === "revision_requested") return { ...publicationStatus.revision_requested, tab: "paket" };
  if (!video.publication && video.approval === "pending") return { ...publicationStatus.waiting_for_approval, tab: "paket" };
  return { ...publicationStatus[v.publicationStatus], tab: "paket" };
}
const qcText = { PASS: "Lulus", FAIL: "Gagal" } as const;
const approvalText = { pending: "Menunggu", approved: "Disetujui", revision_requested: "Perlu revisi", not_required: "Tidak diperlukan" } as const;
const beforeSchedule = ["draft", "waiting_for_approval", "revision_requested", "approved"];
/** QC and approval of a Variant's newest Video Version and the publication of its packages as card facts; none before it has a Video Version. */
export function variantFacts(v: VariantView): { label: string; value: string }[] {
  const video = v.video;
  if (!video) return [];
  return [
    { label: "QC", value: video.qc ? qcText[video.qc] : "Belum ditinjau" },
    { label: "Persetujuan", value: video.approval ? approvalText[video.approval] : "Belum diajukan" },
    { label: "Publikasi", value: v.publicationStatus && !beforeSchedule.includes(v.publicationStatus) ? publicationStatus[v.publicationStatus].label : "Belum" },
  ];
}

/** The information-only estimate for `variants` Variants: the shared Shots once, plus each Variant's own. */
export function estimateText(e: StoryboardEstimate, variants: number) {
  return money(e.sharedMicros + variants * e.perVariantMicros);
}
