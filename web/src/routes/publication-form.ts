import type { components } from "@/api/schema";

export type PublicationPackage = components["schemas"]["PublicationPackage"];
export type BrandAccount = components["schemas"]["BrandAccount"];

/** What a route action answers a Publikasi form with. */
export type PackageResult = { ok: true; message: string } | { error: string };

export const channelLabel: Record<string, string> = { instagram: "Instagram", tiktok: "TikTok" };
export const statusLabel: Record<PublicationPackage["status"], string> = { draft: "Draf", submitted: "Diajukan" };
export const captionSourceLabel: Record<PublicationPackage["captionSource"], string> = { none: "Belum ada caption", ai: "Draf AI", editor: "Ditulis Editor" };

export const maxCaption = 2200;
export const maxHandle = 100;
export const invalidCaption = `Caption paling banyak ${maxCaption} karakter.`;
export const invalidCover = "Isi detik cover dengan angka dari 0 sampai durasi video.";
export const invalidHandle = `Isi nama akun, paling banyak ${maxHandle} karakter.`;

/** "@lumbung.oat" and "lumbung.oat" are the same account. */
export const accountHandle = (raw: string) => raw.trim().replace(/^@+/, "");

/** The cover frame in milliseconds for a number of seconds typed in a form, or null when it is not within the video. */
export function coverMsFrom(seconds: string, durationMs: number): number | null {
  const text = seconds.trim().replace(",", ".");
  if (!/^\d+(\.\d+)?$/.test(text)) return null;
  const ms = Math.round(Number(text) * 1000);
  return ms <= durationMs ? ms : null;
}

/** The cover frame as seconds for a form field: "1.5", never "1.500". */
export const coverSeconds = (ms: number) => String(ms / 1000);

/** The edit request for a package form, or an Indonesian message saying what to fix. */
export function readPackage(form: FormData, durationMs: number): { caption: string; claimIds: number[]; coverMs: number } | { error: string } {
  const caption = String(form.get("caption") ?? "").trim();
  if ([...caption].length > maxCaption) return { error: invalidCaption };
  const coverMs = coverMsFrom(String(form.get("coverSeconds") ?? ""), durationMs);
  if (coverMs === null) return { error: invalidCover };
  return { caption, claimIds: form.getAll("claimId").map(Number), coverMs };
}
