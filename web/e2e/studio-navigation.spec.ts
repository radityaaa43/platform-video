import { join } from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { shellEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";
import { adminEmail, call, signIn } from "./seed";

// Runs after first-agency-admin.spec.ts (files run alphabetically, one worker): the Agency Admin exists.
// Makes its own Client "Mitra Navigasi" and Brand Navigasi, with the admin as its Editor: the longest sidebar there is.
let brandId = 0;

test.beforeAll(async ({ browser }) => {
  const admin = await signIn(browser, serverEnv, adminEmail);
  const client = await call<{ id: number }>(admin, "POST", "/clients", { data: { name: "Mitra Navigasi" } });
  brandId = (await call<{ id: number }>(admin, "POST", `/clients/${client.id}/brands`, { data: { name: "Brand Navigasi" } })).id;
  await call(admin, "POST", `/brands/${brandId}/assignments`, { data: { email: adminEmail, role: "editor" } });
  await admin.page.context().close();
});

const sidebar = (page: Page) => page.locator("[data-sidebar='content']");
const current = (page: Page) => sidebar(page).locator("[aria-current='page']");
const scrollTop = (page: Page) => page.locator("#main").evaluate((el) => el.scrollTop);

/** How far the sidebar's top or bottom edge differs in colour from the plain sidebar, 0 to 255. The cue is all that draws there, between the labels and the right side. */
async function edgeShade(page: Page, edge: "top" | "bottom") {
  const box = (await sidebar(page).boundingBox())!;
  const clip = { x: box.x + box.width * 0.7, y: edge === "top" ? box.y : box.y + box.height - 1, width: 1, height: 1 };
  const png = (await page.screenshot({ clip })).toString("base64");
  return sidebar(page).evaluate(async (el, data) => {
    const context = new OffscreenCanvas(1, 1).getContext("2d")!;
    const read = () => [...context.getImageData(0, 0, 1, 1).data];
    context.fillStyle = getComputedStyle(el).getPropertyValue("--sidebar");
    context.fillRect(0, 0, 1, 1);
    const plain = read();
    context.drawImage(await createImageBitmap(new Blob([Uint8Array.from(atob(data), (c) => c.charCodeAt(0))])), 0, 0);
    return Math.max(...read().map((c, i) => Math.abs(c - plain[i]!)));
  }, png);
}

for (const colorScheme of ["light", "dark"] as const) {
  for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
    test(`every page under a Brand shows its menu, with the current item in view and a cue for the rest, ${colorScheme}, ${viewport.width}`, async ({ browser }) => {
      const { page } = await signIn(browser, serverEnv, adminEmail);
      await page.setViewportSize(viewport);
      await page.emulateMedia({ colorScheme });
      const openMenu = async () => {
        if (viewport.width < 768) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
      };
      const base = `/brands/${brandId}`;

      for (const [path, item] of [
        [base, "Ringkasan"],
        [`${base}/campaigns`, "Campaign"],
        [`${base}/approvals`, "Persetujuan"],
        [`${base}/publication`, "Publikasi"],
        [`${base}/performance-report`, "Performance Report"],
        [`${base}/products`, "Product"],
        [`${base}/scenes`, "Scene"],
        [`${base}/characters`, "Character"],
        [`${base}/voices`, "Voice"],
        [`${base}/claims`, "Klaim yang disetujui"],
        [`${base}/usage-grants`, "Izin pakai"],
        [`${base}/settings`, "Pengaturan Brand"],
        [`${base}/posts/999999`, "Publikasi"], // an error page keeps the menu too
      ] as const) {
        await test.step(path, async () => {
          await page.goto(path);
          await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
          await openMenu();
          await expect(page.getByRole("region", { name: "Brand", exact: true }).getByText("Brand Navigasi")).toBeVisible();
          await expect(current(page)).toHaveText(item);
          await expect(current(page)).toBeInViewport({ ratio: 1 });
        });
      }

      await test.step("an edge with more items beyond it is shaded, and an edge without is not", async () => {
        await page.goto(`${base}`);
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        await openMenu();
        await expect(current(page)).toHaveText("Ringkasan"); // not the last item: its highlight would touch the edge
        await expectNoAxeViolations(page);
        await sidebar(page).evaluate((el) => el.scrollTo(0, el.scrollHeight));
        await expect.poll(() => edgeShade(page, "top")).toBeGreaterThan(20);
        await expect.poll(() => edgeShade(page, "bottom")).toBeLessThan(5);
        if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `sidebar-end-${colorScheme}-${viewport.width}.png`) });
        await sidebar(page).evaluate((el) => el.scrollTo(0, 0));
        await expect.poll(() => edgeShade(page, "top")).toBeLessThan(5);
        await expect.poll(() => edgeShade(page, "bottom")).toBeGreaterThan(20);
        if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `sidebar-start-${colorScheme}-${viewport.width}.png`) });
      });

      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
      await page.context().close();
    });
  }
}

test("a new page starts at the top, Back and Forward return to the place, and a change within a page keeps it", async ({ browser }) => {
  const { page } = await signIn(browser, serverEnv, adminEmail);
  await page.setViewportSize({ width: 1440, height: 400 }); // short, so every page scrolls
  const main = page.locator("#main");
  const heading = (name: string) => page.getByRole("heading", { name, level: 1 });

  await page.goto(`/brands/${brandId}/settings`);
  await expect(heading("Pengaturan Brand")).toBeVisible();
  await main.evaluate((el) => el.scrollTo(0, 300));
  await sidebar(page).getByRole("link", { name: "Performance Report" }).click();
  await expect(heading("Performance Report")).toBeInViewport();
  expect(await scrollTop(page)).toBe(0);

  await test.step("a filter on the same page keeps the position", async () => {
    await main.evaluate((el) => el.scrollTo(0, 40));
    await main.locator("a[href*='period=7d']").click();
    await expect(main.locator("a[href*='period=7d']")).toHaveAttribute("aria-current", "true"); // the filtered page is on screen
    expect(await scrollTop(page)).toBe(40);
    await page.goBack();
    await expect(page).toHaveURL(/performance-report$/);
  });

  await page.goBack();
  await expect(heading("Pengaturan Brand")).toBeAttached();
  await expect.poll(() => scrollTop(page)).toBe(300);

  await page.goForward();
  await expect(heading("Performance Report")).toBeAttached();
  await expect.poll(() => scrollTop(page)).toBe(40);
  await page.context().close();
});
