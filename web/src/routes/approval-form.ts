import type { components } from "@/api/schema";
import { errorMessage } from "@/messages";
import { accountName, accountNames, byAccount, type PublicationPackage } from "@/routes/publication-form";

export type PackageApproval = components["schemas"]["PackageApproval"];
export type PackageDetail = components["schemas"]["PublicationPackageDetail"];
type PackageResults = components["schemas"]["PackageResults"]["results"];

/** What the route action answers with: what was recorded and, per account, why something was not; or why the whole request was refused. */
export type DecisionResult = { ok: true; message?: string; refused: string[] } | { error: string; field?: "comment" };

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

/** What the person read of a package, sent along so that the API refuses one that changed meanwhile. */
export const seenVersion = (p: PublicationPackage) => ({ packageId: p.id, version: p.version });
/** A draft changes without a new version number, so its content goes along too. */
export const seenDraft = (p: PublicationPackage) => ({ ...seenVersion(p), caption: p.caption, claimIds: p.claims.map((c) => c.id), coverMs: p.coverMs });

const recorded = {
  submitted: (accounts: string) => `Paket posting untuk ${accounts} diajukan.`,
  approved: (accounts: string) => `Persetujuan Anda untuk ${accounts} tercatat.`,
  revision_requested: (accounts: string) => `Permintaan revisi untuk ${accounts} tercatat.`,
};

/** The answer to an action on several accounts: the ones it was recorded for by name, and each refused one with its reason, in the order the page shows them. */
export function videoOutcome(action: keyof typeof recorded, answer: PackageResults): DecisionResult {
  const results = [...answer].sort((a, b) => byAccount(a.package, b.package));
  const done = results.filter((r) => r.outcome !== "refused").map((r) => r.package);
  return {
    ok: true,
    message: done.length > 0 ? recorded[action](accountNames(done)) : undefined,
    refused: results.filter((r) => r.outcome === "refused").map((r) => `${accountName(r.package)}: ${errorMessage(r.error)}`),
  };
}

/** The packages of each video together, in the order the videos first appear. */
export function byVideo(packages: PublicationPackage[]): PublicationPackage[][] {
  const videos = new Map<number, PublicationPackage[]>();
  for (const p of packages) videos.set(p.videoVersionId, [...(videos.get(p.videoVersionId) ?? []), p]);
  return [...videos.values()];
}

/**
 * The accounts an action applies to: every one that waits for it, unless the person excluded it. An account that is approved
 * already can still be decided on, but among several it is left out until the person picks it. An exclusion holds even when that
 * account is the only one left.
 */
export const chosen = (choosable: PublicationPackage[], picks: Record<number, boolean>) => choosable.filter((p) => picks[p.id] ?? (choosable.length === 1 || p.approval?.state !== "approved"));
