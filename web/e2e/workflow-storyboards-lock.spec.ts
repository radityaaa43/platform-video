import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { passKeyframes } from "./keyframes";
import { join } from "node:path";

import { productionEnv as serverEnv } from "../playwright.config";

// Runs first in the production group (production.setup.ts seeds the rest): Brand Katalog has its Editor, its
// Client Viewer and the Campaign "Peluncuran Serum Rose" (target 30 seconds). This file makes its own Ad with 3
// Variants: Variants 1 and 2 end up locked, Variant 3 stays a draft with unmet conditions. It adds the QC Reviewer, who
// passes the keyframe stills so the Shots are animated.
const password = "correct horse battery";
const adminEmail = "admin@agency.test";
const editorEmail = "editor@katalog.test";
const reviewerEmail = "qc@katalog.test";
const viewerEmail = "viewer@katalog.test";
const message = "Serum Rose lembap 14 hari";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t20-<name>.png there. */
async function shot(page: Page, name: string, ticket = "t20") {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `${ticket}-${name}.png`), fullPage: true });
}

async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0], colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

async function openCampaign(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  if ((page.viewportSize()?.width ?? 1440) < 768) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
  await page.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await expect(page.getByRole("heading", { name: "Peluncuran Serum Rose", level: 1 })).toBeVisible();
}

async function openStoryboard(page: Page) {
  await openCampaign(page);
  await page.getByRole("link", { name: new RegExp(message) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
}

const openVariant = async (page: Page, n: number) => {
  const link = page.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: new RegExp(`Variant ${n}`) });
  await link.click();
  await expect(link).toHaveAttribute("aria-current", "page");
};

