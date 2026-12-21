import { execFileSync } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Brand Kit music (#201). It runs after the M4 acceptance spec and before the Purge specs (files run alphabetically, one worker), so no
// Video Version of the chain is assembled after Brand Katalog gains music. The refusals and the mix are proved at the API seam
// (internal/api/music_test.go); the form's checks by Vitest (brand-music-form.test.ts).
const managerEmail = "manager@katalog.test";
const password = "correct horse battery";

// A fictitious fixture rendered with FFmpeg (which CI installs): a 2 s sine, never real music.
const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-music-"));
const music = join(fixtures, "latar.wav");
execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", "-i", "aevalsrc=0.5*sin(2*PI*1000*t):s=44100:d=2", music]);

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t201-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t201-${name}.png`), fullPage: true });
}

/** A datetime-local value `days` from now, in the browser's time zone. */
function localInput(days: number) {
  const d = new Date(Date.now() + days * 86_400_000);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

for (const viewport of [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
]) {
  test(`the Account Manager adds licensed music to the Brand Kit at ${viewport.width} px`, async ({ browser }) => {
    const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport });
    const page = await context.newPage();
    await page.goto("/login");
    await page.getByLabel("Email").fill(managerEmail);
    await page.getByLabel("Kata sandi", { exact: true }).fill(password);
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(page).not.toHaveURL(/\/login/);
    await page.goto("/brands");
    await page.getByRole("link", { name: /Brand Katalog/ }).click();
    await expect(page).toHaveURL(/\/brands\/\d+$/);
    await page.goto(`${page.url()}/settings`);
    const section = page.getByRole("region", { name: "Musik Brand Kit" });
    await expect(section.getByText("Video Version berikutnya memakai musik terbaru yang lisensinya berlaku saat video dirakit.", { exact: false })).toBeVisible();

    await section.getByRole("button", { name: "Tambah musik" }).click();
    const dialog = page.getByRole("dialog");
    await test.step("without a licence note or a period the music is refused", async () => {
      await dialog.getByLabel("Berkas musik").setInputFiles(music);
      await dialog.getByRole("button", { name: "Simpan musik" }).click();
      await expect(dialog.getByLabel("Catatan lisensi")).toHaveAccessibleDescription(/Isi catatan lisensi musik ini, paling banyak 1000 karakter\./);
      await dialog.getByLabel("Catatan lisensi").fill(`Lisensi stok #${viewport.width}, media sosial`);
      await dialog.getByRole("button", { name: "Simpan musik" }).click();
      await expect(dialog.getByLabel("Berlaku mulai")).toHaveAccessibleDescription("Isi periode berlaku, dan pastikan tanggal berakhir setelah tanggal mulai.");
      await expectNoAxeViolations(page);
    });

    await test.step("with both, it is saved and the newest valid track is the one in use", async () => {
      await dialog.getByLabel("Berlaku mulai").fill(localInput(-1));
      await dialog.getByLabel("Berlaku sampai").fill(localInput(365));
      await dialog.getByLabel("Berkas musik").setInputFiles(music);
      await dialog.getByRole("button", { name: "Simpan musik" }).click();
      await expect(dialog).toBeHidden();
      await expect(page.getByText("Musik tersimpan.")).toBeVisible();
      await expect(section.getByText(`Lisensi: Lisensi stok #${viewport.width}, media sosial`)).toBeVisible();
      await expect(section.getByText("Dipakai", { exact: true })).toHaveCount(1);
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `brand-kit-music-${viewport.width}`);
    });
    await context.close();
  });
}
