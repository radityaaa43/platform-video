/** The critical aspects of Take QC, in the order a reviewer works through them (Workflow V2 Step 12). `key` is the API's aspect name. */
export const aspects = [
  { key: "identity", label: "Identity", hint: "Wajah dan ciri sama dengan Character yang dikunci." },
  { key: "anatomy", label: "Anatomy", hint: "Tangan, jari, dan proporsi tubuh wajar." },
  { key: "contact", label: "Contact", hint: "Kontak fisik dengan produk dan benda masuk akal." },
  { key: "sku_colour_logo", label: "Warna dan logo SKU", hint: "Warna dan logo sama dengan Product Reference Pack." },
  { key: "claims", label: "Claims", hint: "Ucapan dan teks hanya memuat Approved Claim." },
  { key: "rights", label: "Rights", hint: "Hak pakai Character, Voice, dan footage masih berlaku." },
  { key: "lip_sync", label: "Lip-sync", hint: "Gerak bibir mengikuti suara." },
] as const;

/** Lip-sync applies only to a Take of a Talking Shot; for any other Take the aspect is not asked for and not stored. */
export const aspectsFor = (talking: boolean) => aspects.filter((a) => talking || a.key !== "lip_sync");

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
