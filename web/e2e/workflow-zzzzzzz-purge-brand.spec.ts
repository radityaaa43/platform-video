import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { shellEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Purge of a whole Brand (#171). It runs after the Video Version Purge spec (files run alphabetically, one worker). It makes its own Client
// and Brand with one Scene, so no other spec of the chain loses its media. The rules behind the dialog (authorization, Agency assets, files
// removed, re-run) are proved at the API seam (internal/api/purge_brand_test.go).
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const brandName = "Brand Purge Uji";

const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-purge-brand-"));
const scene = join(fixtures, "dapur.png");
execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=640x360", "-frames:v", "1", scene]);

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t171-<name>.png there. The app scrolls inside its own panel, so the window is made tall for the shot. */
async function shot(page: Page, name: string, height = 1400) {
  if (!process.env.SHOTS_DIR) return;
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t171-${name}.png`) });
  await page.setViewportSize(size);
}

test("an Agency Admin purges a whole Brand: the dialog asks for its name, then its media shows as Purged", async ({ browser }) => {
  test.setTimeout(180_000);
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: { width: 1440, height: 900 } });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(adminEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);

  // The set-up goes through the API: the page under test is the Brand settings.
  const { csrfToken } = (await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string };
  const headers = { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": csrfToken };
  const client = (await (await page.request.post("/api/v1/clients", { headers, data: { name: "Klien Purge Uji" } })).json()) as { id: number };
  const brand = (await (await page.request.post(`/api/v1/clients/${client.id}/brands`, { headers, data: { name: brandName } })).json()) as { id: number };
  expect((await page.request.post(`/api/v1/brands/${brand.id}/assignments`, { headers, data: { email: adminEmail, role: "editor" } })).status()).toBe(204);
  const added = await page.request.post(`/api/v1/brands/${brand.id}/scenes`, {
    headers,
    multipart: { name: "Dapur", file: { name: "dapur.png", mimeType: "image/png", buffer: readFileSync(scene) } },
  });
  expect(added.status()).toBe(201);

  const dialog = page.getByRole("dialog");
  const confirm = dialog.getByRole("button", { name: "Hapus permanen", exact: true });
  const typed = dialog.getByLabel(`Ketik "${brandName}" untuk mengonfirmasi`);

  await test.step("the dialog names the Brand, says it cannot be undone and keeps the button off until the exact name is typed", async () => {
    await page.goto(`/brands/${brand.id}/settings`);
    await expect(page.getByRole("heading", { name: "Hapus permanen media" })).toBeVisible();
    await page.getByRole("button", { name: "Hapus permanen Brand", exact: true }).click();
    await expect(dialog.getByRole("heading", { name: `Hapus permanen ${brandName}?` })).toBeVisible();
    await expect(dialog).toContainText("tidak bisa dibatalkan");
    await expect(dialog).toContainText("Character dan Voice milik Agency tidak ikut dihapus");
    await expect(typed).toBeEnabled(); // the preview has loaded
    await expect(dialog.getByText("1 versi Scene")).toBeVisible();
    await expect(confirm).toBeDisabled();
    await typed.fill(brandName.toLowerCase()); // a near match does not count
    await expect(confirm).toBeDisabled();
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "dialog-1440");
    await dialog.getByRole("button", { name: "Batal" }).click();
    await expect(dialog).toBeHidden();
  });

  await test.step("on a phone, the typed name purges the Brand and the Scene shows as Purged", async () => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.getByRole("button", { name: "Hapus permanen Brand", exact: true }).click();
    await expect(typed).toBeEnabled();
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "dialog-390");
    await typed.fill(brandName);
    await expect(confirm).toBeEnabled();
    await confirm.click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("status").filter({ hasText: "Media sudah dihapus permanen." })).toBeVisible();
    await expectNoHorizontalOverflow(page);
    await shot(page, "purged-settings-390");

    await page.goto(`/brands/${brand.id}/scenes`);
    await expect(page.getByText("Media sudah dihapus permanen", { exact: true }).first()).toBeVisible();
    await expect(page.getByRole("img", { name: /Gambar Scene Dapur/ })).toHaveCount(0);
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "purged-scenes-390");
  });

  await test.step("on a desktop, the same page reads the same after a reload", async () => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.reload();
    await expect(page.getByText("Media sudah dihapus permanen", { exact: true }).first()).toBeVisible();
    await expectNoAxeViolations(page);
    await shot(page, "purged-scenes-1440");
  });
  await context.close();
});
