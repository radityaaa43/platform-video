import { test as setup } from "@playwright/test";

import { campaignEnv } from "../playwright.config";
import { seedKatalog } from "./seed";

// What the library group's specs leave for the campaign group: Brand Katalog with its Account Manager, Client Viewer and
// Editor, its catalog, Scenes, Voice and locked Character "Nadia".
setup("Brand Katalog has its people and catalog", async ({ browser }) => {
  setup.setTimeout(120_000);
  await seedKatalog(browser, campaignEnv, [
    ["manager@katalog.test", "account_manager"],
    ["viewer@katalog.test", "client_viewer"],
    ["editor@katalog.test", "editor"],
  ]);
});
