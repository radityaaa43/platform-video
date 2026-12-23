import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { missingSelections, SelectInMandate, UnselectedNotice, type BrandMandate } from "./mandate-selection";

const ana = { id: 1, email: "ana@merek.test" };
const budi = { id: 2, email: "budi@agency.test" };
const version = {
  version: 2,
  createdAt: "2026-12-23T00:00:00Z",
  createdBy: "am@agency.test",
  approvalAndQcRequired: true,
  approvalPolicy: "any",
  segregationOfDuties: false,
  autoPublication: false,
  generationLimit: { stillsMin: 2, stillsMax: 4, talkingTakes: 2, actionCorrectionRounds: 2 },
  brandApprovers: [ana],
  publishers: [budi],
} satisfies BrandMandate["version"];
const mandate = (over: Partial<BrandMandate["version"]>, people: Partial<BrandMandate> = {}): BrandMandate => ({
  brand: { id: 7, clientId: 3, name: "Kopi Pagi" },
  canManage: true,
  accountManagers: ["am@agency.test"],
  candidates: { brandApprovers: [ana], publishers: [budi] },
  version: { ...version, ...over },
  ...people,
});

describe("missingSelections", () => {
  it("names no role while both have someone selected", () => {
    expect(missingSelections(mandate({}))).toEqual([]);
  });

  it("names the Brand Approver only while approval is required, and the Publisher always", () => {
    expect(missingSelections(mandate({ brandApprovers: [], publishers: [] }))).toEqual(["brand_approver", "publisher"]);
    expect(missingSelections(mandate({ approvalAndQcRequired: false, brandApprovers: [], publishers: [] }))).toEqual(["publisher"]);
  });

  it("does not count someone who lost the role, for the Account Manager who sees the candidates", () => {
    expect(missingSelections(mandate({}, { candidates: { brandApprovers: [], publishers: [budi] } }))).toEqual(["brand_approver"]);
    expect(missingSelections(mandate({}, { canManage: false, candidates: { brandApprovers: [], publishers: [] } }))).toEqual([]);
  });
});

describe("SelectInMandate", () => {
  const render = (role: string, canManage = true) => renderToStaticMarkup(<SelectInMandate id="x" role={role} canManage={canManage} />);

  it("offers the selection, unticked, for the two roles the rules name people for", () => {
    for (const role of ["brand_approver", "publisher"]) {
      expect(render(role)).toContain("Pilih juga di Aturan persetujuan Brand");
      expect(render(role)).toContain('aria-checked="false"');
    }
  });

  it("offers nothing for another role, or to someone who may not manage the rules", () => {
    expect(render("editor")).toBe("");
    expect(render("publisher", false)).toBe("");
  });
});

describe("UnselectedNotice", () => {
  it("says why and names the Account Managers to contact", () => {
    const html = renderToStaticMarkup(<UnselectedNotice role="brand_approver" accountManagers={["am@agency.test", "am2@agency.test"]} />);
    expect(html).toContain("Anda belum dipilih sebagai Brand Approver");
    expect(html).toContain("am@agency.test, am2@agency.test");
  });

  it("points to the Agency Admin when the Brand has no Account Manager", () => {
    expect(renderToStaticMarkup(<UnselectedNotice role="publisher" accountManagers={[]} />)).toContain("Hubungi Agency Admin");
  });
});
