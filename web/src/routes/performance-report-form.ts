import type { components } from "@/api/schema";

export type PerformanceReport = components["schemas"]["PerformanceReport"];
export type Period = "7d" | "30d" | "month" | "custom";

export const periodLabel: Record<Period, string> = { "7d": "7 hari", "30d": "30 hari", month: "Bulan ini", custom: "Rentang kustom" };

const day = /^\d{4}-\d{2}-\d{2}$/;
const real = (s: string) => day.test(s) && new Date(`${s}T00:00:00Z`).toISOString().slice(0, 10) === s; // refuses 2026-02-30
const shift = (s: string, days: number) => new Date(Date.parse(`${s}T00:00:00Z`) + days * 86_400_000).toISOString().slice(0, 10);

/** Today's date as the API reads it: a Jakarta calendar day, whatever zone the browser is in. */
const today = (now: Date) => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(now);

/**
 * The period the address asks for: `period` is a preset (7d, 30d, month) or custom with `from` and `to` (YYYY-MM-DD). A preset ends today.
 * Anything that makes no sense reads as the default, the last 30 days.
 */
export function readPeriod(params: URLSearchParams, now: Date = new Date()): { period: Period; from: string; to: string } {
  const to = today(now);
  const from = params.get("from") ?? "";
  const until = params.get("to") ?? "";
  switch (params.get("period")) {
    case "7d":
      return { period: "7d", from: shift(to, -6), to };
    case "month":
      return { period: "month", from: `${to.slice(0, 8)}01`, to };
    case "custom":
      if (real(from) && real(until) && from <= until) return { period: "custom", from, to: until };
  }
  return { period: "30d", from: shift(to, -29), to };
}
