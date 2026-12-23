import type { components } from "@/api/schema";

export type PublicationPackage = components["schemas"]["PublicationPackage"];
export type BrandAccount = components["schemas"]["BrandAccount"];

/** What a route action answers a Publikasi form with. */
export type PackageResult = { ok: true; message: string } | { error: string; field?: "handle" | "localTime" | "postLink" };

export const channelLabel: Record<string, string> = { instagram: "Instagram", tiktok: "TikTok" };
export const captionSourceLabel: Record<PublicationPackage["captionSource"], string> = { none: "Belum ada caption", ai: "Draf AI", editor: "Ditulis Editor" };

/** The account of a package or a schedule: "Instagram @lumbung.oat". Two accounts of a Brand often share their handle. */
export const accountName = (p: { account: { channel: string; handle: string } }) => `${channelLabel[p.account.channel]} @${p.account.handle}`;

export const listFormat = new Intl.ListFormat("id-ID");
/** "Instagram @a, TikTok @a, dan TikTok @b". */
export const accountNames = (packages: Pick<PublicationPackage, "account">[]) => listFormat.format(packages.map(accountName));

/** By channel, then by handle: the order in which the accounts of a video are shown. */
export const byAccount = (a: PublicationPackage, b: PublicationPackage) => a.account.channel.localeCompare(b.account.channel) || a.account.handle.localeCompare(b.account.handle);

/** The page that shows one video with all its accounts, where the Editor submits and the Brand Approver decides. Any package of the video opens it. */
export const reviewLink = (brandId: number, p: PublicationPackage) => `/brands/${brandId}/approvals/${p.id}`;

/** The Variant page's package tab for a package. */
export const packageLink = (brandId: number, p: PublicationPackage) => `/brands/${brandId}/campaigns/${p.variant.campaignId}/storyboards/${p.variant.adId}?variant=${p.variant.id}&tab=paket`;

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

/** Whether a package form says something else than the package saved last. */
export function packageEdited(form: FormData, p: PublicationPackage): boolean {
  const now = readPackage(form, p.durationMs);
  return "error" in now || now.caption !== p.caption.trim() || now.coverMs !== p.coverMs || now.claimIds.length !== p.claims.length || p.claims.some((c) => !now.claimIds.includes(c.id));
}

const expiryFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium" });

/** How an account is shown: its status in words, a tone for the badge, and what to tell the person next. */
export function accountStatus(a: BrandAccount, now: Date = new Date()): { label: string; tone: "pass" | "fail" | "neutral"; note?: string } {
  if (a.mode === "api") {
    const expires = a.tokenExpiresAt ? new Date(a.tokenExpiresAt) : null;
    if (expires && expires <= now) return { label: "Tersambung, lewat API", tone: "fail", note: "Token sudah kedaluwarsa. Hubungkan ulang akun ini." };
    return { label: "Tersambung, lewat API", tone: "pass", note: expires ? `Token berlaku sampai ${expiryFormat.format(expires)}.` : undefined };
  }
  return { label: a.channel === "tiktok" ? "Manual sampai audit TikTok lolos" : "Manual", tone: "neutral" };
}

/** One line on how each channel's accounts stand: "Instagram API tersambung, TikTok manual". */
export function readiness(accounts: BrandAccount[], now: Date = new Date()): string {
  return (["instagram", "tiktok"] as const)
    .flatMap((channel) => {
      const mine = accounts.filter((a) => a.channel === channel);
      if (mine.length === 0) return [];
      const api = mine.filter((a) => a.mode === "api");
      const live = api.filter((a) => accountStatus(a, now).tone !== "fail");
      const label = channelLabel[channel];
      if (live.length < api.length) return [`${label} perlu dihubungkan ulang`];
      if (api.length === 0) return [`${label} manual`];
      return [api.length === mine.length ? `${label} API tersambung` : `${label} sebagian API tersambung`];
    })
    .join(", ");
}

