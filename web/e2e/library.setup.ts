import { test as setup } from "@playwright/test";

import { libraryEnv } from "../playwright.config";
import { bootstrapAdmin } from "./seed";

setup("the Agency Admin exists and nothing else, as first-agency-admin.spec.ts leaves it", async ({ browser }) => {
  await bootstrapAdmin(browser, libraryEnv);
});
