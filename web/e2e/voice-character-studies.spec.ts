import { expect, test, type Browser, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { characterEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after voice-character-library (files run alphabetically, one worker): Brand Katalog exists with its Account Manager
// and Client Viewer. This spec makes its own draft Character, so the locked "Nadia" later specs pick stays untouched.
const password = "correct horse battery";

const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-studies-"));
function portrait() {
  const out = join(fixtures, "rina.png");
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=512x640", "-frames:v", "1", out]);
  return out;
}

async function newPerson(browser: Browser, email: string, viewport = { width: 1440, height: 900 }) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport });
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

test("an Account Manager generates master-portrait Studies, compares them and chooses one", async ({ browser }) => {
  test.slow(); // the worker renders each Study through the fake still Provider
  const manager = await newPerson(browser, "manager@katalog.test");
  const m = manager.page;
  let characterUrl = "";

  await test.step("a draft Character with a physical description is ready for Studies", async () => {
    await m.goto("/brands");
    await m.getByRole("link", { name: /Brand Katalog/ }).click();
    await m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Character", exact: true }).click();
    await m.getByRole("button", { name: "Tambah Character" }).click();
    const create = m.getByRole("dialog");
    await create.getByLabel("Nama Character").fill("Rina");
    await create.getByLabel("Potret master").setInputFiles(portrait());
    await create.getByRole("radio", { name: "Tidak" }).check();
    await create.getByRole("button", { name: "Simpan Character" }).click();
    await expect(create).toBeHidden();
    await m.getByRole("listitem").filter({ hasText: "Rina" }).getByRole("link", { name: "Buka Rina" }).click();
    await expect(m.getByRole("heading", { name: "Rina", level: 1 })).toBeVisible();
    characterUrl = m.url();

    const studies = m.getByRole("region", { name: "Gambar uji Character", exact: true });
    // The uploaded master portrait already allows angles; a master-portrait Study needs the identity first.
    await expect(studies.getByRole("button", { name: "Sudut dan lintas Scene" })).toBeVisible();
    await expect(studies.getByRole("button", { name: "Potret master", exact: true })).toHaveCount(0);
    await m.getByRole("button", { name: "Ubah identitas" }).click();
    const identity = m.getByRole("dialog");
    await identity.getByLabel("Subjek").fill("woman");
    await choose(m, "Kata ganti", "she/her");
    await identity.getByLabel("Deskripsi fisik").fill("Early 30s, light brown skin, short black hair, round glasses.");
    await identity.getByRole("button", { name: "Simpan identitas" }).click();
    await expect(identity).toBeHidden();
  });

  await test.step("traits are extracted from a licensed photo, reviewed, and replace the typed description only on request", async () => {
    const identity = m.getByRole("region", { name: "Identitas untuk prompt" });
    await identity.getByRole("button", { name: "Ekstrak dari foto" }).click();
    const upload = m.getByRole("dialog");
    await expect(upload).toContainText("orang dewasa fiktif baru");
    await expect(upload).toContainText(/Perkiraan biaya .+\./);
    await upload.getByLabel("Foto referensi").setInputFiles(portrait());
    await upload.getByRole("button", { name: "Ekstrak deskripsi" }).click();
    await expect(upload.getByText("Isi catatan lisensi atau persetujuan")).toBeVisible();
    await upload.getByLabel("Catatan lisensi atau persetujuan").fill("Foto contoh fiktif, izin uji internal.");
    await expectNoAxeViolations(m);
    await upload.getByRole("button", { name: "Ekstrak deskripsi" }).click();
    await expect(upload).toBeHidden();
    await expect(identity.getByRole("listitem").filter({ hasText: "Ekstraksi 1" })).toContainText("Even medium skin tone");

    await identity.getByRole("button", { name: "Tinjau dan simpan: Ekstraksi 1" }).click();
    const review = m.getByRole("dialog");
    await expect(review).toContainText("akan diganti");
    await review.getByLabel("Deskripsi fisik").fill("Late 20s, warm olive skin, wavy black hair.");
    await expectNoAxeViolations(m);
    await review.getByRole("button", { name: "Ganti deskripsi fisik" }).click();
    await expect(review).toBeHidden();
    await expect(identity.getByText("Late 20s, warm olive skin, wavy black hair.")).toBeVisible();
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });

  await test.step("the estimate shows before generating, and two Studies from the description are generated", async () => {
    const studies = m.getByRole("region", { name: "Gambar uji Character", exact: true });
    await studies.getByRole("button", { name: "Potret master", exact: true }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog).toContainText(/Perkiraan biaya .+ per gambar uji, .+ untuk 4 gambar uji\./);
    await expect(dialog.getByRole("combobox", { name: "Sumber" })).toContainText("Deskripsi fisik (text-to-image)");
    await choose(m, "Jumlah gambar uji", "2 gambar uji");
    await expectNoAxeViolations(m);
    await dialog.getByRole("button", { name: "Buat gambar uji" }).click();
    await expect(dialog).toBeHidden();
    for (const n of [1, 2]) await expect(studies.getByRole("listitem").filter({ hasText: `Gambar uji ${n}` })).toBeVisible();
  });

  await test.step("both Studies finish side by side and are compared", async () => {
    const studies = m.getByRole("region", { name: "Gambar uji Character", exact: true });
    for (const n of [1, 2]) {
      await expect(studies.getByRole("button", { name: `Pilih sebagai potret master: Gambar uji ${n}` })).toBeVisible({ timeout: 60_000 });
    }
    await expect(studies.getByText("Sedang dibuat")).toHaveCount(0);
    await expect(studies.getByRole("listitem").filter({ hasText: "Deskripsi fisik (text-to-image)" })).toHaveCount(2);
    // The prompt, model and settings are folded until asked for.
    const tile = studies.getByRole("listitem").filter({ hasText: "Gambar uji 1" });
    await expect(tile.getByText("Prompt", { exact: true })).toHaveCount(0);
    await tile.getByRole("button", { name: "Detail Gambar uji 1" }).click();
    await expect(tile.getByText("Prompt", { exact: true })).toBeVisible();
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });

  await test.step("choosing a Study makes it the master portrait of the draft", async () => {
    const studies = m.getByRole("region", { name: "Gambar uji Character", exact: true });
    await studies.getByRole("button", { name: "Pilih sebagai potret master: Gambar uji 2" }).click();
    const chosen = studies.getByRole("listitem").filter({ hasText: "Gambar uji 2" });
    await expect(chosen.getByText("Potret master", { exact: true })).toBeVisible();
    await expect(studies.getByRole("button", { name: "Pilih sebagai potret master: Gambar uji 2" })).toHaveCount(0);
    await expect(studies.getByRole("button", { name: "Pilih sebagai potret master: Gambar uji 1" })).toBeVisible();
    await expectNoAxeViolations(m);
  });

  await test.step("a side-profile Study from the chosen master becomes an angle reference", async () => {
    const studies = m.getByRole("region", { name: "Gambar uji Character", exact: true });
    await studies.getByRole("button", { name: "Sudut dan lintas Scene" }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog.getByRole("combobox", { name: "Sumber" })).toContainText("Sudut: side profile");
    await dialog.getByRole("button", { name: "Buat gambar uji" }).click();
    await expect(dialog).toBeHidden();
    await studies.getByRole("button", { name: "Pilih sebagai sudut referensi: Gambar uji 3" }).click({ timeout: 60_000 });
    await expect(studies.getByRole("listitem").filter({ hasText: "Gambar uji 3" }).getByText("Sudut referensi", { exact: true })).toBeVisible();
    await expectNoAxeViolations(m);
  });

  await test.step("a Study is chosen as the skin-texture evidence, which a master portrait alone does not record", async () => {
    const studies = m.getByRole("region", { name: "Gambar uji Character", exact: true });
    const checks = m.getByRole("region", { name: "Pemeriksaan sebelum dikunci" });
    await expect(checks.getByRole("link", { name: /^study-\d+\.png$/ })).toHaveCount(1); // the angle reference only
    await studies.getByRole("button", { name: "Pilih bukti tekstur kulit: Gambar uji 1" }).click();
    await expect(studies.getByRole("listitem").filter({ hasText: "Gambar uji 1" }).getByText("Bukti tekstur kulit", { exact: true })).toBeVisible();
    await expect(checks.getByRole("link", { name: /^study-\d+\.png$/ })).toHaveCount(2);
    await expectNoAxeViolations(m);
  });

  await test.step("on a phone the Studies stack and stay usable", async () => {
    await m.setViewportSize({ width: 390, height: 844 });
    await expect(m.getByRole("region", { name: "Gambar uji Character", exact: true }).getByRole("button", { name: "Pilih sebagai potret master: Gambar uji 1" })).toBeVisible();
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });
  await manager.context.close();

  await test.step("a Client Viewer sees no Studies", async () => {
    const viewer = await newPerson(browser, "viewer@katalog.test");
    await viewer.page.goto(characterUrl);
    await expect(viewer.page.getByRole("heading", { name: "Rina", level: 1 })).toBeVisible();
    await expect(viewer.page.getByRole("region", { name: "Gambar uji Character", exact: true })).toHaveCount(0);
    await viewer.context.close();
  });
});

