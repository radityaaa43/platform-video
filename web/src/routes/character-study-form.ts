import { redirect } from "react-router";

import { api } from "@/api/client";
import { errorMessage } from "@/messages";
import type { FormResult } from "@/routes/library-dialog";

/** What a master-portrait Study is generated from, as the Editor chooses it. */
export const studySources = [
  { value: "description", label: "Deskripsi fisik (text-to-image)" },
  { value: "option4", label: "Potret master dengan Option 4" },
  { value: "option3", label: "Potret master dengan Option 3" },
] as const;

type Source = (typeof studySources)[number]["value"];

const isSource = (v: string): v is Source => studySources.some((s) => s.value === v);

/** How many Studies one action may make (ADR-0014); the server enforces it too. */
export const maxStudies = 4;

/** Queues 1 to 4 master-portrait Studies of a draft Character Version from the generate dialog. */
export async function generateStudies(path: { brandId: number; characterId: number; version: number }, form: FormData): Promise<FormResult> {
  const source = String(form.get("source") ?? "");
  const count = Number(form.get("count"));
  if (!isSource(source)) return { error: "Pilih sumber Study.", field: "source" };
  if (!Number.isInteger(count) || count < 1 || count > maxStudies) return { error: `Pilih jumlah Study, 1 sampai ${maxStudies}.`, field: "count" };
  const { error, response } = await api.POST("/brands/{brandId}/characters/{characterId}/versions/{version}/studies", {
    params: { path },
    body: { source, count },
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}
