import { test as setup } from "@playwright/test";

import { productionEnv } from "../playwright.config";
import { call, recordAccount, seedKatalog } from "./seed";

// What the library group's specs leave for production: Brand Katalog with its Account Manager, Client Viewer and Editor,
// its catalog and locked Character, the two accounts recorded by hand and the Campaign "Peluncuran Serum Rose" as
// workflow-campaign.spec.ts edits it. The QC Reviewer, Brand Approver and Publisher are invited by this group's specs.
setup("Brand Katalog has its people, catalog, accounts and Campaign", async ({ browser }) => {
  setup.setTimeout(120_000);
  const k = await seedKatalog(browser, productionEnv, [
    ["manager@katalog.test", "account_manager"],
    ["viewer@katalog.test", "client_viewer"],
    ["editor@katalog.test", "editor"],
  ]);
  await recordAccount(k, "instagram", "lumbung.oat");
  await recordAccount(k, "tiktok", "lumbung.oat");
  await call(k.manager, "POST", `/brands/${k.brandId}/campaigns`, {
    data: {
      name: "Peluncuran Serum Rose",
      goal: "Perkenalkan serum Rose ke pembeli baru",
      audience: "Perempuan 25-34 tahun di kota besar",
      channels: ["instagram", "tiktok"],
      targetDurationSeconds: 30,
      language: "id",
      tone: "Hangat dan jujur",
      cta: "Beli sekarang di toko resmi",
      deadline: "2027-01-31",
      deliverableTarget: 8,
      defaultCharacterVersionId: k.characterVersionId,
      skuIds: [k.skuId],
    },
  });
});
