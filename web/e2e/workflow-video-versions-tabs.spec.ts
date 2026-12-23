import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { viewsEnv as serverEnv } from "../playwright.config";

// Runs first in the views group (views.setup.ts seeds what the production and video groups leave): Variant 1 of Brand Katalog's Ad is locked,
// produced and has a Video Version, Variant 2 is locked and produced with none, Variant 3 is still a draft.
const editorEmail = "editor@katalog.test";
const password = "correct horse battery";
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

/** When SHOTS_DIR is set, saves a screenshot named t73-<name>.png there. The app scrolls inside its own panel, so the window is made tall for the shot. */
async function shot(page: Page, name: string, height = 2400) {
  if (!process.env.SHOTS_DIR) return;
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t73-${name}.png`) });
  await page.setViewportSize(size);
}

async function newPerson(browser: Browser, viewport: { width: number; height: number } = screens[0], colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(editorEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

async function openStoryboard(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.goto(`${page.url()}/campaigns`);
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await page.getByRole("link", { name: new RegExp(message) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
}

const openVariant = async (page: Page, n: number) => {
  const link = page.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: new RegExp(`Variant ${n}`) });
  await link.click();
  await expect(link).toHaveAttribute("aria-current", "page");
};

const tablist = (page: Page) => page.getByRole("tablist", { name: "Tampilan Variant" });
const tab = (page: Page, name: string) => tablist(page).getByRole("tab", { name, exact: true });

/** The page opens on the tab of the stage the strip marks as current. */
async function expectOpensOnCurrentStage(page: Page) {
  const strip = page.getByRole("list", { name: "Tahap Variant" });
  const current = (await strip.locator("li[aria-current=step] span").nth(1).innerText()).trim();
  await expect(tab(page, current)).toHaveAttribute("aria-selected", "true");
  return current;
}

test("the default tab is the current stage of the version", async ({ browser }) => {
  const e = await newPerson(browser);
  await openStoryboard(e);

  // Variant 1 has a Video Version: its stage is Video or later (Paket), never Shot or Produksi.
  expect(["Video", "Paket posting"]).toContain(await expectOpensOnCurrentStage(e));
  await expect(e.getByRole("region", { name: "Linimasa" })).toHaveCount(0);

  // Variant 2 is locked and produced with no video yet: a stage before Video.
  await openVariant(e, 2);
  expect(["Produksi", "Take"]).toContain(await expectOpensOnCurrentStage(e));

  // Variant 3 is a draft: it opens on Shot, its authoring view, and the next step is the lock.
  await openVariant(e, 3);
  expect(await expectOpensOnCurrentStage(e)).toBe("Shot");
  await expect(e.getByRole("region", { name: "Linimasa" })).toBeVisible();
  await expect(e.getByRole("region", { name: "Kunci versi" })).toBeVisible();
  await expect(e.getByRole("region", { name: "Langkah berikutnya" })).toContainText(/Selesaikan \d syarat penguncian/);
});

test("tabs switch by pointer and keyboard, keep their place on reload, and drop nothing", async ({ browser }) => {
  const e = await newPerson(browser);
  await openStoryboard(e);

  await expect(e).not.toHaveURL(/tab=/); // the default is not written to the URL; a pick is
  await tab(e, "Shot").click();
  await expect(e).toHaveURL(/tab=shot/);
  await expect(e.getByRole("region", { name: "Linimasa" })).toBeVisible();
  await expect(e.getByRole("region", { name: "Dipakai semua Variant" })).toBeVisible();
  await expect(e.getByRole("region", { name: "Selected Take" })).toHaveCount(0);

  await tab(e, "Take").click();
  await expect(e.getByRole("region", { name: "Selected Take" })).toBeVisible();

  // Keyboard: arrows move focus along the bar, Enter opens the focused tab.
  await tab(e, "Take").focus();
  await e.keyboard.press("ArrowRight");
  await expect(tab(e, "Video")).toBeFocused();
  await e.keyboard.press("Enter");
  await expect(tab(e, "Video")).toHaveAttribute("aria-selected", "true");
  await expect(e).toHaveURL(/tab=video/);

  await tab(e, "Produksi").click();
  await expect(e).toHaveURL(/tab=produksi/);
  await e.reload();
  await expect(tab(e, "Produksi")).toHaveAttribute("aria-selected", "true");
  await expect(e.getByRole("region", { name: "Produksi" })).toBeVisible();
  await expectNoAxeViolations(e);
});

test("a #shot-<id> link opens the tab that holds the Shot and scrolls to it", async ({ browser }) => {
  const e = await newPerson(browser, { width: 1440, height: 500 });
  await openStoryboard(e);
  const { brandId, variants } = await e.evaluate(async () => {
    const [, brandId, campaignId, adId] = location.pathname.match(/\/brands\/(\d+)\/campaigns\/(\d+)\/storyboards\/(\d+)/)!.map(Number);
    const ad = await (await fetch(`/api/v1/brands/${brandId}/campaigns/${campaignId}/ads/${adId}`)).json();
    return { brandId, variants: ad.ad.variants as { id: number; storyboardVersionId: number }[] };
  });
  const shotsOf = async (variant: number) =>
    e.evaluate(async ([b, v]) => ((await (await fetch(`/api/v1/brands/${b}/storyboard-versions/${v}`)).json()) as { shots: { id: number }[] }).shots.map((s) => s.id), [brandId, variants[variant]!.storyboardVersionId] as const);
  const base = e.url().split("?")[0]!;

  // A locked Variant: the bell's link, with no tab, opens Produksi (never Video) and scrolls the last Shot into view.
  const locked = await shotsOf(0);
  const last = locked.at(-1)!;
  await e.goto(`${base}?variant=${variants[0]!.id}#shot-${last}`);
  await expect(tab(e, "Produksi")).toHaveAttribute("aria-selected", "true");
  await expect(e.locator(`#shot-${last}`)).toBeInViewport();

  // The hash wins over a tab that does not hold the Shot.
  await e.goto(`${base}?variant=${variants[0]!.id}&tab=take#shot-${last}`);
  await expect(tab(e, "Produksi")).toHaveAttribute("aria-selected", "true");
  await expect(e.locator(`#shot-${last}`)).toBeInViewport();

  // A draft: the Shot list.
  const draft = await shotsOf(2);
  await e.goto(`${base}?variant=${variants[2]!.id}#shot-${draft.at(-1)}`);
  await expect(e.getByRole("region", { name: "Linimasa" })).toBeVisible();
  await expect(e.locator(`#shot-${draft.at(-1)}`)).toBeInViewport();

  // Back returns to where the person was, not to the Shot of the link.
  const scrollTop = () => e.locator("#main").evaluate((el) => el.scrollTop);
  await e.locator("#main").evaluate((el) => el.scrollTo(0, 10));
  await e.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Scene" }).click();
  await expect(e.getByRole("heading", { name: "Scene", level: 1 })).toBeVisible();
  await e.goBack();
  await expect(e.getByRole("region", { name: "Linimasa" })).toBeAttached();
  await expect.poll(scrollTop).toBe(10);
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`every tab is accessible and fits the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const page = await newPerson(browser, screen, theme);
      await openStoryboard(page);
      for (const name of ["Shot", "Produksi", "Take", "Video"]) {
        await tab(page, name).click();
        await expect(tab(page, name)).toHaveAttribute("aria-selected", "true");
        // The panel being left stays in the DOM, inert, until its exit transition ends.
        await expect(page.getByRole("tabpanel")).toHaveCount(1);
        await expect(page.getByRole("tabpanel")).toBeVisible();
        await expectNoHorizontalOverflow(page);
        await expectNoAxeViolations(page);
        if (name === "Video") {
          // The player fills its column: the panel's width less its 2 x 16 px of padding on a phone.
          const [video, panel] = await Promise.all([page.locator("video").boundingBox(), page.getByRole("tabpanel").boundingBox()]);
          expect(video!.width).toBeGreaterThanOrEqual(screen.width < 768 ? panel!.width - 2 : 200);
        }
        await shot(page, `${name.toLowerCase()}-${theme}-${screen.width}`);
      }
      await openVariant(page, 3);
      await shot(page, `draft-${theme}-${screen.width}`);
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
    });
  }
}
