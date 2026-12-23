import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { viewsEnv as serverEnv } from "../playwright.config";

// Runs after workflow-video-versions-tabs.spec.ts (files run alphabetically, one worker): Brand Katalog has its Account Manager,
// Editor, QC Reviewer and Client Viewer, a locked and produced Storyboard, and the Agency Admin holds no assignment on it. This file adds a Brand
// Approver and checks what each role is shown and where the way back leads.
const adminEmail = "admin@agency.test";
const reviewerEmail = "qc@katalog.test";
const viewerEmail = "viewer@katalog.test";
const approverEmail = "approver@katalog.test";
const soloEditorEmail = "solo@katalog.test"; // an Editor and nothing else: editor@katalog.test also holds QC Reviewer by now
const password = "correct horse battery";
const message = "Serum Rose lembap 14 hari";

const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t77-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t77-${name}.png`) });
}

async function signIn(page: Page, email: string) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
}

async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0], colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await signIn(page, email);
  return page;
}

const mainNav = (page: Page) => page.getByRole("navigation", { name: "Navigasi utama" });
const brandCard = (page: Page) => page.getByRole("region", { name: "Brand", exact: true });

/** The Agency Admin's page for Brand Katalog (members and invitations), and its id. */
async function openKatalogAccess(page: Page) {
  await page.goto("/clients");
  await page.getByRole("link", { name: /^Mitra Katalog/ }).click();
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
  return Number(page.url().match(/\/brands\/(\d+)/)![1]);
}

async function invite(page: Page, email: string, role: string): Promise<string> {
  await page.getByRole("button", { name: "Undang orang" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Email").fill(email);
  await dialog.getByRole("radio", { name: role }).click();
  await dialog.getByRole("button", { name: "Buat undangan" }).click();
  const link = await dialog.getByLabel("Tautan undangan").inputValue();
  await dialog.getByRole("button", { name: "Selesai" }).click();
  await expect(dialog).toBeHidden();
  return link;
}

async function accept(browser: Browser, link: string) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
  const page = await context.newPage();
  await page.goto(link);
  await page.getByLabel("Kata sandi baru").fill(password);
  await page.getByLabel("Ulangi kata sandi").fill(password);
  await page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(page).toHaveURL(/\/login\?accepted=1$/);
  await context.close();
}

/** The id of Brand Katalog for someone assigned to it, read from their own Brands (a failed test restarts the worker, so nothing is kept between tests). */
async function katalogId(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  return Number(page.url().match(/\/brands\/(\d+)/)![1]);
}

/** The id of Brand Yatim, which the Agency Admin created and holds no assignment on. */
async function yatimId(admin: Page) {
  await admin.goto("/clients");
  await admin.getByRole("link", { name: /^Mitra Katalog/ }).click();
  await admin.getByRole("link", { name: /Brand Yatim/ }).click();
  await expect(admin.getByRole("heading", { name: "Brand Yatim", level: 1 })).toBeVisible();
  return Number(admin.url().match(/\/brands\/(\d+)/)![1]);
}

test("the Agency Admin invites a Brand Approver and an Editor; the access page has one primary action", async ({ browser }) => {
  const admin = await newPerson(browser, adminEmail);
  await openKatalogAccess(admin);

  await test.step("Undang orang is the only button in the header; the other actions sit in a menu", async () => {
    const header = admin.locator("header").filter({ has: admin.getByRole("heading", { name: "Brand Katalog", level: 1 }) });
    await expect(header.getByRole("button")).toHaveCount(2); // Undang orang and the menu
    await expect(header.getByRole("button", { name: "Undang orang" })).toBeVisible();
    await expect(header.getByRole("button", { name: "Beri akses" })).toHaveCount(0);
    await header.getByRole("button", { name: "Aksi lain" }).click();
    await expect(admin.getByRole("menuitem", { name: "Beri akses" })).toBeVisible();
    await expect(admin.getByRole("menuitem", { name: "Tetapkan diri saya" })).toBeVisible();
    await expectNoAxeViolations(admin);
    await shot(admin, "access-menu-1440");
    await admin.getByRole("menuitem", { name: "Beri akses" }).click();
    await expect(admin.getByRole("dialog").getByRole("heading", { name: "Beri akses ke Brand Katalog" })).toBeVisible();
    await admin.keyboard.press("Escape");
    await expect(admin.getByRole("dialog")).toBeHidden();
  });

  // The Client Viewer was invited by an earlier spec.
  const approverLink = await invite(admin, approverEmail, "Brand Approver");
  const soloLink = await invite(admin, soloEditorEmail, "Editor");
  await accept(browser, approverLink);
  await accept(browser, soloLink);

  await test.step("a Brand the Agency Admin holds no assignment on", async () => {
    await admin.goto("/clients");
    await admin.getByRole("link", { name: /^Mitra Katalog/ }).click();
    await admin.getByRole("button", { name: "Tambah Brand" }).click();
    await admin.getByRole("dialog").getByLabel("Nama Brand").fill("Brand Yatim");
    await admin.getByRole("dialog").getByRole("button", { name: "Simpan Brand" }).click();
    await expect(admin).toHaveURL(/\/brands\/\d+$/); // a saved Brand opens on its access page
  });
  await admin.context().close();
});

test("an Agency Admin without an assignment on a Brand is offered the assignment, not a 404", async ({ browser }) => {
  const admin = await newPerson(browser, adminEmail);
  const brandId = await yatimId(admin);
  for (const page of ["products", "campaigns", "settings"]) {
    await admin.goto(`/brands/${brandId}/${page}`);
    await expect(admin.getByText("Anda belum ditugaskan ke Brand ini", { exact: true })).toBeVisible();
    await expect(admin.getByRole("heading", { name: "Halaman tidak ditemukan" })).toHaveCount(0);
  }
  await expect(admin.getByRole("button", { name: "Tetapkan diri saya" })).toBeVisible();
  await expectNoAxeViolations(admin);
  await shot(admin, "unassigned-1440");
  await admin.getByRole("button", { name: "Tetapkan diri saya" }).click();
  await expect(admin.getByRole("dialog").getByRole("radio", { name: "Editor" })).toBeVisible();
  await expectNoAxeViolations(admin);
  await admin.keyboard.press("Escape");

  await test.step("the Performance Report is one link away, on desktop and mobile", async () => {
    await admin.goto(`/brands/${brandId}/products`);
    await admin.getByRole("link", { name: "Lihat Performance Report" }).click();
    await expect(admin).toHaveURL(new RegExp(`/brands/${brandId}/performance-report`));
    await expect(admin.getByRole("heading", { name: "Performance Report", level: 1 })).toBeVisible();
    await expect(admin.getByText("Halaman tidak ditemukan")).toHaveCount(0);
    await expectNoAxeViolations(admin);
    await shot(admin, "unassigned-report-1440");

    await admin.setViewportSize(screens[1]);
    await admin.goto(`/brands/${brandId}/products`);
    await expect(admin.getByRole("link", { name: "Lihat Performance Report" })).toBeVisible();
    await expectNoHorizontalOverflow(admin);
    await expectNoAxeViolations(admin);
    await shot(admin, "unassigned-390");
    await admin.getByRole("link", { name: "Lihat Performance Report" }).click();
    await expect(admin.getByRole("heading", { name: "Performance Report", level: 1 })).toBeVisible();
    await expectNoHorizontalOverflow(admin);
    await shot(admin, "unassigned-report-390");
    await admin.setViewportSize(screens[0]);
  });

  await test.step("a Brand that does not exist is still the plain not-found page", async () => {
    await admin.goto("/brands/999999/products");
    await expect(admin.getByRole("heading", { name: "Halaman tidak ditemukan", level: 1 })).toBeVisible();
    await expect(admin.getByText("Anda belum ditugaskan ke Brand ini")).toHaveCount(0);
  });

  await test.step("an address that matches nothing is answered inside the shell, with the way back for Agency staff", async () => {
    await admin.goto("/ada-yang-tidak-ada");
    await expect(admin.getByRole("heading", { name: "Halaman tidak ditemukan", level: 1 })).toBeVisible();
    await expect(mainNav(admin)).toBeVisible();
    await expect(admin.getByRole("link", { name: "Kembali ke daftar Client" })).toHaveAttribute("href", "/clients");
    await expect(mainNav(admin).getByRole("link", { name: "Antrean QC" })).toHaveCount(0); // not a QC Reviewer anywhere
    await expectNoAxeViolations(admin);
  });
  await admin.context().close();
});

test("an Editor has no QC queue link and goes back to their Brands; a QC Reviewer has the link", async ({ browser }) => {
  const editor = await newPerson(browser, soloEditorEmail);
  const brandId = await katalogId(editor);
  await expect(mainNav(editor).getByRole("link", { name: "Brand saya" })).toBeVisible();
  await expect(mainNav(editor).getByRole("link", { name: "Antrean QC" })).toHaveCount(0);
  await expect(mainNav(editor).getByRole("link", { name: "Client" })).toHaveCount(0);
  await editor.goto("/users");
  await expect(editor.getByRole("heading", { name: "Halaman tidak ditemukan", level: 1 })).toBeVisible();
  await expect(editor.getByRole("link", { name: "Kembali ke Brand saya" })).toHaveAttribute("href", "/brands");
  await editor.goto("/ada-yang-tidak-ada");
  await expect(editor.getByRole("link", { name: "Kembali ke Brand saya" })).toHaveAttribute("href", "/brands");
  await expectNoAxeViolations(editor);

  await editor.goto(`/brands/${brandId}/settings`);
  await expect(brandCard(editor).getByText("Editor", { exact: true })).toBeVisible();
  await expect(editor.getByRole("region", { name: "Generation Limit" })).toBeVisible();
  await expect(editor.getByRole("region", { name: "Publikasi" })).toBeVisible();
  await editor.context().close();

  const reviewer = await newPerson(browser, reviewerEmail);
  await expect(mainNav(reviewer).getByRole("link", { name: "Antrean QC" })).toBeVisible();
  await reviewer.goto(`/brands/${await katalogId(reviewer)}/settings`);
  await expect(brandCard(reviewer).getByText("QC Reviewer", { exact: true })).toBeVisible();
  await reviewer.context().close();
});

for (const [role, email] of [
  ["Client Viewer", viewerEmail],
  ["Brand Approver", approverEmail],
] as const) {
  test(`a ${role} sees the reduced Brand settings and no production jargon`, async ({ browser }) => {
    const p = await newPerson(browser, email);
    await expect(mainNav(p).getByRole("link", { name: "Antrean QC" })).toHaveCount(0);
    const brandId = await katalogId(p);

    await test.step("the Brand card names the role", async () => {
      await p.goto(`/brands/${brandId}/products`);
      await expect(brandCard(p).getByText(role, { exact: true })).toBeVisible();
    });

    await test.step("Pengaturan Brand has no Generation Limit and no Auto Publication", async () => {
      await p.goto(`/brands/${brandId}/settings`);
      await expect(p.getByRole("heading", { name: "Pengaturan Brand", level: 1 })).toBeVisible();
      await expect(p.getByRole("region", { name: "Persetujuan dan QC" })).toBeVisible();
      await expect(p.getByRole("region", { name: "Orang yang berwenang" })).toBeVisible();
      await expect(p.getByRole("region", { name: "Generation Limit" })).toHaveCount(0);
      await expect(p.getByRole("region", { name: "Publikasi" })).toHaveCount(0);
      await expect(p.getByText("Terbitkan otomatis")).toHaveCount(0);
      await expect(p.getByText("Publisher yang berwenang")).toHaveCount(0);
      await expectNoAxeViolations(p);
    });

    await test.step("a Storyboard shows the Shots without Production Route or sharing", async () => {
      await p.goto(`/brands/${brandId}/campaigns`);
      await p.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
      await p.getByRole("link", { name: new RegExp(message) }).click();
      await expect(p.getByRole("heading", { name: message, level: 1 })).toBeVisible();
      await expect(p.getByRole("region", { name: "Shot" })).toBeVisible();
      await expect(p.getByText(/Full-AI|Hybrid|Real Footage|Motion Transfer/)).toHaveCount(0);
      await expect(p.getByText(/Dibagikan ke \d+ Variant|Milik Variant ini/)).toHaveCount(0);
      await expectNoAxeViolations(p);
    });

    await test.step("a page that is not theirs leads back to their Brands", async () => {
      await p.goto("/audit");
      await expect(p.getByRole("heading", { name: "Halaman tidak ditemukan", level: 1 })).toBeVisible();
      await expect(p.getByRole("link", { name: "Kembali ke Brand saya" })).toHaveAttribute("href", "/brands");
    });
    await p.context().close();
  });
}

for (const theme of ["light", "dark"] as const) {
  for (const screen of screens) {
    test(`role views, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const name = (n: string) => `${n}-${theme}-${screen.width}`;
      const settle = async (page: Page, n: string) => {
        await expectNoAxeViolations(page);
        await expectNoHorizontalOverflow(page);
        await shot(page, name(n));
      };

      const admin = await newPerson(browser, adminEmail, screen, theme);
      const brandId = await yatimId(admin);
      await admin.goto(`/brands/${brandId}/products`);
      await expect(admin.getByText("Anda belum ditugaskan ke Brand ini", { exact: true })).toBeVisible();
      await settle(admin, "unassigned");
      await admin.goto("/brands/999999/settings");
      await expect(admin.getByRole("heading", { name: "Halaman tidak ditemukan", level: 1 })).toBeVisible();
      await settle(admin, "not-found");
      await openKatalogAccess(admin);
      await settle(admin, "access");
      await admin.context().close();

      const viewer = await newPerson(browser, viewerEmail, screen, theme);
      await viewer.goto(`/brands/${await katalogId(viewer)}/settings`);
      await expect(viewer.getByRole("heading", { name: "Pengaturan Brand", level: 1 })).toBeVisible();
      await settle(viewer, "viewer-settings");
      await viewer.context().close();
    });
  }
}
