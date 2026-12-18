import { describe, expect, it } from "vitest";

import { readPeriod } from "@/routes/performance-report-form";

// 02:00 on 15 December in Jakarta, still the 14th in UTC: the report reads days as Jakarta days.
const now = new Date("2026-12-14T19:00:00Z");
const read = (query: string) => readPeriod(new URLSearchParams(query), now);

describe("readPeriod", () => {
  it("defaults to the last 30 days, today included", () => {
    expect(read("")).toEqual({ period: "30d", from: "2026-11-16", to: "2026-12-15" });
  });

  it("reads the presets from the address", () => {
    expect(read("period=7d")).toEqual({ period: "7d", from: "2026-12-09", to: "2026-12-15" });
    expect(read("period=month")).toEqual({ period: "month", from: "2026-12-01", to: "2026-12-15" });
  });

  it("takes a custom range from the address", () => {
    expect(read("period=custom&from=2026-12-01&to=2026-12-10")).toEqual({ period: "custom", from: "2026-12-01", to: "2026-12-10" });
    expect(read("period=custom&from=2026-12-10&to=2026-12-10")).toEqual({ period: "custom", from: "2026-12-10", to: "2026-12-10" });
  });

  it("falls back to 30 days for a period or range that makes no sense", () => {
    const fallback = { period: "30d", from: "2026-11-16", to: "2026-12-15" };
    expect(read("period=forever")).toEqual(fallback);
    expect(read("period=custom")).toEqual(fallback);
    expect(read("period=custom&from=2026-12-10&to=2026-12-01")).toEqual(fallback);
    expect(read("period=custom&from=kemarin&to=2026-12-01")).toEqual(fallback);
    expect(read("period=custom&from=2026-02-30&to=2026-03-01")).toEqual(fallback);
  });
});
