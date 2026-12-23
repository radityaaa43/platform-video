import { qcAspectLabel } from "@/messages";
import type { Verdict } from "@/routes/qc-form";

/** The critical aspects of Final Video QC, in the order a reviewer works through them. `key` is the API's aspect name. */
export const finalAspects = [
  { key: "continuity", label: qcAspectLabel.continuity, hint: "Karakter, produk, pakaian, dan pencahayaan konsisten dari Shot ke Shot." },
  { key: "audio", label: qcAspectLabel.audio, hint: "Suara jelas dan seimbang, tanpa potongan atau noise." },
  { key: "subtitles", label: qcAspectLabel.subtitles, hint: "Teks sama dengan ucapan, terbaca, dan tidak terpotong." },
  { key: "cta", label: qcAspectLabel.cta, hint: "Ajakan bertindak jelas dan benar." },
  { key: "ai_disclosure", label: qcAspectLabel.ai_disclosure, hint: "Penanda konten AI ada dan sesuai aturan kanal." },
  { key: "claims", label: qcAspectLabel.claims, hint: "Ucapan dan teks hanya memuat klaim yang disetujui." },
  { key: "export_spec", label: qcAspectLabel.export_spec, hint: "Rasio 9:16, resolusi, codec, dan durasi sesuai kanal." },
] as const;

export type FinalAspectKey = (typeof finalAspects)[number]["key"];
export type FinalJudgement = Partial<Record<FinalAspectKey, Verdict>>;

/** One FAIL fails the Video Version whatever else passed; a PASS needs all seven judged. `missing` counts the aspects not judged yet. */
export function finalOutcome(judgement: FinalJudgement): { result: Verdict | null; missing: number } {
  const given = finalAspects.map((a) => judgement[a.key]);
  const missing = given.filter((v) => !v).length;
  if (given.includes("FAIL")) return { result: "FAIL", missing };
  return { result: missing === 0 ? "PASS" : null, missing };
}

/** The declared extra assets of an External Finish, one per line as "name | license". A line without both is not an asset. */
export function parseAssets(text: string): { label: string; license: string }[] | null {
  const assets: { label: string; license: string }[] = [];
  for (const line of text.split("\n")) {
    if (!line.trim()) continue;
    const [label, ...rest] = line.split("|");
    const license = rest.join("|").trim();
    if (!label?.trim() || !license) return null;
    assets.push({ label: label.trim(), license });
  }
  return assets;
}
