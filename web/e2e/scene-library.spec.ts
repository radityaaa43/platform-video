import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { characterEnv as serverEnv } from "../playwright.config";

// Runs after products-skus.spec.ts (files run alphabetically, one worker): Brand Katalog exists with its Account
// Manager and Client Viewer.
const password = "correct horse battery";
const managerEmail = "manager@katalog.test";
const viewerEmail = "viewer@katalog.test";

// Fixtures are rendered with FFmpeg (which CI installs) so no binary is committed.
const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-scenes-"));
function picture(name: string, source: string) {
  const out = join(fixtures, name);
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", "-i", source, "-frames:v", "1", out]);
  return out;
}

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t14-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t14-${name}.png`), fullPage: true });
}

async function newPerson(browser: Browser, email: string, viewport = { width: 1440, height: 900 }, colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return { context, page };
}

/** From the Brands list to the Scene gallery: through the sidebar's Library group, or by address where the sidebar is collapsed (phone). */
async function openScenes(page: Page, viaMenu = true) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  if (viaMenu) await page.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Scene", exact: true }).click();
  else await page.goto(`${page.url()}/scenes`);
  await expect(page.getByRole("heading", { name: "Scene", level: 1 })).toBeVisible();
}

test("an Account Manager builds the Scene library and a Client Viewer only browses it", async ({ browser }) => {
  const kitchen = picture("kitchen.png", "testsrc=size=640x360");
  const kitchenNew = picture("kitchen-new.png", "testsrc2=size=800x450");
  const notAPicture = { name: "notes.png", mimeType: "image/png", buffer: Buffer.from("this is not a picture") };
  const manager = await newPerson(browser, managerEmail);
  const m = manager.page;
  let galleryUrl = "";

  await test.step("the Brand menu lists Scene under Library, and the gallery starts empty", async () => {
    await openScenes(m);
    galleryUrl = m.url();
    await expect(m.getByRole("navigation", { name: "Breadcrumb" })).toContainText("Scene");
    await expect(m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Scene", exact: true })).toHaveAttribute("aria-current", "page");
    await expect(m.getByText("Belum ada Scene")).toBeVisible();
    await expectNoAxeViolations(m);
    await shot(m, "scene-empty");
  });

  await test.step("a bad name or a bad image is refused inside the dialog with an Indonesian reason", async () => {
    await m.getByRole("button", { name: "Tambah Scene" }).click();
    const dialog = m.getByRole("dialog");
    await dialog.getByLabel("Gambar Scene").setInputFiles(kitchen);
    await dialog.getByRole("button", { name: "Simpan Scene" }).click();
    await expect(dialog.getByLabel("Nama Scene")).toHaveAccessibleDescription(/Isi nama Scene/);

    await dialog.getByLabel("Nama Scene").fill("Dapur pagi");
    await dialog.getByLabel("Gambar Scene").setInputFiles(notAPicture);
    await dialog.getByRole("button", { name: "Simpan Scene" }).click();
    await expect(dialog.getByLabel("Gambar Scene")).toHaveAccessibleDescription(/Jenis berkas tidak didukung/);
    await expectNoAxeViolations(m);
    await shot(m, "scene-rejected");
  });

  await test.step("a valid image creates the Scene at version 1, used by no Shot yet", async () => {
    const dialog = m.getByRole("dialog");
    await dialog.getByLabel("Gambar Scene").setInputFiles(kitchen);
    await dialog.getByRole("button", { name: "Simpan Scene" }).click();
    await expect(dialog).toBeHidden();
    const card = m.getByRole("listitem").filter({ hasText: "Dapur pagi" });
    await expect(card.getByText("Versi 1")).toBeVisible();
    await expect(card.getByText("Dipakai di 0 Shot")).toBeVisible();
    const image = m.getByRole("img", { name: "Gambar Scene Dapur pagi, versi 1" });
    await expect.poll(() => image.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(640);
  });

  await test.step("a name already used in the Brand is refused", async () => {
    await m.getByRole("button", { name: "Tambah Scene" }).click();
    const dialog = m.getByRole("dialog");
    await dialog.getByLabel("Nama Scene").fill("dapur PAGI");
    await dialog.getByLabel("Gambar Scene").setInputFiles(kitchen);
    await dialog.getByRole("button", { name: "Simpan Scene" }).click();
    await expect(dialog.getByLabel("Nama Scene")).toHaveAccessibleDescription(/Nama ini sudah dipakai/);
    await dialog.getByRole("button", { name: "Tutup" }).click();
  });

  await test.step("replacing the image adds version 2 and keeps version 1 readable", async () => {
    await m.getByRole("button", { name: "Ganti gambar Dapur pagi" }).click();
    const dialog = m.getByRole("dialog");
    await dialog.getByLabel("Gambar Scene").setInputFiles(kitchenNew);
    await dialog.getByRole("button", { name: "Simpan versi baru" }).click();
    await expect(dialog).toBeHidden();
    await expect(m.getByText("Versi 2")).toBeVisible();
    await expect(m.getByRole("img", { name: "Gambar Scene Dapur pagi, versi 2" })).toBeVisible();

    await m.getByRole("button", { name: "Riwayat versi Dapur pagi" }).click();
    const history = m.getByRole("dialog");
    await expect(history.getByText("Versi 1")).toBeVisible();
    await expect(history.getByText("Versi 2")).toBeVisible();
    await expect(history.getByText("Dipakai di 0 Shot")).toHaveCount(2);
    await expect(history.getByText("manager@katalog.test").first()).toBeVisible();
    await expectNoAxeViolations(m);
    await shot(m, "scene-versions");

    // Version 1 still serves exactly the bytes that were uploaded.
    const first = await m.request.get(`${galleryUrl.replace("/brands/", "/api/v1/brands/")}/${await sceneId(m)}/versions/1/preview`);
    expect(first.status()).toBe(200);
    expect((await first.body()).equals(readFileSync(kitchen))).toBe(true);
    await history.getByRole("button", { name: "Tutup" }).click();
    await expect(history).toBeHidden(); // axe reads colors mid-fade otherwise
    await expectNoAxeViolations(m);
    await shot(m, "scene-gallery");
  });

  await test.step("a Client Viewer sees the gallery and its history but no change control", async () => {
    const viewer = await newPerson(browser, viewerEmail);
    const v = viewer.page;
    await openScenes(v);
    await expect(v.getByText("Anda hanya bisa melihat Scene milik Brand Katalog.")).toBeVisible();
    await expect(v.getByText("Versi 2")).toBeVisible();
    await expect(v.getByRole("button", { name: "Tambah Scene" })).toHaveCount(0);
    await expect(v.getByRole("button", { name: /Ganti gambar/ })).toHaveCount(0);
    await v.getByRole("button", { name: "Riwayat versi Dapur pagi" }).click();
    await expect(v.getByRole("dialog").getByText("Versi 1")).toBeVisible();
    await expectNoAxeViolations(v);
    await v.keyboard.press("Escape");

    await v.goto("/brands/999999/scenes");
    await expect(v.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
    await viewer.context.close();
  });

  await manager.context.close();
});

/** The id of the only Scene, read from the API through the signed-in page. */
async function sceneId(page: Page) {
  const brandId = page.url().match(/\/brands\/(\d+)/)![1];
  const res = await page.request.get(`/api/v1/brands/${brandId}/scenes`);
  return ((await res.json()) as { scenes: { id: number }[] }).scenes[0]!.id;
}

for (const theme of ["light", "dark"] as const) {
  for (const screen of [
    { name: "desktop", width: 1440, height: 900 },
    { name: "phone", width: 390, height: 844 },
  ]) {
    test(`the Scene gallery, dialogs and history in the ${theme} theme at ${screen.width} px`, async ({ browser }) => {
      const { context, page } = await newPerson(browser, managerEmail, screen, theme);
      const phone = screen.width < 768;
      await openScenes(page, !phone);
      await expect(page.getByText("Versi 2").first()).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      // A card's actions share one row, as on the Character cards.
      const tops = await Promise.all(["Riwayat versi Dapur pagi", "Ganti gambar Dapur pagi"].map(async (name) => (await page.getByRole("button", { name }).boundingBox())!.y));
      expect(Math.abs(tops[0]! - tops[1]!)).toBeLessThan(1);
      await shot(page, `scene-gallery-${theme}-${screen.width}`);

      await page.getByRole("button", { name: "Tambah Scene" }).click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `scene-dialog-${theme}-${screen.width}`);
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toBeHidden(); // axe reads colors mid-fade otherwise

      await page.getByRole("button", { name: "Riwayat versi Dapur pagi" }).click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `scene-versions-${theme}-${screen.width}`);
      await context.close();
    });
  }
}
