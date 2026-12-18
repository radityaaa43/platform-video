import { describe, expect, it } from "vitest";

import { dashboardQuery, dashboardSearch } from "@/lib/dashboard-filter";

describe("dashboardQuery", () => {
  it("reads every filter", () => {
    const q = dashboardQuery(new URLSearchParams("clientId=3&brandId=7&ownerId=2&deadline=2027-02-01&held=true"));
    expect(q).toEqual({ clientId: 3, brandId: 7, ownerId: 2, deadline: "2027-02-01", held: "true" });
  });

  it("leaves out what is absent or invalid", () => {
    expect(dashboardQuery(new URLSearchParams(""))).toEqual({});
    expect(dashboardQuery(new URLSearchParams("clientId=abc&brandId=0&ownerId=-1&deadline=31-01-2027&held=yes"))).toEqual({});
    expect(dashboardQuery(new URLSearchParams("deadline=2027-02-30"))).toEqual({});
    expect(dashboardQuery(new URLSearchParams("deadline=2027-13-45"))).toEqual({});
  });

  it("ignores parameters that are not filters", () => {
    expect(dashboardQuery(new URLSearchParams("page=2&brandId=5"))).toEqual({ brandId: 5 });
  });
});

describe("dashboardSearch", () => {
  it("is empty without filters and carries the valid ones", () => {
    expect(dashboardSearch({})).toBe("");
    expect(dashboardSearch({ clientId: 3, held: "true" })).toBe("?clientId=3&held=true");
  });
});
