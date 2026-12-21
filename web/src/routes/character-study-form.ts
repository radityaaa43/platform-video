import { redirect } from "react-router";

import { api } from "@/api/client";
import { errorMessage } from "@/messages";
import type { FormResult } from "@/routes/library-dialog";

/**
 * What a Study is generated from, as the Editor chooses it: a master portrait, a reference angle or the cross-scene test
 * from the master portrait, or a Step 03 placement into a Brand Scene. `setting` marks the placements whose template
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
] as const;

type Source = (typeof studySources)[number]["value"];

const isSource = (v: string): v is Source => studySources.some((s) => s.value === v);

/** How many Studies one action may make (ADR-0014); the server enforces it too. */
export const maxStudies = 4;

/** Queues 1 to 4 Studies of a draft Character Version from a generate dialog. */
export async function generateStudies(path: { brandId: number; characterId: number; version: number }, form: FormData): Promise<FormResult> {
  const source = String(form.get("source") ?? "");
  const count = Number(form.get("count"));
  if (!isSource(source)) return { error: "Pilih sumber Study.", field: "source" };
  if (!Number.isInteger(count) || count < 1 || count > maxStudies) return { error: `Pilih jumlah Study, 1 sampai ${maxStudies}.`, field: "count" };
  const spec = studySources.find((s) => s.value === source)!;
  const body: { source: Source; count: number; sceneId?: number; setting?: string } = { source, count };
  if (spec.group === "scene") {
    body.sceneId = Number(form.get("sceneId"));
    if (!body.sceneId) return { error: "Pilih Scene.", field: "sceneId" };
    if ("setting" in spec) {
      body.setting = String(form.get("setting") ?? "").trim();
      if (!body.setting) return { error: "Isi setting untuk place atau street.", field: "setting" };
    }
  }
  const { error, response } = await api.POST("/brands/{brandId}/characters/{characterId}/versions/{version}/studies", {
    params: { path },
    body,
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}
