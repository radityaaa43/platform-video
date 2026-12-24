import { test as setup } from "@playwright/test";

import { characterEnv } from "../playwright.config";
import { adminEmail, bootstrapAdmin, call, invite, signIn } from "./seed";

// What products-skus.spec.ts leaves in the library group: Brand Katalog with its Account Manager and Client Viewer. The Scenes, Voices
// and Characters are made by this group's specs.
setup("Brand Katalog has its Account Manager and Client Viewer", async ({ browser }) => {
  await bootstrapAdmin(browser, characterEnv);
  const admin = await signIn(browser, characterEnv, adminEmail);
  const client = await call<{ id: number }>(admin, "POST", "/clients", { data: { name: "Mitra Katalog" } });
  const { id: brandId } = await call<{ id: number }>(admin, "POST", `/clients/${client.id}/brands`, { data: { name: "Brand Katalog" } });
  await invite(browser, admin, brandId, "manager@katalog.test", "account_manager");
  await invite(browser, admin, brandId, "viewer@katalog.test", "client_viewer");
});
