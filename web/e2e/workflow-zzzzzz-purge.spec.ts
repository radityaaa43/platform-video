import { join } from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";
import { openTakedownTasks } from "./seed";

// Purge of one Video Version (#168), with its live Posts and Takedown Tasks (#169). It runs after the M4 acceptance spec (files run alphabetically, one worker): Brand Katalog's
// Variant 1 has Video Versions and the Agency Admin is assigned to the Brand (workflow-zzzzz-m4-acceptance). The rules behind the
// dialog (authorization, sharing, the Publication Hold, 410, re-run) are proved at the API seam (internal/api/purge_test.go).
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const message = "Serum Rose lembap 14 hari";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t168-<name>.png there. The app scrolls inside its own panel, so the window is made tall for the shot. */
async function shot(page: Page, name: string, height = 1800) {
  if (!process.env.SHOTS_DIR) return;
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t168-${name}.png`) });
  await page.setViewportSize(size);
}

const section = (page: Page) => page.getByRole("region", { name: "Video Version" });

test.beforeAll(async ({ browser }) => {
  await openTakedownTasks(browser, serverEnv);
});

test("an Agency Admin purges a Video Version: the dialog asks for its name, then the media is gone and the badge says who and when", async ({ browser }) => {
  test.setTimeout(180_000);
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: { width: 1440, height: 900 } });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(adminEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);

  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.goto(`${page.url()}/campaigns`);
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await page.getByRole("link", { name: new RegExp(message) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await page.getByRole("tab", { name: "Video", exact: true }).click();

  await expect(section(page).locator("video")).toBeVisible();
  const dialog = page.getByRole("dialog");
  const confirm = dialog.getByRole("button", { name: "Hapus permanen", exact: true });

  await test.step("the dialog names the item, says it cannot be undone and keeps the button off until the exact name is typed", async () => {
    await section(page).getByRole("button", { name: "Hapus permanen", exact: true }).click();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("heading", { name: /^Hapus permanen Video Version \d+\?$/ })).toBeVisible();
    await expect(dialog).toContainText("tidak bisa dibatalkan");
    const typed = dialog.getByLabel(/^Ketik "Video Version \d+" untuk mengonfirmasi$/);
    await expect(typed).toBeEnabled(); // the preview has loaded
    await expect(confirm).toBeDisabled();
    const name = (await dialog.getByRole("heading").first().innerText()).replace(/^Hapus permanen /, "").replace(/\?$/, "");
    await typed.fill(name.toLowerCase()); // a near match does not count
    await expect(confirm).toBeDisabled();
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "dialog-1440");
    await dialog.getByRole("button", { name: "Batal" }).click();
    await expect(dialog).toBeHidden();
    await expect(section(page).locator("video")).toBeVisible(); // Batal changes nothing
  });

  const livePost = () => dialog.getByRole("region", { name: "Post yang masih tayang" }).getByRole("listitem").first();
  await test.step("the dialog lists the live Post with its Takedown Task, and a Post that has one offers no second", async () => {
    // The setup above opened a Takedown Task for every live Post of the Brand, as revoking an Approved Claim does. Opening one from the
    // dialog is proved at the API seam, because no live Post without a task is left by now.
    await section(page).getByRole("button", { name: "Hapus permanen", exact: true }).click();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByLabel(/^Ketik "Video Version \d+" untuk mengonfirmasi$/)).toBeEnabled(); // the preview has loaded
    await expect(livePost()).toContainText(/(Instagram|TikTok) @\S+/);
    await expect(livePost()).toContainText("Tayang ");
    await expect(livePost().getByText("Posting harus diturunkan")).toBeVisible();
    await expect(livePost().getByRole("button", { name: "Minta posting diturunkan" })).toHaveCount(0);
    await expect(dialog).toContainText("Penghapusan permanen tidak menurunkan Post");
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "live-post-1440");
    await dialog.getByRole("button", { name: "Batal" }).click();
    await expect(dialog).toBeHidden();
  });
  await test.step("on a phone, the typed name purges: the player and the download go, the badge stays", async () => {
    await page.setViewportSize({ width: 390, height: 844 });
    await section(page).getByRole("button", { name: "Hapus permanen", exact: true }).click();
    await expect(dialog).toBeVisible();
    const typed = dialog.getByLabel(/^Ketik "Video Version \d+" untuk mengonfirmasi$/);
    await expect(typed).toBeEnabled();
    await expect(livePost().getByText("Posting harus diturunkan")).toBeVisible(); // the task is still there
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "dialog-390");
    const name = (await dialog.getByRole("heading").first().innerText()).replace(/^Hapus permanen /, "").replace(/\?$/, "");
    await typed.fill(name);
    await expect(confirm).toBeEnabled();
    await confirm.click();
    await expect(dialog).toBeHidden();

    await expect(section(page).getByText("Media sudah dihapus permanen", { exact: true }).first()).toBeVisible();
    await expect(section(page).getByText(/, oleh admin@agency\.test$/)).toBeVisible();
    await expect(section(page).locator("video")).toHaveCount(0);
    await expect(section(page).getByRole("link", { name: "Unduh MP4" })).toHaveCount(0);
    await expect(section(page).getByRole("button", { name: "Hapus permanen", exact: true })).toHaveCount(0);
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "purged-390");
  });

  await test.step("on a desktop, the same page reads the same after a reload", async () => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.reload();
    await page.getByRole("tab", { name: "Video", exact: true }).click();
    await expect(section(page).getByText("Media sudah dihapus permanen", { exact: true }).first()).toBeVisible();
    await expect(section(page).locator("video")).toHaveCount(0);
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, "purged-1440");
  });
  await context.close();
});
