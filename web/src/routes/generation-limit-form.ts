import { redirect } from "react-router";

import { api } from "@/api/client";
import { errorMessage } from "@/messages";

/** What Selective Regeneration and a limit extension answer with: done (`stopped` when the Shot hit its Generation Limit instead of starting) or a message. */
export type LimitResult = { ok: true; stopped: boolean } | { error: string };

export async function regenerateShot(brandId: number, versionId: number, shotId: number): Promise<LimitResult> {
  const { data, error, response } = await api.POST("/brands/{brandId}/storyboard-versions/{versionId}/shots/{shotId}/regenerations", {
    params: { path: { brandId, versionId, shotId } },
  });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true, stopped: data?.outcome === "awaiting_limit_extension" };
}

export async function extendLimit(brandId: number, shotId: number, step: "keyframe" | "action" | "talking", attempts: number): Promise<LimitResult> {
  if (!Number.isInteger(attempts) || attempts < 1 || attempts > 10) return { error: "Isi jumlah percobaan tambahan antara 1 dan 10." };
  const { error, response } = await api.POST("/brands/{brandId}/shots/{shotId}/limit-extensions", { params: { path: { brandId, shotId } }, body: { step, attempts } });
  if (response.status === 401) throw redirect("/login");
  return error ? { error: errorMessage(error.error) } : { ok: true, stopped: false };
}