test("an Account Manager designs a voice from the master portrait and saves a preview as a Voice Version", async ({ browser }) => {
  test.slow(); // the worker writes the description and designs each preview through the fake Providers
  const manager = await newPerson(browser, "manager@katalog.test");
  const m = manager.page;
  const voice = m.getByRole("region", { name: "Desain suara", exact: true });

  await test.step("a draft Character with a master portrait can have its voice described", async () => {
    await m.goto("/brands");
    await m.getByRole("link", { name: /Brand Katalog/ }).click();
    await m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Character", exact: true }).click();
    await m.getByRole("button", { name: "Tambah Character" }).click();
    const create = m.getByRole("dialog");
    await create.getByLabel("Nama Character").fill("Dewi");
    await create.getByLabel("Potret master").setInputFiles(portrait());
    await create.getByRole("radio", { name: "Tidak" }).check();
    await create.getByRole("button", { name: "Simpan Character" }).click();
    await expect(create).toBeHidden();
    await m.getByRole("listitem").filter({ hasText: "Dewi" }).getByRole("link", { name: "Buka Dewi" }).click();
    await expect(m.getByRole("heading", { name: "Dewi", level: 1 })).toBeVisible();

    await voice.getByRole("button", { name: "Tulis deskripsi suara" }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog).toContainText(/Perkiraan biaya .+ per deskripsi, .+ untuk 4 deskripsi\./);
    await dialog.getByRole("button", { name: "Tulis deskripsi" }).click();
    await expect(dialog).toBeHidden();
    await expect(voice.getByRole("listitem").filter({ hasText: "Deskripsi 1" })).toContainText("step04.voice@1", { timeout: 60_000 });
    await expect(voice.getByRole("listitem").filter({ hasText: "Deskripsi 1" })).toContainText("adult voice", { timeout: 60_000 });
  });

  await test.step("a preview is designed from the description in the Campaign language", async () => {
    await voice.getByRole("button", { name: "Desain preview suara" }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog.getByLabel("Teks preview")).toHaveValue(/^Halo, aku senang/);
    await expect(dialog).toContainText(/Perkiraan biaya .+ per preview, .+ untuk 4 preview\./);
    await expectNoAxeViolations(m);
    await dialog.getByRole("button", { name: "Desain preview" }).click();
    await expect(dialog).toBeHidden();
    await expect(voice.getByRole("button", { name: "Simpan sebagai Voice Version: Preview 1" })).toBeVisible({ timeout: 60_000 });
    await expect(voice.getByLabel("Dengarkan Preview 1")).toBeVisible();
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });

  await test.step("saving the preview makes a Voice Version and records the Voice Version check", async () => {
    await voice.getByRole("button", { name: "Simpan sebagai Voice Version: Preview 1" }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog.getByLabel("Nama Voice")).toHaveValue("Suara Dewi");
    await dialog.getByRole("button", { name: "Simpan", exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(voice.getByRole("listitem").filter({ hasText: "Preview 1" }).getByText("Voice Version tersimpan", { exact: true })).toBeVisible();
    await expect(m.getByRole("region", { name: "Pemeriksaan sebelum dikunci" })).toContainText("Suara Dewi, versi 1");
    await expectNoAxeViolations(m);
  });

  await test.step("on a phone the voice Studies stay usable", async () => {
    await m.setViewportSize({ width: 390, height: 844 });
    await expect(voice.getByLabel("Dengarkan Preview 1")).toBeVisible();
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });
  await manager.context.close();
});