/** Where a video that passes goes, in a sentence: "Video yang lolos QC dan Approval langsung dikirim ke Instagram; TikTok menunggu unggah manual." */
export function publicationSummary(accounts: BrandAccount[], mandate: { autoPublication: boolean; approvalAndQcRequired: boolean }, now: Date = new Date()): string {
  if (accounts.length === 0) return "Belum ada akun media sosial, jadi video yang lolos belum punya tujuan publikasi.";
  const lead = mandate.approvalAndQcRequired ? "Video yang lolos QC dan Approval" : "Video yang lolos Automated QC";
  const instagram = accounts.filter((a) => a.channel === "instagram");
  const api = instagram.filter((a) => a.mode === "api");
  const parts = [];
  if (instagram.length > 0) {
    if (api.length === 0) parts.push("Instagram menunggu unggah manual");
    else if (api.every((a) => accountStatus(a, now).tone === "fail")) parts.push("Instagram perlu dihubungkan ulang");
    else parts.push(mandate.autoPublication ? `${lead} langsung dikirim ke Instagram` : "Publisher menjadwalkan pengiriman ke Instagram");
  }
  if (accounts.some((a) => a.channel === "tiktok")) parts.push("TikTok menunggu unggah manual");
  return `${parts.join("; ")}.`;
}

export const instagramOutcome: Record<string, { error: boolean; text: string }> = {
  connected: { error: false, text: "Akun Instagram tersambung lewat API." },
  denied: { error: true, text: "Anda membatalkan koneksi di Instagram. Tidak ada akun yang berubah." },
  failed: { error: true, text: "Instagram tidak memberi akses yang bisa dipakai, atau nama akunnya tidak valid. Tidak ada akun yang berubah. Coba hubungkan lagi." },
};

export type PublicationIntent = components["schemas"]["PublicationIntent"];

/** Intents that still hold their package version: another cannot be scheduled until one ends or is held, fails or is cancelled. */
const liveStatuses: PublicationIntent["status"][] = ["scheduled", "upload_ready", "sent", "published", "uncertain"];

/** Packages a Publisher can schedule now: submitted, approved (or Approval waived), on a connected Instagram account or a manual TikTok account, with no live intent. */
export function schedulable(packages: PublicationPackage[], intents: PublicationIntent[]): PublicationPackage[] {
  return packages.filter(
    (p) =>
      p.status === "submitted" &&
      ((p.account.channel === "instagram" && p.account.mode === "api") || (p.account.channel === "tiktok" && p.account.mode === "manual")) &&
      (p.approval?.state === "approved" || p.approval?.state === "not_required") &&
      !intents.some((i) => i.packageId === p.id && i.version === p.version && liveStatuses.includes(i.status)),
  );
}

/** Packages of each Variant's newest Video Version, and those of the older Video Versions it superseded. */
export function splitSuperseded(packages: PublicationPackage[]): { current: PublicationPackage[]; previous: PublicationPackage[] } {
  const newest = new Map<number, number>();
  for (const p of packages) newest.set(p.variant.id, Math.max(newest.get(p.variant.id) ?? 0, p.videoVersionNumber));
  const isCurrent = (p: PublicationPackage) => p.videoVersionNumber === newest.get(p.variant.id);
  return { current: packages.filter(isCurrent), previous: packages.filter((p) => !isCurrent(p)) };
}

export const intentStatusNote: Partial<Record<PublicationIntent["status"], string>> = {
  held: "Tidak dikirim karena pemeriksaan terakhir gagal. Perbaiki penyebabnya, lalu jadwalkan lagi.",
  upload_ready: "Belum ada yang tayang. Unduh paketnya, unggah sendiri ke TikTok, lalu catat tautan dan waktu posting sebagai bukti.",
  failed: "Instagram menolak kiriman ini dan tidak ada yang tayang. Coba ulang setelah memeriksa penyebabnya.",
  uncertain: "Hasil kiriman belum diketahui. Studio mencocokkannya dengan Instagram lebih dulu, jadi tidak akan tayang dua kali.",
};

export const invalidProof = "Isi tautan postingan TikTok (https, di tiktok.com) dan waktu posting yang belum lewat.";

/** The proof request for a form: a TikTok link and the time it was posted, which the browser reads in the person's own zone. */
export function readProof(form: FormData, now: Date = new Date()): { postLink: string; postedAt: string } | { error: string } {
  const postLink = String(form.get("postLink") ?? "").trim();
  const posted = new Date(String(form.get("postedAt") ?? ""));
  let host = "";
  try {
    const url = new URL(postLink);
    host = url.protocol === "https:" ? url.hostname : "";
  } catch {
    // not a link
  }
  if (!(host === "tiktok.com" || host.endsWith(".tiktok.com")) || !(posted.getTime() <= now.getTime())) return { error: invalidProof };
  return { postLink, postedAt: posted.toISOString() };
}

