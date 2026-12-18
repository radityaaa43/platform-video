import { describe, expect, it } from "vitest";

import { fieldValue, metricsErrors, metricValue, readMetrics } from "@/routes/post-form";

const now = new Date("2026-12-14T09:00:00Z");
const form = (entries: Record<string, string>) => {
  const f = new FormData();
  Object.entries({ measuredAt: "2026-12-14T08:00:00Z", ...entries }).forEach(([k, v]) => f.append(k, v));
  return f;
};

describe("readMetrics", () => {
  it("sends an empty field as null and a measured zero as 0", () => {
    expect(readMetrics(form({ views: "1200", likes: "0", comments: "", completion_rate: "45,5" }), now)).toEqual({
      body: {
        measuredAt: "2026-12-14T08:00:00.000Z",
        metrics: { views: 1200, likes: 0, comments: null, shares: null, saves: null, completion_rate: 45.5 },
      },
    });
  });

  it("names every field that is not a whole count or a rate from 0 to 100 with one decimal", () => {
    const read = readMetrics(form({ views: "-1", likes: "2,5", comments: "abc", completion_rate: "100,1", shares: "3", saves: "" }), now);
    expect(read).toHaveProperty("errors");
    expect(Object.keys("errors" in read ? read.errors : {}).sort()).toEqual(["comments", "completion_rate", "likes", "views"]);
    expect("errors" in readMetrics(form({ completion_rate: "12.34" }), now)).toBe(true);
    expect("body" in readMetrics(form({ completion_rate: "100" }), now)).toBe(true);
  });

  it("refuses a measured time that is missing or in the future", () => {
    expect(readMetrics(form({ measuredAt: "" }), now)).toHaveProperty("errors.measuredAt");
    expect(readMetrics(form({ measuredAt: "2026-12-14T10:00:00Z" }), now)).toHaveProperty("errors.measuredAt");
  });
});

describe("metricsErrors", () => {
  it("puts the API's field errors on those fields and anything else on the form", () => {
    expect(Object.keys(metricsErrors({ error: "invalid_input", fields: ["likes", "measuredAt"] }))).toEqual(["likes", "measuredAt"]);
    expect(metricsErrors({ error: "forbidden" })).toHaveProperty("form");
  });
});

describe("number display", () => {
  it("reads a value with a comma and gives an unavailable one an empty field", () => {
    expect(metricValue(45.5)).toBe("45,5");
    expect(metricValue(0)).toBe("0");
    expect(fieldValue(45.5)).toBe("45,5");
    expect(fieldValue(0)).toBe("0");
    expect(fieldValue(null)).toBe("");
  });
});
