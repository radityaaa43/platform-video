import { test as setup } from "@playwright/test";

import { themeEnv } from "../playwright.config";
import { adminEmail, bootstrapAdmin, call, signIn } from "./seed";

// What studio-theme.spec.ts reads from the admin group's specs: the Agency Admin and, as pilot-shape.spec.ts leaves it, the
// Client "Kopi Lereng Nusantara" with Brand "Kopi Pagi". The spec seeds the Editor's Brand Katalog itself.
setup("the Agency Admin and Client Kopi Lereng Nusantara with Brand Kopi Pagi", async ({ browser }) => {
  await bootstrapAdmin(browser, themeEnv);
  const admin = await signIn(browser, themeEnv, adminEmail);
  const client = await call<{ id: number }>(admin, "POST", "/clients", { data: { name: "Kopi Lereng Nusantara" } });
  await call(admin, "POST", `/clients/${client.id}/brands`, { data: { name: "Kopi Pagi" } });
});
