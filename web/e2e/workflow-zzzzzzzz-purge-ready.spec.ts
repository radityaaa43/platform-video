import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { shellEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// The "Siap dihapus permanen" (due for a Purge) list (#172). It runs after the Brand Purge spec (files run alphabetically, one worker). It makes its own Client, whose
// Retention Policy ended long ago, and Brand with one Scene, so no other spec of the chain loses its media. Eligibility and the deadline
// rules are proved at the API seam (internal/api/purge_ready_test.go); the Video Version group is drawn from a stubbed answer, because a
// Video Version whose first Post is five days old cannot be made here.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const brandName = "Brand Siap Purge Uji";

const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-purge-ready-"));
const scene = join(fixtures, "dapur.png");
execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=640x360", "-frames:v", "1", scene]);

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t172-<name>.png there. The app scrolls inside its own panel, so the window is made tall for the shot. */
async function shot(page: Page, name: string, height = 1400) {
  if (!process.env.SHOTS_DIR) return;
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t172-${name}.png`) });
  await page.setViewportSize(size);
}

test("an Agency Admin sees what is due for a Purge and Purges a Brand from its row", async ({ browser }) => {
  test.setTimeout(180_000);
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: { width: 1440, height: 900 } });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(adminEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);

  // The set-up goes through the API: the page under test is the list.
  const { csrfToken } = (await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string };
  const headers = { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": csrfToken };
  const client = (await (await page.request.post("/api/v1/clients", { headers, data: { name: "Klien Siap Purge Uji" } })).json()) as { id: number };
  expect((await page.request.patch(`/api/v1/clients/${client.id}`, { headers, data: { contractEndDate: "2020-01-31", retentionMonths: 12 } })).status()).toBe(200);
  const brand = (await (await page.request.post(`/api/v1/clients/${client.id}/brands`, { headers, data: { name: brandName } })).json()) as { id: number };
  expect((await page.request.post(`/api/v1/brands/${brand.id}/assignments`, { headers, data: { email: adminEmail, role: "editor" } })).status()).toBe(204);
  const added = await page.request.post(`/api/v1/brands/${brand.id}/scenes`, {
    headers,
    multipart: { name: "Dapur", file: { name: "dapur.png", mimeType: "image/png", buffer: readFileSync(scene) } },
  });
  expect(added.status()).toBe(201);

  const dialog = page.getByRole("dialog");
  const row = page.getByRole("row").filter({ hasText: brandName });

  await test.step("the navigation leads to the list, which names the Brand and when its retention ended", async () => {
    await page.goto("/dashboard");
    await page.getByRole("navigation", { name: "Navigasi utama" }).getByRole("link", { name: "Siap dihapus permanen" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Siap dihapus permanen" })).toBeVisible();
    await expect(row).toContainText("Klien Siap Purge Uji");
    await expect(row).toContainText("Masa retensi berakhir 31 Januari 2021");
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "list-1440");
  });

  await test.step("on a phone, the row's Purge opens the Brand confirmation and the typed name removes the row", async () => {
    await page.setViewportSize({ width: 390, height: 844 });
    await expectNoHorizontalOverflow(page);
    await shot(page, "list-390");
    await row.getByRole("button", { name: `Hapus permanen Brand ${brandName}` }).click();
    await expect(dialog.getByRole("heading", { name: `Hapus permanen ${brandName}?` })).toBeVisible();
    const typed = dialog.getByLabel(`Ketik "${brandName}" untuk mengonfirmasi`);
    await expect(typed).toBeEnabled();
    await expectNoAxeViolations(page);
    await typed.fill(brandName);
    await dialog.getByRole("button", { name: "Hapus permanen", exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(row).toHaveCount(0);
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
  });

  await test.step("a Video Version near or past its Purge Deadline is listed with its reason", async () => {
    await page.route("**/api/v1/purge-ready", (route) =>
      route.fulfill({
        json: {
          brands: [],
          videoVersions: [
            { brandId: brand.id, brandName, clientName: "Klien Siap Purge Uji", videoVersionId: 901, version: 3, reason: "day_5", purgeDeadline: "2026-12-21T08:45:00Z" },
            { brandId: brand.id, brandName, clientName: "Klien Siap Purge Uji", videoVersionId: 902, version: 4, reason: "overdue", purgeDeadline: "2026-12-14T08:45:00Z" },
          ],
        },
      }),
    );
    await page.goto("/purge-ready");
    await expect(page.getByRole("row").filter({ hasText: "Video Version 3" })).toContainText("Mendekati batas");
    await expect(page.getByRole("row").filter({ hasText: "Video Version 4" })).toContainText("Lewat batas");
    await expect(page.getByRole("button", { name: `Hapus permanen Video Version 3 ${brandName}` })).toBeVisible();
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "deadline-390");
    await page.setViewportSize({ width: 1440, height: 900 });
    await shot(page, "deadline-1440");
  });

  await test.step("with nothing due the page says so", async () => {
    await page.unroute("**/api/v1/purge-ready");
    await page.route("**/api/v1/purge-ready", (route) => route.fulfill({ json: { brands: [], videoVersions: [] } }));
    await page.goto("/purge-ready");
    await expect(page.getByText("Belum ada yang siap dihapus permanen")).toBeVisible();
    await expectNoAxeViolations(page);
    await shot(page, "empty-1440");
  });
  await context.close();
});
