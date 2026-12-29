import { expect, test, type Browser, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { characterEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after voice-character-library (files run alphabetically, one worker): Brand Katalog exists with its Account Manager
// and the Voice "Nadia Indonesia", whose version 1 (id-ID) carries an ElevenLabs voice ID. This spec makes its own draft
// Character, so the locked "Nadia" later specs pick stays untouched.
const password = "correct horse battery";

const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-lip-sync-"));
function portrait() {
  const out = join(fixtures, "sari.png");
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=512x640", "-frames:v", "1", out]);
  return out;
}

async function newPerson(browser: Browser, email: string) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: { width: 1440, height: 900 } });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return { context, page };
}

async function choose(page: Page, label: string, option: string | RegExp) {
  await page.getByRole("dialog").getByRole("combobox", { name: label }).click();
  await page.getByRole("option", { name: option }).click();
  await expect(page.getByRole("listbox")).toBeHidden();
}

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

test("an Account Manager runs the lip-sync test, plays the clip and chooses it as the lip-sync evidence", async ({ browser }) => {
  test.slow(); // the worker speaks the line and renders the clip through the fake Providers
  const manager = await newPerson(browser, "manager@katalog.test");
  const m = manager.page;
  const studies = m.getByRole("region", { name: "Gambar uji Character", exact: true });

  await test.step("a draft Character with a master portrait is ready for the lip-sync test", async () => {
    await m.goto("/brands");
    await m.getByRole("link", { name: /Brand Katalog/ }).click();
    await m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Character", exact: true }).click();
    await m.getByRole("button", { name: "Tambah Character" }).click();
    const create = m.getByRole("dialog");
    await create.getByLabel("Nama Character").fill("Sari");
    await create.getByLabel("Potret master").setInputFiles(portrait());
    await create.getByRole("radio", { name: "Tidak" }).check();
    await create.getByRole("button", { name: "Simpan Character" }).click();
    await expect(create).toBeHidden();
    await m.getByRole("listitem").filter({ hasText: "Sari" }).getByRole("link", { name: "Buka Sari" }).click();
    await expect(m.getByRole("heading", { name: "Sari", level: 1 })).toBeVisible();
  });

  await test.step("the estimate shows first, and a lip-sync Study is generated from the master portrait", async () => {
    await studies.getByRole("button", { name: "Uji lip-sync" }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog).toContainText("kalimat uji Langkah 05 dalam bahasa Voice Version");
    await expect(dialog).toContainText(/Perkiraan biaya .+ per video uji, .+ untuk 4 video uji\./);
    await choose(m, "Voice Version", /Nadia Indonesia, versi 1 \(id-ID\)/);
    await expect(dialog.getByRole("combobox", { name: "Gambar" })).toContainText("Potret master");
    await expectNoAxeViolations(m);
    await dialog.getByRole("button", { name: "Buat video uji" }).click();
    await expect(dialog).toBeHidden();
    await expect(studies.getByRole("listitem").filter({ hasText: "Uji lip-sync (Langkah 05)" })).toBeVisible();
  });

  await test.step("the clip finishes and plays in place", async () => {
    await expect(studies.getByRole("button", { name: "Pilih sebagai bukti lip-sync: Video uji 1" })).toBeVisible({ timeout: 60_000 });
    await studies.getByRole("button", { name: "Putar Video uji 1" }).click();
    await expect(studies.getByLabel("Video uji 1", { exact: true })).toBeVisible();
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });

  await test.step("choosing the clip records it as the lip-sync gate evidence", async () => {
    await studies.getByRole("button", { name: "Pilih sebagai bukti lip-sync: Video uji 1" }).click();
    await expect(studies.getByRole("listitem").filter({ hasText: "Video uji 1" }).getByText("Bukti lip-sync", { exact: true })).toBeVisible();
    await expect(m.getByRole("button", { name: "Catat ulang Uji lip-sync" })).toBeVisible();
    await expect(m.getByRole("link", { name: /^study-\d+\.mp4$/ })).toBeVisible();
    await expectNoAxeViolations(m);
  });

  await test.step("on a phone the clip and its actions stay usable", async () => {
    await m.setViewportSize({ width: 390, height: 844 });
    await expect(studies.getByText("Bukti lip-sync", { exact: true })).toBeVisible();
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });
  await manager.context.close();
});
