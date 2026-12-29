import { errorMessage, refusal } from "@/messages";
import type { FieldSpec, FormResult } from "@/routes/library-dialog";

/** The server's size limit for an upload; it checks again. */
const maxBytes = 50 * 1024 * 1024;

/** Library files are never video (except gate evidence), so the shared upload messages need their own wording. */
export const imageMessages: Record<string, string> = {
  no_file: "Pilih gambar terlebih dahulu.",
  unsupported_type: "Jenis berkas tidak didukung. Gunakan gambar PNG atau JPEG.",
};
export const evidenceMessages: Record<string, string> = {
  no_file: "Pilih berkas bukti terlebih dahulu.",
  unsupported_type: "Jenis berkas tidak didukung. Bukti berupa gambar PNG atau JPEG, atau video MP4.",
};
export const audioMessages: Record<string, string> = {
  no_file: "Pilih audio pratinjau terlebih dahulu.",
  unsupported_type: "Jenis berkas tidak didukung. Gunakan audio WAV atau MP3.",
  invalid_input: "Isi bahasa dengan kode seperti id-ID, lalu pilih audio pratinjau.",
};

/** The Indonesian message for a failed file request: on the file field when the file is to blame (or on `field`), else for the whole form. */
export function fileFailure(code: string | undefined, messages: Record<string, string>, field = "file"): FormResult {
  return refusal(code, field, (code && messages[code]) || errorMessage(code));
}

/** The picked file, or the failure to show when there is none or it is over the limit. */
export function pickFile(form: FormData, messages: Record<string, string>): File | FormResult {
  const file = form.get("file");
  if (!(file instanceof File) || file.size === 0) return fileFailure("no_file", messages);
  if (file.size > maxBytes) return fileFailure("file_too_large", messages);
  return file;
}

/** The multipart body the API reads: its text fields first, then the file, where one is optional and none was picked. */
export function uploadBody(text: Record<string, string>, file?: File): FormData {
  const body = new FormData();
  for (const [name, value] of Object.entries(text)) body.set(name, value);
  if (file) body.set("file", file);
  return body;
}

/** The question a master portrait is asked, with no answer preselected, and the note a real person's photo needs (ADR-0014). */
export function consentFields(question: string, hint?: string): FieldSpec[] {
  return [
    { type: "radio", name: "realPerson", label: question, hint, options: [{ value: "yes", label: "Ya" }, { value: "no", label: "Tidak" }] },
    { type: "textarea", name: "licenseNote", label: "Catatan lisensi atau persetujuan", hint: "Wajib diisi jika jawabannya Ya. Paling banyak 1000 karakter." },
  ];
}

/** The answer as the API's text fields, or the failure to show. The server checks again. */
export function readConsent(form: FormData): { text: Record<string, string> } | Extract<FormResult, { error: string }> {
  const realPerson = form.get("realPerson");
  if (realPerson === "no") return { text: { realPerson } };
  if (realPerson !== "yes") return { error: "Pilih Ya atau Tidak.", field: "realPerson" };
  const licenseNote = String(form.get("licenseNote") ?? "").trim();
  if (!licenseNote || [...licenseNote].length > 1000) return { error: "Isi catatan lisensi atau persetujuan, paling banyak 1000 karakter.", field: "licenseNote" };
  return { text: { realPerson, licenseNote } };
}
