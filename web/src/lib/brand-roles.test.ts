import { describe, expect, it } from "vitest";

import { isReadOnlyRole } from "@/lib/brand-roles";

describe("isReadOnlyRole", () => {
  it("is true for a Client Viewer, a Brand Approver, or both", () => {
    expect(isReadOnlyRole(["client_viewer"])).toBe(true);
    expect(isReadOnlyRole(["brand_approver"])).toBe(true);
    expect(isReadOnlyRole(["brand_approver", "client_viewer"])).toBe(true);
  });

  it("is false once any working role is held, or when no role is held", () => {
    expect(isReadOnlyRole(["client_viewer", "editor"])).toBe(false);
    expect(isReadOnlyRole(["qc_reviewer"])).toBe(false);
    expect(isReadOnlyRole([])).toBe(false);
  });
});