/** Writes one Shot through its form: a target duration, an action and a dialogue; the SKU's reference file when it has none yet. */
async function fillShot(page: Page, label: string, f: { seconds: number; action: string; dialogue: string }) {
  await page.getByRole("button", { name: `Ubah ${label}` }).click();
  const form = page.getByRole("dialog");
  await form.getByLabel("Durasi target (detik)").fill(String(f.seconds));
  await form.getByLabel("Aksi").fill(f.action);
  await form.getByLabel("Dialog atau voice-over").fill(f.dialogue);
  const asset = form.getByRole("combobox", { name: "Versi aset SKU" });
  if ((await asset.innerText()).includes("Belum dipilih")) {
    await asset.click();
    await page.getByRole("option").nth(1).click();
  }
  await form.getByRole("button", { name: "Simpan Shot" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
}

const shared = [
  ["Shot 2, Product reveal", "Produk muncul di meja", "Kenalkan serum Rose."],
  ["Shot 3, Demonstration", "Serum diteteskan ke telapak", "Teteskan dua kali."],
  ["Shot 4, Result detail", "Pipi tampak lembap", "Lembap sampai malam."],
] as const;

/** Opens the confirmation and confirms it; the answer shows on the page. */
async function lock(page: Page) {
  await page.getByRole("button", { name: "Kunci Storyboard Version" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Kunci versi" }).click();
}

test("an Editor locks a Variant only when the Step 06 gate holds, reads it as locked, and forks a used Shot", async ({ browser }) => {
  test.setTimeout(180_000); // ten Shot forms and three Variants in one flow
  const e = await newPerson(browser, editorEmail);
  await openCampaign(e);
  await e.getByRole("button", { name: "Buat Storyboard" }).first().click();
  const create = e.getByRole("dialog");
  await create.getByLabel("Pesan inti").fill(message);
  await create.getByLabel("Jumlah Variant").fill("3");
  await create.getByRole("button", { name: "Buat Storyboard" }).click();
  await expect(e.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(e.getByText("Versi 1, draf")).toBeVisible();

  // A raw draft names every unmet condition before any click, and its Lock button waits with the reason.
  const gaps = e.getByRole("group", { name: "Syarat penguncian" });
  await expect(gaps).toContainText(/\d dari 7 selesai/);
  await expect(e.getByRole("alert", { name: "Syarat penguncian" })).toHaveCount(0); // neutral until a lock was tried
  await expect(gaps.getByText("Total durasi 20 detik belum sama dengan target 30 detik.")).toBeVisible();
  await expect(gaps.getByText(/Shot 1, Hook: tujuan belum ditulis/)).toBeVisible();
  await expect(gaps.getByRole("link", { name: "Ke Shot" })).toHaveCount(5);
  const lockButton = e.getByRole("button", { name: "Kunci Storyboard Version" });
  await expect(lockButton).toHaveAccessibleDescription(/Selesaikan \d syarat penguncian di atas/);
  await lockButton.click(); // a refused try turns the list into a red alert and opens no dialog
  await expect(e.getByRole("alert", { name: "Syarat penguncian" })).toBeVisible();
  await expect(e.getByRole("dialog")).toHaveCount(0);
  await expect(e.getByText("Versi 1, draf")).toBeVisible();
  await expectNoAxeViolations(e);

  // Variant 1: complete every Shot, then the lock holds.
  await fillShot(e, "Shot 1, Hook", { seconds: 6, action: "Presenter menyapa", dialogue: "Kulit kering lagi?" });
  for (const [label, action, dialogue] of shared) await fillShot(e, label, { seconds: 6, action, dialogue });
  await fillShot(e, "Shot 5, CTA", { seconds: 6, action: "Presenter menunjuk tautan", dialogue: "Coba sekarang." });
  await expect(e.getByText("Total 30 dari target 30 detik")).toBeVisible();
  await expect(gaps).toContainText("7 dari 7 selesai");
  // The confirmation shows what the lock implies.
  await lockButton.click();
  const confirm = e.getByRole("dialog");
  await expect(confirm.getByText("22 proses pembuatan baru untuk Storyboard Version ini.")).toBeVisible();
  await expect(confirm.getByText(/Perkiraan biaya US\$/)).toBeVisible(); // information only, for staff
  await expectNoAxeViolations(e);
  await confirm.getByRole("button", { name: "Kunci versi" }).click();
  await e.getByRole("tab", { name: "Shot", exact: true }).click(); // the lock notice shows on the Shot tab only, and the page may already have moved to Produksi
  await expect(e.getByRole("alert").filter({ hasText: "Dikunci pada" })).toContainText(`Oleh ${editorEmail}`);
  await expect(e.getByText(/Versi 1 (terkunci|dikunci)/)).toHaveCount(1); // the notice only: no second lock badge in the header
  await expect(e.getByRole("button", { name: /^(Ubah|Duplikat|Naikkan|Turunkan|Kunci)/ })).toHaveCount(0);
  await e.getByRole("tab", { name: "Produksi", exact: true }).click(); // locked and producing: the default view moves to Produksi
  await expect(e.getByRole("region", { name: "Produksi" })).toBeVisible(); // production started with the lock; the plan list is only for the confirmation
  await expectNoAxeViolations(e);

  // Variant 2 has the same three shared Shots, already produced for Variant 1: only its hook and CTA are new.
  await openVariant(e, 2);
  await fillShot(e, "Shot 1, Hook", { seconds: 6, action: "Presenter menyapa", dialogue: "Kulit kering lagi?" });
  await fillShot(e, "Shot 5, CTA", { seconds: 6, action: "Presenter menunjuk tautan", dialogue: "Coba sekarang." });
  await lockButton.click();
  const same = e.getByRole("alert", { name: "Syarat penguncian" });
  await expect(same.getByText("Hook sama dengan Hook Variant 1. Tulis Hook yang berbeda.")).toBeVisible();
  await expect(same.getByText("CTA sama dengan CTA Variant 1. Tulis CTA yang berbeda.")).toBeVisible();
  await expectNoAxeViolations(e);
  await fillShot(e, "Shot 1, Hook", { seconds: 6, action: "Presenter menyapa", dialogue: "Pori-pori terlihat besar?" });
  await fillShot(e, "Shot 5, CTA", { seconds: 6, action: "Presenter menunjuk tautan", dialogue: "Pesan hari ini." });
  await lock(e);
  await e.getByRole("tab", { name: "Shot", exact: true }).click();
  await expect(e.getByText(/Versi 1 dikunci pada/).first()).toBeVisible(); // each Variant counts its own versions
  await e.getByRole("tab", { name: "Produksi", exact: true }).click();
  await expect(e.getByRole("region", { name: "Produksi" }).getByRole("heading", { name: /^Shot \d/, level: 3 })).toHaveCount(5); // the three shared Shots show the jobs made for Variant 1

  // Variant 3 is still a draft and its Product reveal is used by the locked versions: a change forks it.
  await openVariant(e, 3);
  await e.getByRole("button", { name: "Ubah Shot 2, Product reveal" }).click();
  const form = e.getByRole("dialog");
  await expect(form.getByText(/perubahan membuat fork/)).toBeVisible();
  await form.getByLabel("Aksi").fill("Produk muncul di tangan presenter");
  await expectNoAxeViolations(e);
  await form.getByRole("button", { name: "Simpan Shot" }).click();
  await expect(e.getByText(/disimpan sebagai fork/)).toBeVisible();
  await expect(e.getByRole("dialog")).toHaveCount(0);
  await expect(e.getByText("Fork", { exact: true })).toBeVisible();
  await expect(e.getByText("Produk muncul di tangan presenter")).toBeVisible();
  await openVariant(e, 1);
  await e.getByRole("tab", { name: "Shot", exact: true }).click(); // a locked Variant opens on Produksi
  await expect(e.getByText("Produk muncul di meja")).toBeVisible();
  await expect(e.getByText("Fork", { exact: true })).toHaveCount(0);
});

test("the Campaign page shows how far each Storyboard is, and where to start a new one", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openCampaign(e);
  const row = e.getByRole("link", { name: new RegExp(message) });
  await expect(row.getByText("2 produksi, 1 draf", { exact: true })).toBeVisible(); // Variants 1 and 2 are locked, Variant 3 is still a draft
  await expect(row).toContainText("1 dari 3 Variant belum dikunci. Lengkapi Shot, lalu kunci versinya.");
  const header = e.getByRole("heading", { name: "Peluncuran Serum Rose", level: 1 }).locator("xpath=ancestor::header");
  await expect(header.getByRole("button", { name: "Buat Storyboard" })).toBeVisible();
  await expect(e.getByRole("button", { name: "Buat Storyboard" })).toHaveCount(1);
});

test("no Shot is animated until a QC Reviewer passes one of its keyframe stills", async ({ browser }) => {
  // Variant 1 was locked above: its fake stills and audio finish, and nothing animates a still nobody reviewed.
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  await e.getByRole("tab", { name: "Produksi", exact: true }).click();
  await expect(e.getByRole("region", { name: "Produksi" }).getByText("15 dari 15 proses pembuatan selesai")).toBeVisible({ timeout: 60_000 });

  // The Agency Admin invites a QC Reviewer to Brand Katalog.
  const admin = await newPerson(browser, adminEmail);
  await admin.goto("/clients");
  await admin.getByRole("link", { name: /Mitra Katalog/ }).click();
  await admin.getByRole("link", { name: /Brand Katalog/ }).click();
  await admin.getByRole("button", { name: "Undang orang" }).click();
  const dialog = admin.getByRole("dialog");
  await dialog.getByLabel("Email").fill(reviewerEmail);
  await dialog.getByRole("radio", { name: "QC Reviewer" }).click();
  await dialog.getByRole("button", { name: "Buat undangan" }).click();
  const link = await dialog.getByLabel("Tautan undangan").inputValue();
  await dialog.getByRole("button", { name: "Selesai" }).click();
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
  const page = await context.newPage();
  await page.goto(link);
  await page.getByLabel("Kata sandi baru").fill(password);
  await page.getByLabel("Ulangi kata sandi").fill(password);
  await page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(page).toHaveURL(/\/login\?accepted=1$/);

  // A still waits in the QC queue like any Take: seen at once, judged on the critical aspects, with no lip-sync.
  const r = await newPerson(browser, reviewerEmail);
  await r.goto("/qc");
  const still = r.getByRole("option").filter({ hasText: /· Gambar awal Shot 1/ }).first();
  await expect(still).toBeVisible();
  await still.click();
  const pane = r.getByRole("region", { name: "Tinjauan", exact: true });
  await expect(pane.getByRole("img", { name: /· Gambar awal Shot 1$/ })).toBeVisible();
  await expect(pane.locator("video")).toHaveCount(0);
  await expect(pane.getByRole("button", { name: "Identitas: lulus" })).toBeVisible();
  await expect(pane.getByRole("button", { name: /^Sinkronisasi bibir/ })).toHaveCount(0);
  await expectNoAxeViolations(r);
  await shot(r, "keyframe-qc-1440", "t186");
  await r.setViewportSize(screens[1]);
  await expect(pane.getByRole("img", { name: /· Gambar awal Shot 1$/ })).toBeVisible();
  await expectNoHorizontalOverflow(r);
  await expectNoAxeViolations(r);
  await shot(r, "keyframe-qc-390", "t186");
  await r.setViewportSize(screens[0]);
  await pane.getByRole("button", { name: "Semua lulus" }).click();
  await expect(pane.getByText("Hasil: Lulus. Shot ini dianimasikan dari gambar awal pertama yang lulus.")).toBeVisible();
  await pane.getByRole("button", { name: "Simpan keputusan" }).click();
  await expect(r.getByText("Keputusan QC tersimpan").first()).toBeVisible();
  // The other 13 stills of Variants 1 and 2 pass too, so every Shot is animated.
  await passKeyframes(r, 13);
});

test("locking starts production by itself and the Variant page shows each Render Job to an Editor", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  // Variant 1 was locked above and its stills passed QC: its fake action videos finish with no further action.
  await e.getByRole("tab", { name: "Produksi", exact: true }).click(); // the page opens on the current stage, which production has moved past
  const production = e.getByRole("region", { name: "Produksi" });
  await expect(production.getByText("22 dari 22 proses pembuatan selesai")).toBeVisible({ timeout: 60_000 });
  await expect(production.getByRole("progressbar", { name: "Kemajuan produksi" })).toHaveAttribute("aria-valuenow", "100");
  // The per-Shot plan list is gone once jobs exist; each Shot is one summary row that opens onto its jobs.
  await expect(e.getByText("Rencana produksi")).toHaveCount(0);
  const group = (name: string) => production.locator("[id^=shot-]").filter({ has: e.getByRole("heading", { name, level: 3 }) });
  await expect(production.getByRole("listitem")).toHaveCount(0);
  await expect(group("Shot 1, Hook")).toContainText("5 dari 5 proses selesai");
  await expect(production.getByText(/^\d+ (gagal|berjalan)$/)).toHaveCount(0); // a badge shows only for an exception
  await expect(production.getByText("Selesai", { exact: true })).toHaveCount(0);
  for (const name of ["Shot 1, Hook", "Shot 3, Demonstration"]) await group(name).getByRole("button", { name, exact: true }).click();
  const keyframe = group("Shot 1, Hook").getByRole("listitem").filter({ hasText: "Gambar awal Shot 1" });
  await expect(keyframe).toContainText("Selesai");
  await expect(keyframe).toContainText("Provider fake");
  await expect(keyframe).toContainText("US$0,04 / US$0,04");
  // A talking Shot makes its audio first, then two talking candidates from it.
  const hook = group("Shot 1, Hook").getByRole("listitem");
  await expect(hook).toHaveCount(5);
  await expect(hook.filter({ hasText: /^Voice/ })).toContainText("Selesai");
  await expect(hook.filter({ hasText: "Talking video" })).toHaveCount(2);
  await expect(hook.filter({ hasText: "Talking video 2" })).toContainText("Menunggu QC"); // the job is done, its Take is not reviewed yet
  await expect(group("Shot 3, Demonstration").getByRole("listitem").filter({ hasText: "Image-to-video" })).toContainText("US$0,30 / US$0,30");
  // A voice-over Shot makes its own speech too, laid under its video when the Variant is assembled.
  await expect(group("Shot 3, Demonstration").getByRole("listitem").filter({ hasText: /^Voice/ })).toContainText("Selesai");
  await expectNoAxeViolations(e);

  // Variant 2 shows the shared Shots' jobs, made once for Variant 1, with its own hook and CTA.
  await openVariant(e, 2);
  await e.getByRole("tab", { name: "Produksi", exact: true }).click(); // Variant 2 also opens on its current stage
  await expect(production.getByText("22 dari 22 proses pembuatan selesai")).toBeVisible({ timeout: 60_000 });
});

test("a Client Viewer reads a locked Storyboard Version with no control and no cost", async ({ browser }) => {
  const v = await newPerson(browser, viewerEmail);
  await openStoryboard(v);
  const shotTab = v.getByRole("tab", { name: "Shot", exact: true });
  if (await shotTab.count()) await shotTab.click(); // a Viewer sees the tab list only once a second view exists
  await expect(v.getByRole("region", { name: "Shot" })).toBeVisible();
  await expect(v.getByText(/dikunci pada/)).toHaveCount(0); // who locked it and when is for staff
  await expect(v.getByRole("button", { name: /^(Ubah|Duplikat|Naikkan|Turunkan|Kunci)/ })).toHaveCount(0);
  await expect(v.getByText(/biaya|cost|US\$|\bRp\b|proses pembuatan/i)).toHaveCount(0);
  await expectNoAxeViolations(v);
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the lock pages are accessible and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      test.setTimeout(90_000); // production may still be running when the page opens
      const page = await newPerson(browser, editorEmail, screen, theme);
      await openCampaign(page);
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      // The Storyboard list is the page's work: it starts in the first 700 px, also on a phone.
      const top = await page.getByRole("link", { name: new RegExp(message) }).evaluate((el) => el.getBoundingClientRect().top + window.scrollY);
      expect(top).toBeLessThan(700);
      await shot(page, `campaign-${theme}-${screen.width}`, "t80");
      await page.getByRole("link", { name: new RegExp(message) }).click();
      await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `locked-${theme}-${screen.width}`);
      // The page opens on the current stage and names the next step.
      const strip = page.getByRole("region", { name: "Langkah berikutnya" });
      await expect(strip.getByRole("list", { name: "Tahap Variant" }).getByRole("listitem")).toHaveCount(5);
      const current = (await strip.locator("li[aria-current=step] span").nth(1).innerText()).trim();
      await expect(page.getByRole("tab", { name: current, exact: true })).toHaveAttribute("aria-selected", "true");
      await expect(strip.getByText("Langkah berikutnya", { exact: true })).toBeVisible();
      // Tabs and chips are 44 px targets on a phone.
      if (screen.width < 768) {
        for (const target of [...(await page.getByRole("tab").all()), ...(await page.getByRole("navigation", { name: "Variant" }).getByRole("link").all())]) {
          const box = (await target.boundingBox())!;
          expect(box.height).toBeGreaterThanOrEqual(43.5);
          expect(box.width).toBeGreaterThanOrEqual(43.5);
        }
      }
      await shot(page, `stage-${theme}-${screen.width}`, "t113");

      await openVariant(page, 3);
      const gaps = page.getByRole("group", { name: "Syarat penguncian" });
      await expect(gaps).toBeVisible(); // neutral: a progress list, not an alert, before anyone tried
      await expect(gaps).toContainText(/\d dari 7 selesai/);
      await expect(strip.getByText(/^Selesaikan \d syarat penguncian$/)).toBeVisible();
      await expect(page.getByRole("tab", { name: "Shot", selected: true })).toBeVisible();
      await expect(page.getByRole("button", { name: "Kunci Storyboard Version" })).toBeEnabled();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `gaps-${theme}-${screen.width}`);
      await page.getByRole("button", { name: "Kunci Storyboard Version" }).click();
      await expect(page.getByRole("alert", { name: "Syarat penguncian" })).toBeVisible(); // red only after a refused try
      await expectNoAxeViolations(page);
      await shot(page, `gaps-refused-${theme}-${screen.width}`, "t113");

      await openVariant(page, 1);
      await page.getByRole("tab", { name: "Produksi", exact: true }).click();
      await expect(page.getByRole("region", { name: "Produksi" }).getByText("22 dari 22 proses pembuatan selesai")).toBeVisible({ timeout: 60_000 });
      await shot(page, `production-${theme}-${screen.width}`, "t22");
      await shot(page, `production-${theme}-${screen.width}`, "t23");
    });
  }
}
