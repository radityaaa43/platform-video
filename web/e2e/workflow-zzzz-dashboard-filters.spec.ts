import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { overviewEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-z-instagram-connection.spec.ts (files run alphabetically, one worker): Brand Katalog has Campaigns with Variants, and the
// Agency Admin has no assignment on it unless an earlier spec gave one. The Agency Admin self-assigns (ADR-0008), then combines the
// Dashboard filters: rows, totals and the lists behind the totals follow the same filters, which live in the URL. What the Dashboard
// holds per filter, and the held-material and Deliverable rules, are proved at the API seam in internal/api/dashboard_test.go.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a full-page screenshot named t147-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t147-${name}.png`), fullPage: true });
}

async function signedInAdmin(browser: Browser, viewport: { width: number; height: number } = screens[0], colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(adminEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

/** Self-assigns the Agency Admin to Brand Katalog as an Editor (a role that may read publication); an assignment from an earlier spec is fine. */
async function selfAssign(page: Page) {
  const { csrfToken } = (await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string };
  const headers = { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": csrfToken };
  const clients = (await (await page.request.get("/api/v1/clients")).json()) as { clients: { id: number }[] };
  for (const c of clients.clients) {
    const detail = (await (await page.request.get(`/api/v1/clients/${c.id}`)).json()) as { brands: { id: number; name: string }[] };
    const katalog = detail.brands.find((b) => b.name === "Brand Katalog");
    if (!katalog) continue;
    const res = await page.request.post(`/api/v1/brands/${katalog.id}/assignments`, { headers, data: { email: adminEmail, role: "editor" } });
    expect([204, 409]).toContain(res.status()); // 409: already assigned
    return;
  }
  throw new Error("Brand Katalog not found");
}

const filters = (page: Page) => page.getByRole("group", { name: "Filter Campaign" });
const campaigns = (page: Page) => page.getByRole("region", { name: "Campaign", exact: true });

/** The figure of the StatTile named `label`, as a number. */
async function tile(page: Page, label: string): Promise<number> {
  return Number(await campaigns(page).locator("dt", { hasText: new RegExp(`^${label}$`) }).locator("xpath=following-sibling::dd[1]").innerText());
}

/** The Campaign rows: links to a Campaign page, inside the section. */
const rows = (page: Page) => campaigns(page).getByRole("link", { name: /tenggat/ });

async function choose(page: Page, label: string, option: string | RegExp) {
  await filters(page).getByLabel(label, { exact: true }).click();
  await page.getByRole("option", { name: option }).click();
  await expect(page.getByRole("listbox")).toBeHidden(); // the page behind the popup is inert until it closes
}

test("an Agency Admin who self-assigned combines the Dashboard filters; rows, totals and the lists behind them agree, and the URL holds the filters", async ({ browser }) => {
  test.setTimeout(120_000);
  const page = await signedInAdmin(browser);
  await selfAssign(page);
  await page.goto("/dashboard");
  await expect(filters(page)).toBeVisible();

  await test.step("without filters the Campaign tile counts the rows", async () => {
    await expect(rows(page).first()).toBeVisible();
    expect(await tile(page, "Campaign")).toBe(await rows(page).count());
    expect(await tile(page, "Deliverable disetujui")).toBeGreaterThanOrEqual(0);
    await expect(campaigns(page)).not.toContainText(/biaya/i); // cost stays in its own box
  });

  await test.step("a Brand filter narrows the rows and is kept in the URL, also after a reload", async () => {
    await choose(page, "Brand", /Brand Katalog/);
    await expect(page).toHaveURL(/brandId=\d+/);
    const all = await rows(page).count();
    expect(all).toBeGreaterThan(0);
    expect(await tile(page, "Campaign")).toBe(all);
    for (const row of await rows(page).all()) await expect(row).toContainText("Brand Katalog");
    await page.reload();
    await expect(filters(page).getByLabel("Brand", { exact: true })).toContainText("Brand Katalog");
    expect(await rows(page).count()).toBe(all);
  });

  await test.step("a deadline that excludes every Campaign empties the rows and both totals; resetting brings them back", async () => {
    await filters(page).getByLabel("Tenggat sampai").fill("2000-01-01");
    await expect(page).toHaveURL(/deadline=2000-01-01/);
    await expect(campaigns(page).getByText("Tidak ada Campaign yang cocok")).toBeVisible();
    expect(await tile(page, "Deliverable disetujui")).toBe(0);
    expect(await tile(page, "Post tayang")).toBe(0);
    await campaigns(page).getByRole("link", { name: "Atur ulang filter" }).click();
    await expect(page).toHaveURL(/\/dashboard$/);
    await expect(rows(page).first()).toBeVisible();
  });

  await test.step("held material keeps only Campaigns that show it, each once", async () => {
    const before = await rows(page).count();
    await filters(page).getByRole("switch").click();
    await expect(page).toHaveURL(/held=true/);
    const held = await rows(page).count();
    expect(held).toBeLessThanOrEqual(before);
    expect(await tile(page, "Campaign")).toBe(held);
    await expect(campaigns(page).getByText("Materi tertahan", { exact: true })).toHaveCount(held);
    await filters(page).getByRole("switch").click();
    await expect(page).not.toHaveURL(/held=/);
  });

  await test.step("each total opens the list of its records, under the same filters", async () => {
    await choose(page, "Brand", /Brand Katalog/);
    await expect(page).toHaveURL(/brandId=\d+/);
    const deliverables = await tile(page, "Deliverable disetujui");
    const posts = await tile(page, "Post tayang");
    const dashboard = page.url();

    await campaigns(page).getByRole("link", { name: /Lihat daftar: Deliverable disetujui/ }).click();
    await expect(page).toHaveURL(/\/dashboard\/deliverables\?.*brandId=\d+/);
    await expect(page.getByRole("heading", { name: "Deliverable disetujui", level: 1 })).toBeVisible();
    await expect(page.getByRole("main").getByRole("listitem")).toHaveCount(deliverables);
    await page.goBack();
    await expect(page).toHaveURL(dashboard);

    await campaigns(page).getByRole("link", { name: /Lihat daftar: Post tayang/ }).click();
    await expect(page).toHaveURL(/\/dashboard\/posts\?.*brandId=\d+/);
    await expect(page.getByRole("heading", { name: "Post tayang", level: 1 })).toBeVisible();
    await expect(page.getByRole("main").getByRole("listitem")).toHaveCount(posts);
  });
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the filtered Dashboard and the lists behind its totals are accessible and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const page = await signedInAdmin(browser, screen, theme);
      await selfAssign(page);
      await page.goto("/dashboard?held=true&deadline=2099-12-31");
      await expect(filters(page).getByLabel("Tenggat sampai")).toHaveValue("2099-12-31");
      await expect(filters(page).getByRole("switch")).toBeChecked();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `dashboard-held-${theme}-${screen.width}`);

      await page.goto("/dashboard?deadline=2099-12-31");
      await expect(rows(page).first()).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `dashboard-${theme}-${screen.width}`);

      for (const [path, heading] of [["deliverables", "Deliverable disetujui"], ["posts", "Post tayang"]] as const) {
        await page.goto(`/dashboard/${path}?deadline=2099-12-31`);
        await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeVisible();
        await expectNoHorizontalOverflow(page);
        await expectNoAxeViolations(page);
        await shot(page, `${path}-${theme}-${screen.width}`);
      }
      await page.context().close();
    });
  }
}
