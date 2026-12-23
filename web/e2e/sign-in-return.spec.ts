import { expect, test, type Page } from "@playwright/test";
import { join } from "node:path";

import { serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";
import { adminEmail, call, invite, password, signIn as apiSignIn } from "./seed";

// Runs after first-agency-admin.spec.ts (files run alphabetically, one worker): the Agency Admin exists.
const roles = ["account_manager", "editor", "qc_reviewer", "publisher", "brand_approver", "client_viewer"];
const emailOf = (role: string) => `${role.replace("_", "-")}@masuk.test`;

async function signIn(page: Page, email: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
}

test("every role lands on the Dashboard after sign-in, without a 403 on the way", async ({ browser }) => {
  const admin = await apiSignIn(browser, serverEnv, adminEmail);
  const client = await call<{ id: number }>(admin, "POST", "/clients", { data: { name: "Mitra Masuk" } });
  const { id: brandId } = await call<{ id: number }>(admin, "POST", `/clients/${client.id}/brands`, { data: { name: "Brand Masuk" } });
  for (const role of roles) await invite(browser, admin, brandId, emailOf(role), role);
  await admin.page.context().close();

  for (const email of [adminEmail, ...roles.map(emailOf)]) {
    await test.step(email, async () => {
      const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
      const page = await context.newPage();
      const refused: string[] = [];
      page.on("response", (r) => r.status() === 403 && refused.push(r.url()));
      await page.goto("/");
      await signIn(page, email);
      await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
      await expect(page).toHaveURL(/\/dashboard$/);
      expect(refused).toEqual([]);
      await context.close();
    });
  }
});

for (const theme of ["light", "dark"] as const) {
  for (const width of [1440, 390]) {
    test(`an ended session is explained and sign-in returns to the page, ${theme} theme, ${width} px`, async ({ browser }) => {
      const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", colorScheme: theme, viewport: { width, height: 844 } });
      const page = await context.newPage();
      await page.goto("/login?next=//evil.example/brands");
      await signIn(page, emailOf("client_viewer"));
      await expect(page).toHaveURL(`${serverEnv.PUBLIC_URL}/dashboard`);

      await context.clearCookies(); // what the server's idle limit does to a browser left open
      await page.goto("/search?q=masuk");
      await expect(page.getByText("Sesi Anda sudah berakhir. Masuk lagi untuk melanjutkan.")).toBeVisible();
      await expectNoAxeViolations(page);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
      if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `sign-in-expired-${theme}-${width}.png`) });

      await signIn(page, emailOf("client_viewer"));
      await expect(page).toHaveURL(/\/search\?q=masuk$/);
      await context.close();
    });
  }
}
