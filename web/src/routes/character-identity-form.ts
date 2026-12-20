import { redirect } from "react-router";

import { api } from "@/api/client";
import { errorMessage } from "@/messages";
import type { FormResult } from "@/routes/library-dialog";

/** The pronoun sets a Character Version may use, labelled as the Prompt Templates write them. */
export const pronounOptions = [
  { value: "she_her", label: "she/her" },
  { value: "he_him", label: "he/him" },
  { value: "they_them", label: "they/them" },
] as const;

type Pronouns = (typeof pronounOptions)[number]["value"];

const isPronouns = (v: string): v is Pronouns => pronounOptions.some((o) => o.value === v);

// Characters, as the server counts them (not UTF-16 units).
const length = (s: string) => [...s].length;

/** Saves a draft Character Version's subject, pronouns and physical description from the identity dialog. */
export async function saveIdentity(path: { brandId: number; characterId: number; version: number }, form: FormData): Promise<FormResult> {
  const subject = String(form.get("subject") ?? "").trim();
  const pronouns = String(form.get("pronouns") ?? "");
  const physicalDescription = String(form.get("physicalDescription") ?? "").trim();
  if (length(subject) > 100) return { error: "Subjek paling banyak 100 karakter.", field: "subject" };
  if (!isPronouns(pronouns)) return { error: "Pilih kata ganti.", field: "pronouns" };
  if (length(physicalDescription) > 4000) return { error: "Deskripsi fisik paling banyak 4000 karakter.", field: "physicalDescription" };
  const { error, response } = await api.PUT("/brands/{brandId}/characters/{characterId}/versions/{version}", {
    params: { path },
    body: { subject, pronouns, physicalDescription },
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true };
}
