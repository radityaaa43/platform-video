import { renderToStaticMarkup } from "react-dom/server";
import { createMemoryRouter, RouterProvider } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { keep } from "@/lib/unsaved-work";
import { BrandSettingsPage } from "@/routes/brand-settings";

const stored = new Map<string, string>();
vi.stubGlobal("sessionStorage", { getItem: (k: string) => stored.get(k) ?? null, setItem: (k: string, v: string) => stored.set(k, v) });

const ana = { id: 1, email: "ana@merek.test" };
const budi = { id: 2, email: "budi@agency.test" };
const mandate = {
  brand: { id: 7, clientId: 3, name: "Kopi Pagi" },
  canManage: true,
  accountManagers: ["am@agency.test"],
  candidates: { brandApprovers: [ana], publishers: [budi] },
  version: {
    version: 3,
    createdAt: "2026-12-23T00:00:00Z",
    createdBy: "am@agency.test",
    approvalAndQcRequired: true,
    approvalPolicy: "any",
    segregationOfDuties: false,
    autoPublication: false,
    generationLimit: { stillsMin: 2, stillsMax: 4, talkingTakes: 2, actionCorrectionRounds: 2 },
    brandApprovers: [ana],
    publishers: [budi],
  },
};

/** The fields the form would post for this person, in form order. */
function fields(email: string) {
  const router = createMemoryRouter(
    [{ id: "app", path: "/", loader: () => null, children: [{ id: "settings", path: "settings", loader: () => null, Component: BrandSettingsPage }] }],
    { initialEntries: ["/settings"], hydrationData: { loaderData: { app: { user: { email, agencyRole: "account_manager" }, brands: [] }, settings: mandate } } },
  );
  const html = renderToStaticMarkup(<RouterProvider router={router} />);
  const inputs = [...html.matchAll(/<input[^>]*>/g)].map(([tag]) => [/ name="([^"]*)"/.exec(tag)?.[1], / value="([^"]*)"/.exec(tag)?.[1]]);
  return { restored: html.includes("Isian Anda dipulihkan"), posted: Object.fromEntries(inputs.filter(([name]) => name)) as Record<string, string> };
}

describe("Brand settings after a session that ended", () => {
  beforeEach(() => {
    stored.clear();
    const typed = "actionCorrectionRounds=5&approvalAndQcRequired=true&approvalPolicy=all&autoPublication=true&baseVersion=2&brandApproverIds=1&segregationOfDuties=true&stillsMax=6&stillsMin=1&talkingTakes=9";
    keep({ email: "am@agency.test", item: "mandate:7" }, "baseVersion=2", typed);
  });

  it("show what the person had chosen, still based on the version they saw", () => {
    const { restored, posted } = fields("am@agency.test");
    expect(restored).toBe(true);
    expect(posted).toEqual({
      baseVersion: "2",
      approvalAndQcRequired: "true",
      approvalPolicy: "all",
      segregationOfDuties: "true",
      autoPublication: "true",
      brandApproverIds: "1",
      stillsMin: "1",
      stillsMax: "6",
      talkingTakes: "9",
      actionCorrectionRounds: "5",
    });
  });

  it("show another person the version in force", () => {
    const { restored, posted } = fields("lain@agency.test");
    expect(restored).toBe(false);
    expect(posted).toMatchObject({ baseVersion: "3", approvalPolicy: "any", talkingTakes: "2", publisherIds: "2" });
  });
});
