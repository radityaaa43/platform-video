import { redirect } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { errorMessage, refusal } from "@/messages";

/** What Selective Regeneration and a limit extension answer with: done (`stopped` when the Shot hit its Generation Limit instead of starting) or a message. */
export type LimitResult = { ok: true; stopped: boolean } | { error: string; field?: "attempts" };

/** The SOP's talking setting: "high" (Ekspresif) or the calmer "low" (Stabil). */
export type Expressiveness = components["schemas"]["Expressiveness"];

/** The talking setting a Regenerate or extension form chose; undefined when the Shot is not talking (the form has no choice). */
export function expressivenessOf(form: FormData): Expressiveness | undefined {
  const v = form.get("expressiveness");
  return v === "high" || v === "low" ? v : undefined;
}

export async function regenerateShot(brandId: number, versionId: number, shotId: number, expressiveness?: Expressiveness): Promise<LimitResult> {
  const { data, error, response } = await api.POST("/brands/{brandId}/storyboard-versions/{versionId}/shots/{shotId}/regenerations", {
    params: { path: { brandId, versionId, shotId } },
    body: expressiveness ? { expressiveness } : undefined,
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true, stopped: data?.outcome === "awaiting_limit_extension" };
}

export async function extendLimit(brandId: number, shotId: number, step: "keyframe" | "action" | "talking", attempts: number, expressiveness?: Expressiveness): Promise<LimitResult> {
  if (!Number.isInteger(attempts) || attempts < 1 || attempts > 10) return { error: "Isi jumlah percobaan tambahan antara 1 dan 10.", field: "attempts" };
  const { error, response } = await api.POST("/brands/{brandId}/shots/{shotId}/limit-extensions", { params: { path: { brandId, shotId } }, body: { step, attempts, expressiveness } });
  if (response.status === 401) throw redirect("/login");
  return error ? refusal(error.error, "attempts") : { ok: true, stopped: false };
}
