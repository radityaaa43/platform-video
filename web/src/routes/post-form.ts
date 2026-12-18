import type { components } from "@/api/schema";
import { errorMessage } from "@/messages";

export type Post = components["schemas"]["Post"];
export type Metric = Post["metrics"][number]["metric"];

export const metrics: Metric[] = ["views", "likes", "comments", "shares", "saves", "completion_rate"];

export const metricLabel: Record<Metric, string> = {
  views: "Views",
  likes: "Likes",
  comments: "Comments",
  shares: "Shares",
  saves: "Saves",
  completion_rate: "Completion rate (%)",
};

/** What the metric form's route action answers with: saved, or a message per field (`form` for one that fits no field). */
export type MetricsResult = { ok: true } | { errors: Partial<Record<Metric | "measuredAt" | "form", string>> };

const invalidCount = "Isi bilangan bulat 0 atau lebih, atau kosongkan jika belum diketahui.";
const invalidRate = "Isi angka 0 sampai 100 dengan paling banyak satu desimal, atau kosongkan jika belum diketahui.";
const invalidTime = "Isi waktu pengukuran yang sudah lewat.";
const fieldMessages: Record<string, string> = { ...Object.fromEntries(metrics.map((m) => [m, m === "completion_rate" ? invalidRate : invalidCount])), measuredAt: invalidTime };

/**
 * The request for a metric form. An empty field is sent as null ("not yet available", which is not 0); a comma is accepted as the
 * decimal mark. The browser reads the time in the person's own zone.
 */
export function readMetrics(form: FormData, now: Date = new Date()): { body: { measuredAt: string; metrics: Record<string, number | null> } } | { errors: Extract<MetricsResult, { errors: unknown }>["errors"] } {
  const errors: Extract<MetricsResult, { errors: unknown }>["errors"] = {};
  const measured = new Date(String(form.get("measuredAt") ?? ""));
  if (!(measured.getTime() <= now.getTime())) errors.measuredAt = invalidTime;
  const values: Record<string, number | null> = {};
  for (const m of metrics) {
    const raw = String(form.get(m) ?? "").trim().replace(",", ".");
    if (raw === "") values[m] = null;
    else if (m === "completion_rate" ? /^\d{1,3}(\.\d)?$/.test(raw) && Number(raw) <= 100 : /^\d{1,12}$/.test(raw)) values[m] = Number(raw);
    else errors[m] = fieldMessages[m];
  }
  if (Object.keys(errors).length > 0) return { errors };
  return { body: { measuredAt: measured.toISOString(), metrics: values } };
}

/** The errors for an API refusal: a message per field it names, else one for the form. */
export function metricsErrors(error: { error: string; fields?: string[] }): Extract<MetricsResult, { errors: unknown }>["errors"] {
  const named = (error.fields ?? []).filter((f) => f in fieldMessages);
  if (error.error === "invalid_input" && named.length > 0) return Object.fromEntries(named.map((f) => [f, fieldMessages[f]]));
  return { form: errorMessage(error.error) };
}

/** A number as people read it here: a comma for decimals. */
export const metricValue = (value: number) => new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 }).format(value);

/** The value to put back in a form field for a reading: empty when it is not yet available. */
export const fieldValue = (value: number | null | undefined) => (value == null ? "" : String(value).replace(".", ","));
