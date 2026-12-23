import type { components } from "@/api/schema";
import type { ReviewReference } from "@/design-system/components/review-pane";
import { qcAspectLabel } from "@/messages";

/** The critical aspects of Take QC, in the order a reviewer works through them (Workflow V2 Step 12). `key` is the API's aspect name; its label is `qcAspectLabel` in messages.ts. */
export const aspects = [
  { key: "identity", label: qcAspectLabel.identity, hint: "Wajah dan ciri sama dengan Character yang dikunci." },
  { key: "anatomy", label: qcAspectLabel.anatomy, hint: "Tangan, jari, dan proporsi tubuh wajar." },
  { key: "contact", label: qcAspectLabel.contact, hint: "Kontak fisik dengan produk dan benda masuk akal." },
  { key: "sku_colour_logo", label: qcAspectLabel.sku_colour_logo, hint: "Warna dan logo sama dengan Product Reference Pack." },
  { key: "claims", label: qcAspectLabel.claims, hint: "Ucapan dan teks hanya memuat klaim yang disetujui." },
  { key: "rights", label: qcAspectLabel.rights, hint: "Hak pakai Character, Voice, dan footage masih berlaku." },
  { key: "lip_sync", label: qcAspectLabel.lip_sync, hint: "Gerak bibir mengikuti suara." },
] as const;

/** Lip-sync applies only to a Take of a Talking Shot; for any other Take the aspect is not asked for and not stored. */
export const aspectsFor = (talking: boolean) => aspects.filter((a) => talking || a.key !== "lip_sync");

/** What a QC Reviewer reads when they fail a Take or a Video Version without saying why. */
export const reasonNeeded = "Isi alasan agar Editor tahu apa yang perlu diperbaiki.";

/** Why a Take, or with the aspects of its `gate` a Video Version, failed: "Label: reason" for each aspect Automated QC explained, else the failed aspects and the QC Reviewer's note, in the order of the gate. */
export function failReasons(
  { qcFailed = [], qcReasons = {}, qcNotes }: Pick<components["schemas"]["ProductionTake"], "qcFailed" | "qcReasons" | "qcNotes">,
  gate: readonly { key: string; label: string }[] = aspects,
): string[] {
  const unexplained = gate.filter((a) => qcFailed.includes(a.key) && !qcReasons[a.key]).map((a) => a.label);
  return [
    ...gate.filter((a) => qcReasons[a.key]).map((a) => `${a.label}: ${qcReasons[a.key]}`),
    ...(unexplained.length ? [`Aspek gagal: ${unexplained.join(", ")}`] : []),
    ...(qcNotes ? [`Catatan QC Reviewer: ${qcNotes}`] : []),
  ];
}

/** Why an unreviewed Take or Video Version waits: the aspects Automated QC could not verify, which a QC Reviewer must check. */
export const heldLine = (held: string[] = []) =>
  held.length ? `Menunggu QC Reviewer: Automated QC tidak bisa memastikan ${held.map((a) => qcAspectLabel[a as keyof typeof qcAspectLabel] ?? a).join(", ")}.` : undefined;

/** The pinned Character and SKU references of a queue item as the review pane shows them. */
export const reviewReferences = (references: components["schemas"]["QCReference"][]): ReviewReference[] =>
  references.map((r) => ({ name: r.name, meta: `${r.kind === "character" ? "Character" : "Referensi SKU"} versi ${r.version}`, media: r.media, src: r.previewUrl }));

export type AspectKey = (typeof aspects)[number]["key"];
export type Verdict = "PASS" | "FAIL";
export type Judgement = Partial<Record<AspectKey, Verdict>>;

/** One FAIL fails the Take whatever else passed; a PASS needs every aspect that applies judged. `missing` counts the aspects not judged yet. */
export function outcome(judgement: Judgement, talking: boolean): { result: Verdict | null; missing: number } {
  const given = aspectsFor(talking).map((a) => judgement[a.key]);
  const missing = given.filter((v) => !v).length;
  if (given.includes("FAIL")) return { result: "FAIL", missing };
  return { result: missing === 0 ? "PASS" : null, missing };
}
