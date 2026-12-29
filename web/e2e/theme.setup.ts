import { test as setup } from "@playwright/test";

import { themeEnv } from "../playwright.config";
import { adminEmail, bootstrapAdmin, call, picture, seedKatalogEditor, signIn, tone } from "./seed";

// What studio-theme.spec.ts reads from the admin group's specs: the Agency Admin and, as pilot-shape.spec.ts leaves it, the
// Client "Kopi Lereng Nusantara" with Brand "Kopi Pagi". The Agency owns the Voice "Suara Maya", with one version, and the draft Character "Maya". The Editor has Brand Katalog with Rose Lipstick / Rose 02.
setup("the Agency Admin and Client Kopi Lereng Nusantara with Brand Kopi Pagi", async ({ browser }) => {
  await bootstrapAdmin(browser, themeEnv);
  const admin = await signIn(browser, themeEnv, adminEmail);
  const client = await call<{ id: number }>(admin, "POST", "/clients", { data: { name: "Kopi Lereng Nusantara" } });
  await call(admin, "POST", `/clients/${client.id}/brands`, { data: { name: "Kopi Pagi" } });
  const voice = await call<{ id: number }>(admin, "POST", "/agency/voices", { data: { name: "Suara Maya" } });
  await call(admin, "POST", `/agency/voices/${voice.id}/versions`, { multipart: { language: "id-ID", providerVoiceId: "21m00Tcm4TlvDq8ikWAM", file: tone("maya.wav") } });
  await call(admin, "POST", "/agency/characters", { multipart: { name: "Maya", persona: "Perempuan 28 tahun, ramah.", realPerson: "no", file: picture("maya.png", "testsrc=size=512x640") } });
  await seedKatalogEditor(browser, themeEnv);
});
