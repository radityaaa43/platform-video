// Shared by the Approved Claim and Usage Grant pages: validity periods and statuses.
const date = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium" });

/** A validity period as dates only, to follow "Berlaku". An open end (no `until`) reads "tanpa batas waktu" ("no end date"). */
export const formatPeriod = (from: string, until?: string | null) =>
  until ? `${date.format(new Date(from))} sampai ${date.format(new Date(until))}` : `mulai ${date.format(new Date(from))}, tanpa batas waktu`;

/** Indonesian label for the status the API computes for a Claim or Usage Grant. */
export const rightsStatusLabel: Record<string, string> = {
  active: "Berlaku",
  scheduled: "Belum berlaku",
  expired: "Kedaluwarsa",
  revoked: "Dicabut",
};

/** An ISO time as the value of a datetime-local input, in the browser's time zone. */
export function toLocalInput(iso: string): string {
  const d = new Date(iso);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

/** The ISO time a datetime-local value stands for in the browser's time zone, or null when it is empty or invalid. */
export function fromLocalInput(value: FormDataEntryValue | null): string | null {
  const d = new Date(String(value ?? ""));
  return String(value ?? "") && !Number.isNaN(d.getTime()) ? d.toISOString() : null;
}

/** The form's `validFrom` and `validUntil` as ISO times, or null unless both are set and the end is after the start. */
export function readPeriod(form: FormData): { validFrom: string; validUntil: string } | null {
  const validFrom = fromLocalInput(form.get("validFrom"));
  const validUntil = fromLocalInput(form.get("validUntil"));
  return validFrom && validUntil && validFrom < validUntil ? { validFrom, validUntil } : null;
}

export const invalidPeriod = "Isi periode berlaku, dan pastikan tanggal berakhir setelah tanggal mulai.";

/** The StatusBadge tone for each status. */
export const rightsStatusTone = { active: "pass", scheduled: "waiting", expired: "neutral", revoked: "fail" } as const;

export const assetKindLabel: Record<string, string> = { character: "Character (wajah)", voice: "Voice (suara)" };

export const assetKindName: Record<string, string> = { character: "Character", voice: "Voice" };

/** What a Brand route's action answers a rights dialog with. */
export type RightsResult = { ok: true } | { error: string };

/** What the Usage Grant form is answered with: `errors` holds the message of each field that needs attention. */
export type GrantErrors = Partial<Record<"assetId" | "scope" | "validFrom" | "validUntil", string>>;
export type GrantResult = RightsResult | { errors: GrantErrors };
