import { redirect } from "react-router";

import { api } from "@/api/client";
import { money } from "@/lib/format";
import { errorMessage } from "@/messages";
import { versionRoute, type VersionPath } from "@/routes/character-path";
import type { FormResult } from "@/routes/library-dialog";
import { fileFailure, imageMessages, pickFile, uploadBody } from "@/routes/library-upload";

/**
 * What a Study is generated from, as the Editor chooses it: a master portrait, a reference angle or the cross-scene test
 * from the master portrait, a Step 03 placement into a Brand Scene, or the Step 05 lip-sync test. `setting` marks the placements whose template
 * names a setting.
 */
export const studySources = [
  { value: "description", label: "Deskripsi fisik (text-to-image)", group: "master" },
  { value: "option4", label: "Potret master dengan Option 4", group: "master" },
  { value: "option3", label: "Potret master dengan Option 3", group: "master" },
  { value: "side_profile", label: "Sudut: side profile", group: "angle" },
  { value: "genuine_smile", label: "Sudut: genuine smile", group: "angle" },
  { value: "waist_up", label: "Sudut: waist-up", group: "angle" },
  { value: "cafe", label: "Uji lintas Scene: kafe", group: "cross" },
  { value: "beach", label: "Uji lintas Scene: pantai", group: "cross" },
  { value: "recreate", label: "Recreate: tiru foto Scene", group: "scene" },
  { value: "place", label: "Place: tempatkan di setting Scene", group: "scene", setting: true },
  { value: "street", label: "Street: berdiri di tempat seperti Scene", group: "scene", setting: true },
  { value: "lip_sync", label: "Uji lip-sync (Langkah 05)", group: "lip_sync" },
] as const;

type Source = (typeof studySources)[number]["value"];

const isSource = (v: string): v is Source => studySources.some((s) => s.value === v);

/** How many Studies one action may make (ADR-0014); the server enforces it too. */
export const maxStudies = 4;

