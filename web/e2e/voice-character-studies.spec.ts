import { expect, test, type Browser, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { libraryEnv as serverEnv } from "../playwright.config";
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
    await create.getByRole("button", { name: "Simpan Character" }).click();
    await expect(create).toBeHidden();
    await m.getByRole("listitem").filter({ hasText: "Rina" }).getByRole("link", { name: "Buka Rina" }).click();
    await expect(m.getByRole("heading", { name: "Rina", level: 1 })).toBeVisible();
    characterUrl = m.url();

    const studies = m.getByRole("region", { name: "Character Study", exact: true });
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

  await test.step("the estimate shows before generating, and two Studies from the description are generated", async () => {
    const studies = m.getByRole("region", { name: "Character Study", exact: true });
    await studies.getByRole("button", { name: "Potret master", exact: true }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog).toContainText(/Perkiraan biaya .+ per Study, .+ untuk 4 Study\./);
    await expect(dialog.getByRole("combobox", { name: "Sumber" })).toContainText("Deskripsi fisik (text-to-image)");
    await choose(m, "Jumlah Study", "2 Study");
    await expectNoAxeViolations(m);
    await dialog.getByRole("button", { name: "Buat Study" }).click();
    await expect(dialog).toBeHidden();
    for (const n of [1, 2]) await expect(studies.getByRole("listitem").filter({ hasText: `Study ${n}` })).toBeVisible();
  });

  await test.step("both Studies finish side by side and are compared", async () => {
    const studies = m.getByRole("region", { name: "Character Study", exact: true });
    for (const n of [1, 2]) {
      await expect(studies.getByRole("button", { name: `Pilih sebagai potret master: Study ${n}` })).toBeVisible({ timeout: 60_000 });
    }
    await expect(studies.getByText("Sedang dibuat")).toHaveCount(0);
    await expect(studies.getByRole("listitem").filter({ hasText: "Deskripsi fisik (text-to-image)" })).toHaveCount(2);
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });

  await test.step("choosing a Study makes it the master portrait of the draft", async () => {
    const studies = m.getByRole("region", { name: "Character Study", exact: true });
    await studies.getByRole("button", { name: "Pilih sebagai potret master: Study 2" }).click();
    const chosen = studies.getByRole("listitem").filter({ hasText: "Study 2" });
    await expect(chosen.getByText("Potret master", { exact: true })).toBeVisible();
    await expect(studies.getByRole("button", { name: "Pilih sebagai potret master: Study 2" })).toHaveCount(0);
    await expect(studies.getByRole("button", { name: "Pilih sebagai potret master: Study 1" })).toBeVisible();
    await expectNoAxeViolations(m);
  });

  await test.step("a side-profile Study from the chosen master becomes an angle reference", async () => {
    const studies = m.getByRole("region", { name: "Character Study", exact: true });
    await studies.getByRole("button", { name: "Sudut dan lintas Scene" }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog.getByRole("combobox", { name: "Sumber" })).toContainText("Sudut: side profile");
    await dialog.getByRole("button", { name: "Buat Study" }).click();
    await expect(dialog).toBeHidden();
    await studies.getByRole("button", { name: "Pilih sebagai sudut referensi: Study 3" }).click({ timeout: 60_000 });
    await expect(studies.getByRole("listitem").filter({ hasText: "Study 3" }).getByText("Sudut referensi", { exact: true })).toBeVisible();
    await expectNoAxeViolations(m);
  });

  await test.step("on a phone the Studies stack and stay usable", async () => {
    await m.setViewportSize({ width: 390, height: 844 });
    await expect(m.getByRole("region", { name: "Character Study", exact: true }).getByRole("button", { name: "Pilih sebagai potret master: Study 1" })).toBeVisible();
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });
  await manager.context.close();

  await test.step("a Client Viewer sees no Studies", async () => {
    const viewer = await newPerson(browser, "viewer@katalog.test");
    await viewer.page.goto(characterUrl);
    await expect(viewer.page.getByRole("heading", { name: "Rina", level: 1 })).toBeVisible();
    await expect(viewer.page.getByRole("region", { name: "Character Study", exact: true })).toHaveCount(0);
    await viewer.context.close();
  });
});
