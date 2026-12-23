import { expect, test } from "@playwright/test";

import { expectNoAxeViolations } from "./axe";

const password = "correct horse battery";

// Runs after first-agency-admin.spec.ts (files run alphabetically, one worker): the Agency Admin exists.
test("a server 500 says the server could not load the page, and the page can be reloaded", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Email").fill("admin@agency.test");
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);

  await page.route("**/api/v1/brands", (route) => route.fulfill({ status: 500, json: { error: "internal" } }));
  await page.getByRole("link", { name: "Brand saya" }).click();
  await expect(page.getByRole("heading", { name: "Halaman gagal dimuat", level: 1 })).toBeVisible();
  await expect(page.getByText("Server tidak bisa memuat halaman ini. Coba lagi sebentar lagi.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Muat ulang" })).toBeVisible();
  await expectNoAxeViolations(page);
  if (process.env.SHOTS_DIR) await page.screenshot({ path: `${process.env.SHOTS_DIR}/t82-error-500.png`, fullPage: true });
});