/** Queues 1 to 4 Studies of a draft Character Version from a generate dialog. */
export async function generateStudies(path: VersionPath, form: FormData): Promise<FormResult> {
  const source = String(form.get("source") ?? "");
  const count = Number(form.get("count"));
  if (!isSource(source)) return { error: "Pilih sumbernya.", field: "source" };
  if (!Number.isInteger(count) || count < 1 || count > maxStudies) return { error: `Pilih jumlahnya, 1 sampai ${maxStudies}.`, field: "count" };
  const spec = studySources.find((s) => s.value === source)!;
  const body: { source: Source; count: number; sceneId?: number; setting?: string; voiceVersionId?: number; sceneCheckId?: number } = { source, count };
  if (spec.group === "lip_sync") {
    // The Voice Version speaks the test line; the still is a Scene test image, or the master portrait ("0").
    body.voiceVersionId = Number(form.get("voiceVersionId"));
    body.sceneCheckId = Number(form.get("sceneCheckId") ?? 0);
    if (!body.voiceVersionId) return { error: "Pilih Voice Version yang punya ID suara ElevenLabs.", field: "voiceVersionId" };
  }
  if (spec.group === "scene") {
    body.sceneId = Number(form.get("sceneId"));
    if (!body.sceneId) return { error: "Pilih Scene.", field: "sceneId" };
    if ("setting" in spec) {
      body.setting = String(form.get("setting") ?? "").trim();
      if (!body.setting) return { error: "Isi latar untuk Place atau Street.", field: "setting" };
    }
  }
  const { error, response } = await api.POST(`${versionRoute(path)}/studies` as const, {
    params: { path },
    body,
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}

/**
 * Step 02: uploads a licensed reference photo with its licence or consent note. The API reads the note before the file.
 * The answer is a Study; the draft's physical description changes only when the Editor saves it.
 */
export async function extractTraits(path: VersionPath, form: FormData): Promise<FormResult> {
  const licenseNote = String(form.get("licenseNote") ?? "").trim();
  if (!licenseNote || [...licenseNote].length > 1000) return { error: "Isi catatan lisensi atau persetujuan, paling banyak 1000 karakter.", field: "licenseNote" };
  const file = pickFile(form, imageMessages);
  if (!(file instanceof File)) return file;
  const { error, response } = await api.POST(`${versionRoute(path)}/studies/traits` as const, {
    params: { path },
    body: { licenseNote, file: "" },
    bodySerializer: () => uploadBody({ licenseNote }, file),
  });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  // Only an input the person can change goes on the file field; a locked version or a missing extractor is the form's.
  return error.error === "version_locked" || error.error === "extractor_unavailable" ? { error: errorMessage(error.error) } : fileFailure(error.error, imageMessages);
}

/** The languages a voice preview may speak: the Campaign languages Studio drafts in. */
export const previewLanguages = [
  { value: "id", label: "Indonesia" },
  { value: "en", label: "Inggris" },
] as const;

/** A preview line per language, 100 to 1000 characters as ElevenLabs Voice Design asks; the Editor may change it. */
export const samplePreviews: Record<string, string> = {
  id: "Halo, aku senang sekali bisa berbagi produk favoritku hari ini. Teksturnya ringan, wanginya lembut, dan hasilnya terlihat alami sepanjang hari. Yuk, coba sendiri dan rasakan bedanya!",
  en: "Hi, I am so happy to share my favourite product with you today. The texture is light, the scent is gentle, and it looks natural all day long. Go on, try it yourself and feel the difference!",
};

/**
 * Queues voice Studies (SOP Step 04): voice descriptions written from the master portrait, or voice previews designed
 * from one description, with the preview text in the chosen language.
 */
export async function generateVoiceStudies(path: VersionPath, form: FormData): Promise<FormResult> {
  const source = String(form.get("source") ?? "");
  const count = Number(form.get("count"));
  if (source !== "voice_description" && source !== "voice_design") return { error: "Pilih sumbernya.", field: "source" };
  if (!Number.isInteger(count) || count < 1 || count > maxStudies) return { error: `Pilih jumlahnya, 1 sampai ${maxStudies}.`, field: "count" };
  let body: { source: typeof source; count: number; studyId?: number; language?: string; previewText?: string } = { source, count };
  if (source === "voice_design") {
    const studyId = Number(form.get("studyId"));
    const language = String(form.get("language") ?? "");
    const previewText = String(form.get("previewText") ?? "").trim();
    if (!Number.isInteger(studyId) || studyId < 1) return { error: "Pilih deskripsi suara.", field: "studyId" };
    if (!previewLanguages.some((l) => l.value === language)) return { error: "Pilih bahasa preview.", field: "language" };
    const length = [...previewText].length;
    if (length < 100 || length > 1000) return { error: `Teks preview harus 100 sampai 1000 karakter; sekarang ${length}.`, field: "previewText" };
    body = { ...body, studyId, language, previewText };
  }
  const { error, response } = await api.POST(`${versionRoute(path)}/studies` as const, { params: { path }, body });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}

/** Saves a voice preview as a new Voice: its first Voice Version carries the ElevenLabs voice ID made from the preview. */
export async function saveStudyVoice(path: VersionPath, form: FormData): Promise<FormResult> {
  const name = String(form.get("name") ?? "").trim();
  if (!name) return { error: "Isi nama Voice.", field: "name" };
  const { error, response } = await api.POST(`${versionRoute(path)}/studies/{studyId}/voice` as const, {
    params: { path: { ...path, studyId: Number(form.get("studyId")) } },
    body: { name },
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}

/** What one and the most Studies of one action are expected to cost (ADR-0013, information only). */
export const estimateText = (micros: number, noun: string) => `Perkiraan biaya ${money(micros)} per ${noun}, ${money(micros * maxStudies)} untuk ${maxStudies} ${noun}.`;

/** One voice preview's estimate from the API's rate: a design is priced by its preview text, rounded up as the Estimator does. */
export const voiceDesignEstimate = (perKChar: number, previewText: string) => Math.ceil(([...previewText.trim()].length * perKChar) / 1000);

/** How a Study was made: what its record holds of the prompt, model and settings. */
export const studyDetails = (s: { prompt: string; model: string; settings: string }) =>
  [
    { label: "Prompt", value: s.prompt },
    { label: "Model", value: s.model },
    { label: "Pengaturan", value: s.settings },
  ].filter((item) => item.value);
