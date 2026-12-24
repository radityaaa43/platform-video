import { test as setup } from "@playwright/test";

import { seedEnv } from "../playwright.config";
import { adminEmail, bootstrapAdmin, call, invite, signIn, tone } from "./seed";

// What the library group's specs leave: Brand Katalog with its Account Manager and Client Viewer (products-skus.spec.ts), and the Agency's
// Voice "Suara Agency" (rights.spec.ts). The Brand's Scenes, Voices and Characters are made by this group's specs.
setup("Brand Katalog has its Account Manager and Client Viewer, and the Agency has a Voice", async ({ browser }) => {
  const env = seedEnv(setup.info().project.name);
  await bootstrapAdmin(browser, env);
  const admin = await signIn(browser, env, adminEmail);
  const client = await call<{ id: number }>(admin, "POST", "/clients", { data: { name: "Mitra Katalog" } });
  const { id: brandId } = await call<{ id: number }>(admin, "POST", `/clients/${client.id}/brands`, { data: { name: "Brand Katalog" } });
  await invite(browser, admin, brandId, "manager@katalog.test", "account_manager");
  await invite(browser, admin, brandId, "viewer@katalog.test", "client_viewer");
  const voice = await call<{ id: number }>(admin, "POST", "/agency/voices", { data: { name: "Suara Agency" } });
  await call(admin, "POST", `/agency/voices/${voice.id}/versions`, { multipart: { language: "id-ID", providerVoiceId: "21m00Tcm4TlvDq8ikWAM", file: tone("agency.wav") } });
});
