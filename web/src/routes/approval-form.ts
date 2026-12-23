import type { components } from "@/api/schema";
import type { Tone } from "@/design-system/components/status-badge";

export type PackageApproval = components["schemas"]["PackageApproval"];
export type PackageDetail = components["schemas"]["PublicationPackageDetail"];

/** What a route action answers the decision form with. */
export type DecisionResult = { ok: true; message: string } | { error: string; field?: "comment" };

export const approvalLabel: Record<PackageApproval["state"], string> = {
  not_required: "Tanpa persetujuan Brand",
  pending: "Menunggu persetujuan",
  approved: "Disetujui",
  revision_requested: "Revisi diminta",
};
export const approvalTone: Record<PackageApproval["state"], Tone> = { not_required: "neutral", pending: "waiting", approved: "pass", revision_requested: "fail" };
export const decisionLabel: Record<"approved" | "revision_requested", string> = { approved: "Menyetujui", revision_requested: "Meminta revisi" };
export const policyLabel: Record<PackageApproval["policy"], string> = { any: "Salah satu Brand Approver", all: "Semua Brand Approver" };

export const maxComment = 1000;
export const revisionNeedsComment = "Isi komentar agar Editor tahu apa yang perlu diperbaiki.";
export const commentTooLong = `Komentar paling banyak ${maxComment} karakter.`;

/** The decision a form asks for, or the Indonesian message saying what to fix. A Revision Request always carries a comment. */
export function readDecision(form: FormData): { decision: "approved" | "revision_requested"; comment: string } | { error: string } {
  const decision = (["approved", "revision_requested"] as const).find((d) => d === form.get("decision"));
  const comment = String(form.get("comment") ?? "").trim();
  if (!decision) return { error: "Pilih Setujui atau Minta revisi." };
  if ([...comment].length > maxComment) return { error: commentTooLong };
  if (decision === "revision_requested" && comment === "") return { error: revisionNeedsComment };
  return { decision, comment };
}
