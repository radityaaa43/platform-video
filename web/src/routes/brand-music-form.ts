import type { FormResult } from "@/routes/library-dialog";
import { fileFailure, pickFile } from "@/routes/library-upload";
import { invalidPeriod, readPeriod } from "@/routes/rights-format";

/** The server's limit for a licence note, in characters; it checks again. */
export const maxLicense = 1000;

export const musicMessages: Record<string, string> = {
  no_file: "Pilih berkas musik terlebih dahulu.",
  unsupported_type: "Jenis berkas tidak didukung. Gunakan audio WAV atau MP3.",
};

export const invalidLicense = `Isi catatan lisensi musik ini, paling banyak ${maxLicense} karakter.`;

export type MusicUpload = { license: string; validFrom: string; validUntil: string; file: File };

/** The music form's licence note, period and file, or the failure to show on the field at fault. */
export function readMusic(form: FormData): MusicUpload | FormResult {
  const license = String(form.get("license") ?? "").trim();
  if (!license || [...license].length > maxLicense) return { error: invalidLicense, field: "license" };
  const period = readPeriod(form);
  if (!period) return { error: invalidPeriod, field: "validFrom" };
  const file = pickFile(form, musicMessages);
  if (!(file instanceof File)) return file;
  return { license, ...period, file };
}

/** The Indonesian message for a refused upload: invalid_input is the note or the period, anything else the file. */
export const musicFailure = (code: string | undefined): FormResult =>
  code === "invalid_input" ? { error: `${invalidLicense} ${invalidPeriod}`, field: "license" } : fileFailure(code, musicMessages);

/** Whether a track's licence covers `now`: the newest track that does is the one assembly mixes. */
export function musicStatus(track: { validFrom: string; validUntil: string }, now: Date): "active" | "scheduled" | "expired" {
  if (now < new Date(track.validFrom)) return "scheduled";
  return now < new Date(track.validUntil) ? "active" : "expired";
}
