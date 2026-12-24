import { test as setup } from "@playwright/test";

import { layoutEnv } from "../playwright.config";
import { finishedVideo, lockedAd, recordAccount, seedKatalog, serumRose, signIn } from "./seed";

// What the publication group's specs leave for the layout group: Variant 1 of Brand Katalog's Ad has two Video Versions with packages, so
// the older ones are superseded; Variant 2 is locked and Variant 3 a draft.
setup("Variant 1 has two Video Versions with packages", async ({ browser }) => {
  setup.setTimeout(120_000);
  const k = await seedKatalog(browser, layoutEnv, [
    ["manager@katalog.test", "account_manager"],
    ["editor@katalog.test", "editor"],
    ["qc@katalog.test", "qc_reviewer"],
  ]);
  await recordAccount(k, "instagram", "lumbung.oat");
  await recordAccount(k, "tiktok", "lumbung.oat");
  const editor = await signIn(browser, layoutEnv, "editor@katalog.test");
  const qc = await signIn(browser, layoutEnv, "qc@katalog.test");
  const [variant1] = await lockedAd(editor, k.brandId, await serumRose(k));
  for (let n = 0; n < 2; n++) await finishedVideo(editor, qc, k.brandId, variant1!);
});