export const timeZones = [
  { value: "Asia/Jakarta", label: "WIB (Asia/Jakarta)" },
  { value: "Asia/Makassar", label: "WITA (Asia/Makassar)" },
  { value: "Asia/Jayapura", label: "WIT (Asia/Jayapura)" },
];

export const invalidSchedule = "Pilih package, tanggal dan jam yang belum lewat.";

export const invalidTime = "Pilih tanggal dan jam yang belum lewat.";

/** The time of a schedule form: "YYYY-MM-DDTHH:MM" in an Indonesian zone, in the future. */
export function readTime(form: FormData, now: Date = new Date()): { localTime: string; timeZone: string } | { error: string } {
  const localTime = String(form.get("localTime") ?? "");
  const timeZone = String(form.get("timeZone") ?? "");
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(localTime) || !timeZones.some((z) => z.value === timeZone)) return { error: invalidTime };
  // The instant of that wall-clock time in its zone; the API checks it again against its own clock.
  const instant = Date.parse(`${localTime}:00${zoneOffset[timeZone]}`);
  return instant > now.getTime() ? { localTime, timeZone } : { error: invalidTime };
}

/** The schedule request for a form: a time and a package. */
export function readSchedule(form: FormData, now: Date = new Date()): { packageId: number; localTime: string; timeZone: string } | { error: string } {
  const packageId = Number(form.get("packageId"));
  const time = readTime(form, now);
  if (!Number.isInteger(packageId) || packageId <= 0 || "error" in time) return { error: invalidSchedule };
  return { packageId, ...time };
}

// Indonesia has no daylight saving, so a fixed offset is exact.
const zoneOffset: Record<string, string> = { "Asia/Jakarta": "+07:00", "Asia/Makassar": "+08:00", "Asia/Jayapura": "+09:00" };

const whenFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" });
const wibFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short", timeZone: "Asia/Jakarta" });

/**
 * When an intent goes out, e.g. "15 Des 2026 10.00 WIB": the wall-clock time a Publisher chose, in the zone they chose. An automatic
 * intent is stored in UTC, which no Publisher chose, so it shows the same instant in WIB, the zone the schedule form starts with.
 */
export function localWhen(i: Pick<PublicationIntent, "localTime" | "timeZone" | "scheduledAt">): string {
  const zone = timeZones.find((z) => z.value === i.timeZone);
  if (!zone) return `${wibFormat.format(new Date(i.scheduledAt))} WIB`;
  return `${whenFormat.format(new Date(`${i.localTime}:00Z`))} ${zone.label.split(" ")[0]}`;
}

/** Whether a row says how many times it was sent: only when that is news, i.e. a retry or an API send that did not simply succeed. A manual TikTok upload is never "sent". */
export const showAttempts = (i: PublicationIntent) =>
  i.account.channel !== "tiktok" && (i.attempts.length > 1 || i.attempts.some((a) => a.outcome !== undefined && a.outcome !== "accepted"));

/**
 * Packages Auto Publication could not send, with what a person does about each: approved, no intent for that version, and on an
 * Instagram account that is not connected through the API or whose token has expired. They leave this list once the account is
 * connected, when `schedulable` offers them to a Publisher.
 */
export function autoSkipped(packages: PublicationPackage[], intents: PublicationIntent[], accounts: BrandAccount[], now: Date = new Date()): { pack: PublicationPackage; account: BrandAccount; todo: string }[] {
  return packages.flatMap((pack) => {
    const account = accounts.find((a) => a.id === pack.account.id);
    if (!account || account.channel !== "instagram" || pack.status !== "submitted") return [];
    if (pack.approval?.state !== "approved" && pack.approval?.state !== "not_required") return [];
    if (intents.some((i) => i.packageId === pack.id && i.version === pack.version)) return [];
    const expired = account.mode === "api" && accountStatus(account, now).tone === "fail";
    if (account.mode === "api" && !expired) return [];
    return [{ pack, account, todo: expired ? "Token akun sudah kedaluwarsa. Hubungkan ulang akun ini, lalu jadwalkan package-nya." : "Akun ini belum tersambung lewat API. Hubungkan akun ini, lalu jadwalkan package-nya." }];
  });
}
