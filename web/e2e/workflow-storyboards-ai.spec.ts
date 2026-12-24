import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { overviewEnv as serverEnv } from "../playwright.config";

// Runs after workflow-storyboard.spec.ts (files run alphabetically, one worker): Brand Katalog has its Editor, its
// Client Viewer and the Campaign "Peluncuran Serum Rose". The development server drafts with the Fake planner.
const password = "correct horse battery";
const editorEmail = "editor@katalog.test";
const viewerEmail = "viewer@katalog.test";
const message = "Serum Rose lembap 24 jam, ditulis AI";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t21-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t21-${name}.png`), fullPage: true });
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

test("an Editor drafts a storyboard with AI, retries after a Provider failure, and a Client Viewer sees the draft without the AI notice or cost", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openCampaign(e);
  await e.getByRole("button", { name: "Buat Storyboard" }).first().click();
  const dialog = e.getByRole("dialog");
  await dialog.getByRole("radio", { name: "Draf dengan AI" }).check();
  await dialog.getByLabel("Pesan inti").fill(message);
  await dialog.getByLabel("Jumlah Variant").fill("2");

  // The Provider fails once: the dialog says so in Indonesian and offers a retry; nothing is retried by itself.
  let calls = 0;
  await e.route("**/api/v1/brands/*/campaigns/*/ads", async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    calls++;
    return route.fulfill({ status: 502, contentType: "application/json", body: JSON.stringify({ error: "draft_provider_failed" }) });
  });
  await dialog.getByRole("button", { name: "Buat Storyboard" }).click();
  await expect(dialog.getByText(/Penyedia AI menolak permintaan draf/)).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Coba lagi" })).toBeVisible();
  await expectNoAxeViolations(e);
  await shot(e, "dialog-error-retry");
  expect(calls).toBe(1);
  await e.unroute("**/api/v1/brands/*/campaigns/*/ads");

  await dialog.getByRole("button", { name: "Coba lagi" }).click();
  await expect(e.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(e.getByText("Draf dari AI", { exact: true })).toBeVisible();
  await expect(e.getByText(/Biaya draf US\$/)).toBeVisible(); // information only, for staff
  await expect(e.getByRole("navigation", { name: "Variant" }).getByRole("link")).toHaveCount(2);
  await expect(e.getByText("Dibagikan ke 2 Variant")).toHaveCount(3);
  await expect(e.getByText(/^.Hook 1: /)).toBeVisible();
  // The Fake planner answers with 20 seconds; the draft is fitted to the Campaign's 30 for every Variant.
  await expect(e.getByText("Total 30 dari target 30 detik")).toBeVisible();
  await expect(e.getByRole("button", { name: "Sebar selisih ke Shot" })).toHaveCount(0);
  await e.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: /Variant 2/ }).click();
  await expect(e.getByText(/^.Hook 2: /)).toBeVisible();
  await expect(e.getByText("Total 30 dari target 30 detik")).toBeVisible();
  await expectNoAxeViolations(e);

  // A duration is edited on the timeline, without the Shot dialog: out of range it is refused, Enter saves it.
  const hook = e.getByRole("spinbutton", { name: "Shot 1, Hook, durasi dalam detik" });
  await hook.fill("61");
  await hook.press("Enter");
  await expect(e.getByText("Isi 1 sampai 60 detik.")).toBeVisible();
  await expectNoAxeViolations(e);
  await hook.fill("12");
  await hook.press("Enter");
  await expect(e.getByText("Total 37 dari target 30 detik")).toBeVisible();
  await expect(e.getByText("Lebih 7 detik")).toBeVisible();
  await expect(hook).toBeFocused();
  await expect(e.getByRole("dialog")).toHaveCount(0);
  await expectNoAxeViolations(e);
  await shot(e, "timeline-off-target");

  // One action spreads the difference. This Variant's own Shots take it, so Variant 1 stays on target.
  await e.getByRole("button", { name: "Sebar selisih ke Shot" }).click();
  await expect(e.getByText("Durasi Shot disesuaikan dengan target.")).toBeVisible();
  await expect(e.getByText("Total 30 dari target 30 detik")).toBeVisible();
  await e.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: /Variant 1/ }).click();
  await expect(e.getByText(/^.Hook 1: /)).toBeVisible();
  await expect(e.getByText("Total 30 dari target 30 detik")).toBeVisible();

  const v = await newPerson(browser, viewerEmail);
  await openCampaign(v);
  await v.getByRole("link", { name: new RegExp(message) }).click();
  await expect(v.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(v.getByText("Draf dari AI", { exact: true })).toHaveCount(0);
  await expect(v.getByRole("region", { name: "Langkah berikutnya" })).toHaveCount(0);
  await expect(v.getByRole("spinbutton")).toHaveCount(0);
  await expect(v.getByText(/biaya|cost|US\$|\bRp\b/i)).toHaveCount(0);
  await expectNoAxeViolations(v);
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the AI draft dialog and storyboard are accessible and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const page = await newPerson(browser, editorEmail, screen, theme);
      await openCampaign(page);
      await page.getByRole("button", { name: "Buat Storyboard" }).first().click();
      await page.getByRole("dialog").getByRole("radio", { name: "Draf dengan AI" }).check();
      await expectNoAxeViolations(page);
      await shot(page, `dialog-${theme}-${screen.width}`);
      await page.keyboard.press("Escape");

      await page.getByRole("link", { name: new RegExp(message) }).click();
      await expect(page.getByText("Draf dari AI", { exact: true })).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `storyboard-${theme}-${screen.width}`);

      // Off target, with a refused duration beside it, then spread back so the next screen starts on target.
      await page.getByRole("spinbutton", { name: "Shot 1, Hook, durasi dalam detik" }).fill("20");
      await page.keyboard.press("Enter");
      await expect(page.getByText(/^Lebih \d+ detik$/)).toBeVisible();
      await page.getByRole("spinbutton", { name: "Shot 5, CTA, durasi dalam detik" }).fill("0");
      await page.keyboard.press("Enter");
      await expect(page.getByText("Isi 1 sampai 60 detik.")).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `timeline-off-target-${theme}-${screen.width}`);
      await page.getByRole("button", { name: "Sebar selisih ke Shot" }).click();
      await expect(page.getByText("Total 30 dari target 30 detik")).toBeVisible();
    });
  }
}
