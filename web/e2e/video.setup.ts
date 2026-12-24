import { test as setup } from "@playwright/test";

import { seedEnv } from "../playwright.config";
import { lockedAd, produce, recordAccount, seedKatalog, serumRose, signIn } from "./seed";

// What the production group leaves for the video, cost, regeneration and takes groups: Brand Katalog with its people (the Brand Approver not yet authorized by
// the mandate, as workflow-viewer-roles.spec.ts invites it), its two accounts recorded by hand, the Campaign and the Ad
// "Serum Rose lembap 14 hari" with Variants 1 and 2 locked and produced: every keyframe still passed QC, every Shot has a video Take.
setup("Brand Katalog has its people, accounts and the locked, produced Ad", async ({ browser }) => {
  setup.setTimeout(180_000);
  const env = seedEnv(setup.info().project.name);
  const k = await seedKatalog(browser, env, [
    ["manager@katalog.test", "account_manager"],
    ["viewer@katalog.test", "client_viewer"],
    ["editor@katalog.test", "editor"],
    ["qc@katalog.test", "qc_reviewer"],
    ["approver@katalog.test", "brand_approver"],
  ]);
  await recordAccount(k, "instagram", "lumbung.oat");
  await recordAccount(k, "tiktok", "lumbung.oat");
  const editor = await signIn(browser, env, "editor@katalog.test");
  const versions = await lockedAd(editor, k.brandId, await serumRose(k));
  await produce(editor, await signIn(browser, env, "qc@katalog.test"), k.brandId, versions);
});
