import { test as setup } from "@playwright/test";

import { seedEnv } from "../playwright.config";
import { recordAccount, seedKatalog, serumRose } from "./seed";

// What the library group's specs leave for the production and overview groups: Brand Katalog with its Account Manager, Client Viewer and Editor,
// its catalog and locked Character, the two accounts recorded by hand and the Campaign "Peluncuran Serum Rose" as
// workflow-campaign.spec.ts edits it. The QC Reviewer is invited by this group's specs.
setup("Brand Katalog has its people, catalog, accounts and Campaign", async ({ browser }) => {
  setup.setTimeout(120_000);
  const env = seedEnv(setup.info().project.name);
  const k = await seedKatalog(browser, env, [
    ["manager@katalog.test", "account_manager"],
    ["viewer@katalog.test", "client_viewer"],
    ["editor@katalog.test", "editor"],
  ]);
  await recordAccount(k, "instagram", "lumbung.oat");
  await recordAccount(k, "tiktok", "lumbung.oat");
  await serumRose(k);
});
