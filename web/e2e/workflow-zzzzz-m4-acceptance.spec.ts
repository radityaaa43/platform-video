import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// The M4 acceptance journey (#150), one run per screen. It runs last (files run alphabetically, one worker), after the specs that
// built Brand Katalog: its TikTok Post is live (workflow-z-tiktok-manual-upload), the Publisher and the Client Viewer exist, and the
// Agency Admin has no assignment unless an earlier spec gave one.
//   1. The Publisher enters metrics on the Post: Views, Likes at 0, Comments left empty.
//   2. The Client Viewer reads them in the Performance Report: "Belum tersedia" for the empty metric, 0 for the zero, no cost anywhere.
//   3. The Agency Admin self-assigns (ADR-0008) and combines Dashboard filters; the rows and both totals agree.
// The rules behind each step are proved at the API seam (internal/api/metrics_test.go, report_test.go, dashboard_test.go).
const publisherEmail = "publisher@katalog.test";
const viewerEmail = "viewer@katalog.test";
const adminEmail = "admin@agency.test";
const password = "correct horse battery";

const screens = [
  { width: 1440, height: 900, views: "2000", shown: "2.000" },
  { width: 390, height: 844, views: "2100", shown: "2.100" },
] as const;

type Screen = (typeof screens)[number];

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a full-page screenshot named t150-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t150-${name}.png`), fullPage: true });
}

async function newPerson(browser: Browser, email: string, screen: Screen) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: { width: screen.width, height: screen.height } });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

async function katalogId(page: Page) {
  const res = await page.request.get("/api/v1/brands");
  return ((await res.json()) as { brands: { id: number; name: string }[] }).brands.find((b) => b.name === "Brand Katalog")!.id;
}

/** Self-assigns the Agency Admin to Brand Katalog as an Editor; an assignment from an earlier spec is fine. */
async function selfAssign(page: Page) {
  const { csrfToken } = (await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string };
  const res = await page.request.post(`/api/v1/brands/${await katalogId(page)}/assignments`, {
    headers: { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": csrfToken },
    data: { email: adminEmail, role: "editor" },
  });
  expect([204, 409]).toContain(res.status()); // 409: already assigned
}

const metricTile = (page: Page, label: string) => page.getByRole("region", { name: "Metrik terbaru" }).locator("dl > div").filter({ has: page.locator("dt", { hasText: label }) });
const postTile = (page: Page, label: string) =>
  page.getByRole("article", { name: /^TikTok @lumbung\.oat/ }).first().locator("dl > div").filter({ has: page.locator("dt", { hasText: label }) });

const filters = (page: Page) => page.getByRole("group", { name: "Filter Campaign" });
const campaigns = (page: Page) => page.getByRole("region", { name: "Campaign", exact: true });
const rows = (page: Page) => campaigns(page).getByRole("link", { name: /tenggat/ });

/** The figure of the StatTile named `label`, as a number. */
async function figure(page: Page, label: string): Promise<number> {
  return Number(await campaigns(page).locator("dt", { hasText: new RegExp(`^${label}$`) }).locator("xpath=following-sibling::dd[1]").innerText());
}

for (const screen of screens) {
  test(`the M4 journey: metrics entered, read in the Performance Report, filtered on the Dashboard, ${screen.width} px`, async ({ browser }) => {
    test.setTimeout(180_000);

    await test.step("the Publisher enters metrics, one left empty and one at 0", async () => {
      const p = await newPerson(browser, publisherEmail, screen);
      await p.goto(`/brands/${await katalogId(p)}/publication`);
      await expect(p.getByRole("heading", { name: "Publikasi", level: 1 })).toBeVisible();
      await p.getByRole("region", { name: "Jadwal publikasi" }).getByRole("listitem").filter({ hasText: "TikTok @lumbung.oat" }).getByRole("link", { name: /Lihat postingan/ }).click();
      await expect(p).toHaveURL(/\/posts\/\d+$/);
      await expect(p.getByRole("heading", { name: "Metrik terbaru", level: 2 })).toBeVisible();

      const form = p.getByRole("region", { name: "Catat metrik" });
      await expect(form).toBeVisible();
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p); // the metric form
      await shot(p, `form-${screen.width}`);

      await form.getByLabel("Views").fill(screen.views);
      await form.getByLabel("Likes").fill("0");
      await form.getByLabel("Comments").fill("");
      await form.getByRole("button", { name: "Simpan metrik" }).click();
      await expect(p.getByText("Metrik disimpan.")).toBeVisible();
      await expect(metricTile(p, "Views")).toContainText(screen.shown);
      await expect(metricTile(p, "Likes").locator("dd").first()).toHaveText("0");
      await expect(metricTile(p, "Likes")).not.toContainText("Belum tersedia");
      await expect(metricTile(p, "Comments")).toContainText("Belum tersedia");
      await expectNoAxeViolations(p);
      await shot(p, `form-saved-${screen.width}`);
      await p.context().close();
    });

    await test.step("the Client Viewer tells the empty metric from the zero, and sees no cost", async () => {
      const v = await newPerson(browser, viewerEmail, screen);
      const id = await katalogId(v);
      await v.goto(`/brands/${id}/performance-report`);
      await expect(v.getByRole("heading", { name: "Performance Report", level: 1 })).toBeVisible();
      await expect(postTile(v, "Views")).toContainText(screen.shown);
      await expect(postTile(v, "Likes").locator("dd").first()).toHaveText("0");
      await expect(postTile(v, "Likes")).not.toContainText("Belum tersedia");
      await expect(postTile(v, "Comments")).toContainText("Belum tersedia");
      await expect(v.locator("body")).not.toContainText(/\bbiaya\b|\bcost\b|US\$|\bRp\b/i);
      const api = await v.request.get(`/api/v1/brands/${id}/performance-report?from=2020-01-01&to=2099-12-31`);
      expect(api.status()).toBe(200);
      expect((await api.text()).toLowerCase()).not.toContain("cost");
      await expectNoHorizontalOverflow(v);
      await expectNoAxeViolations(v); // the Performance Report
      await shot(v, `report-${screen.width}`);
      await v.context().close();
    });

    await test.step("the Agency Admin, self-assigned, combines Dashboard filters; rows and totals agree", async () => {
      const a = await newPerson(browser, adminEmail, screen);
      await selfAssign(a);
      await a.goto("/dashboard");
      await expect(filters(a)).toBeVisible();
      await expect(rows(a).first()).toBeVisible();

      await filters(a).getByLabel("Brand", { exact: true }).click();
      await a.getByRole("option", { name: /Brand Katalog/ }).click();
      await expect(a.getByRole("listbox")).toBeHidden(); // the page behind the popup is inert until it closes
      await expect(a).toHaveURL(/brandId=\d+/);
      await filters(a).getByLabel("Tenggat sampai").fill("2099-12-31");
      await expect(a).toHaveURL(/deadline=2099-12-31/);

      const count = await rows(a).count();
      expect(count).toBeGreaterThan(0);
      for (const row of await rows(a).all()) await expect(row).toContainText("Brand Katalog");
      expect(await figure(a, "Campaign")).toBe(count);
      const posts = await figure(a, "Post terbit");
      expect(posts).toBeGreaterThan(0); // the live TikTok Post
      await expectNoHorizontalOverflow(a);
      await expectNoAxeViolations(a); // the filtered Dashboard
      await shot(a, `dashboard-${screen.width}`);

      await filters(a).getByRole("switch").click(); // held material joins the same filters
      await expect(a).toHaveURL(/held=true/);
      await expect(a).toHaveURL(/brandId=\d+.*deadline=2099-12-31|deadline=2099-12-31.*brandId=\d+/);
      const held = await rows(a).count();
      expect(held).toBeLessThanOrEqual(count);
      await expect.poll(() => figure(a, "Campaign")).toBe(held);
      await expect(campaigns(a).getByText("Materi tertahan", { exact: true })).toHaveCount(held);
      await expectNoAxeViolations(a); // the Dashboard under all three filters
      await filters(a).getByRole("switch").click();
      await expect(a).not.toHaveURL(/held=/);
      await expect(rows(a)).toHaveCount(count);

      const deliverables = await figure(a, "Deliverable disetujui");
      await campaigns(a).getByRole("link", { name: /Lihat daftar: Post terbit/ }).click();
      await expect(a.getByRole("heading", { name: "Post terbit", level: 1 })).toBeVisible();
      await expect(a.getByRole("main").getByRole("listitem")).toHaveCount(posts);
      await a.goBack();
      await campaigns(a).getByRole("link", { name: /Lihat daftar: Deliverable disetujui/ }).click();
      await expect(a.getByRole("heading", { name: "Deliverable disetujui", level: 1 })).toBeVisible();
      await expect(a.getByRole("main").getByRole("listitem")).toHaveCount(deliverables);
      await a.context().close();
    });
  });
}
