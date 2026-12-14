import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { serverEnv } from "../playwright.config";

// Runs after products-skus.spec.ts (files run alphabetically, one worker): Brand Katalog has Rose Lipstick / Rose 02
// and its Account Manager and Client Viewer exist by now.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const managerEmail = "manager@katalog.test";
const viewerEmail = "viewer@katalog.test";
const editorEmail = "editor@katalog.test";

// Fixtures are rendered with FFmpeg (which CI installs) so no binary is committed.
const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-refs-"));
function ffmpeg(name: string, ...args: string[]) {
  const out = join(fixtures, name);
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", ...args, out]);
  return out;
}

async function expectNoAxeViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(violations).toEqual([]);
}

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t8-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t8-${name}.png`), fullPage: true });
}

async function signIn(page: Page, email: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
}

async function newPerson(browser: Browser, viewport = { width: 1440, height: 900 }) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport });
  return { context, page: await context.newPage() };
}

async function openRose02(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await page.getByRole("link", { name: "Rose 02", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Rose 02", level: 1 })).toBeVisible();
}

test("an Editor imports references into a SKU and a Client Viewer previews and downloads them", async ({ page, browser }) => {
  const png = ffmpeg("rose-02.png", "-i", "testsrc=size=400x300", "-frames:v", "1");
  const mp4 = ffmpeg("rose-02.mp4", "-i", "testsrc=size=320x256:rate=10:duration=2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart");
  const notAPicture = { name: "notes.png", mimeType: "image/png", buffer: Buffer.from("this is not a picture") };
  let editorLink = "";
  let otherBrandId = "";
  let skuUrl = "";

  await test.step("the Agency Admin invites an Editor to Brand Katalog", async () => {
    await page.goto("/login");
    await signIn(page, adminEmail);
    await page.getByRole("link", { name: /^Mitra Katalog/ }).click();
    await page.getByRole("link", { name: /Brand Lain/ }).click();
    await expect(page).toHaveURL(/\/brands\/\d+$/);
    otherBrandId = page.url().match(/\/brands\/(\d+)/)![1]!;
    await page.goBack();
    await page.getByRole("link", { name: /Brand Katalog/ }).click();
    await page.getByRole("button", { name: "Undang orang" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Email").fill(editorEmail);
    await dialog.getByRole("radio", { name: "Editor" }).click();
    await dialog.getByRole("button", { name: "Buat undangan" }).click();
    editorLink = await dialog.getByLabel("Tautan undangan").inputValue();
    await dialog.getByRole("button", { name: "Selesai" }).click();
  });

  const editor = await newPerson(browser);
  const e = editor.page;
  await e.goto(editorLink);
  await e.getByLabel("Kata sandi baru").fill(password);
  await e.getByLabel("Ulangi kata sandi").fill(password);
  await e.getByRole("button", { name: "Simpan kata sandi" }).click();
  await signIn(e, editorEmail);

  await test.step("the SKU starts with no references", async () => {
    await openRose02(e);
    skuUrl = e.url();
    await expect(e.getByText("Belum ada referensi")).toBeVisible();
    await expectNoAxeViolations(e);
    await shot(e, "sku-empty");
  });

  await test.step("a rejected file explains why in Indonesian and imports nothing", async () => {
    await e.getByRole("button", { name: "Impor referensi" }).click();
    const dialog = e.getByRole("dialog");
    await dialog.getByRole("button", { name: "Impor", exact: true }).click();
    await expect(dialog.getByLabel("Berkas referensi")).toHaveAccessibleDescription(/Pilih berkas gambar atau video/);

    await dialog.getByLabel("Berkas referensi").setInputFiles(notAPicture);
    await dialog.getByRole("button", { name: "Impor", exact: true }).click();
    await expect(dialog.getByLabel("Berkas referensi")).toHaveAccessibleDescription(/Jenis berkas tidak didukung/);
    await expectNoAxeViolations(e);
    await shot(e, "import-rejected");
  });

  await test.step("an image and a video become versions 1 and 2", async () => {
    const dialog = e.getByRole("dialog");
    await dialog.getByLabel("Berkas referensi").setInputFiles(png);
    await dialog.getByRole("button", { name: "Impor", exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(e.getByText("Versi 1")).toBeVisible();
    const image = e.getByRole("img", { name: /rose-02\.png, versi 1/ });
    await expect.poll(() => image.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(400);

    await e.getByRole("button", { name: "Impor referensi" }).click();
    await e.getByRole("dialog").getByLabel("Berkas referensi").setInputFiles(mp4);
    await e.getByRole("dialog").getByRole("button", { name: "Impor", exact: true }).click();
    await expect(e.getByRole("dialog")).toBeHidden();
    await expect(e.getByText("Versi 2")).toBeVisible();
    const video = e.getByLabel(/Video rose-02\.mp4, versi 2/);
    await expect(video).toBeVisible();
    // Seeking makes the browser ask the API for a byte range; the policy runs again for it.
    await expect.poll(() => video.evaluate((v: HTMLVideoElement) => v.readyState)).toBeGreaterThanOrEqual(1);
    const seekedTo = await video.evaluate(async (v: HTMLVideoElement) => {
      const seeked = new Promise((resolve) => v.addEventListener("seeked", resolve, { once: true }));
      v.currentTime = 1;
      await seeked;
      return v.currentTime;
    });
    expect(seekedTo).toBeCloseTo(1, 0);
    await expect(e.getByText("Diimpor oleh").first()).toContainText(editorEmail);
    await expectNoAxeViolations(e);
    await shot(e, "sku-references");
  });

  await test.step("the video is served through the API with Range support", async () => {
    const res = await e.request.get(`${skuUrl.replace("/brands/", "/api/v1/brands/")}/references/2/preview`, { headers: { Range: "bytes=0-99" } });
    expect(res.status()).toBe(206);
    expect(res.headers()["content-range"]).toMatch(/^bytes 0-99\/\d+$/);
    expect((await res.body()).length).toBe(100);
  });

  const viewer = await newPerson(browser);
  const v = viewer.page;
  await v.goto("/login");
  await signIn(v, viewerEmail);

  await test.step("the Client Viewer sees both versions read-only and downloads the original", async () => {
    await openRose02(v);
    await expect(v.getByText("Versi 2")).toBeVisible();
    await expect(v.getByText("Versi 1")).toBeVisible();
    await expect(v.getByRole("button", { name: "Impor referensi" })).toHaveCount(0);
    await expect(v.getByText("Anda hanya bisa melihat dan mengunduh referensi SKU ini.")).toBeVisible();
    await expectNoAxeViolations(v);

    const download = v.waitForEvent("download");
    await v.getByRole("link", { name: /Unduh rose-02\.png, versi 1/ }).click();
    const file = await download;
    expect(file.suggestedFilename()).toBe("rose-02.png");
    expect(readFileSync((await file.path())!).equals(readFileSync(png))).toBe(true);
    expect(statSync(png).size).toBeGreaterThan(0);
  });

  await test.step("a SKU link into a Brand the viewer is not assigned to shows the not-found page", async () => {
    const skuId = skuUrl.match(/\/skus\/(\d+)/)![1]!;
    await v.goto(`/brands/${otherBrandId}/skus/${skuId}`);
    await expect(v.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
    await expectNoAxeViolations(v);
    await v.goto(`/brands/999999/skus/999999`);
    await expect(v.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
  });

  await editor.context.close();
  await viewer.context.close();
});

test("the SKU reference page fits a 390 px phone", async ({ browser }) => {
  const { context, page } = await newPerson(browser, { width: 390, height: 844 });
  await page.goto("/login");
  await signIn(page, managerEmail);
  await openRose02(page);
  await expect(page.getByText("Versi 2")).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await shot(page, "sku-references-mobile");

  await page.getByRole("button", { name: "Impor referensi" }).click();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await shot(page, "import-dialog-mobile");
  await context.close();
});
