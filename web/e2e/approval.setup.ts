import { test as setup } from "@playwright/test";

import { approvalEnv } from "../playwright.config";
import { call, finishedVideo, lockedAd, recordAccount, seedKatalog, serumRose, signIn } from "./seed";

// What the video group leaves for the approval group: Brand Katalog with its people (the Brand Approver not yet authorized by the mandate),
// an Approved Claim, its two accounts recorded by hand and a Video Version of Variant 1 that cites the claim and passed Final Video QC,
// so each account has a draft package.
setup("Brand Katalog has a draft package per account", async ({ browser }) => {
  setup.setTimeout(120_000);
  const k = await seedKatalog(browser, approvalEnv, [
    ["manager@katalog.test", "account_manager"],
    ["viewer@katalog.test", "client_viewer"],
    ["editor@katalog.test", "editor"],
    ["qc@katalog.test", "qc_reviewer"],
    ["approver@katalog.test", "brand_approver"],
  ]);
  await recordAccount(k, "instagram", "lumbung.oat");
  await recordAccount(k, "tiktok", "lumbung.oat");
  const claim = await call<{ id: number }>(k.manager, "POST", `/brands/${k.brandId}/claims`, {
    data: { text: "Kulit terasa lembap 24 jam", sources: ["Dokumen uji BPOM 2026"], scope: { kind: "brand", productIds: [], skuIds: [] }, validFrom: "2026-01-01T00:00:00Z", validUntil: "2030-01-01T00:00:00Z" },
  });
  const editor = await signIn(browser, approvalEnv, "editor@katalog.test");
  const [variant1] = await lockedAd(editor, k.brandId, await serumRose(k));
  await finishedVideo(editor, await signIn(browser, approvalEnv, "qc@katalog.test"), k.brandId, variant1!, [claim.id]);
});
