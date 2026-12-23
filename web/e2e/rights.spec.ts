import { expect, test, type Page } from "@playwright/test";

import { libraryEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";
import { call, picture, signIn } from "./seed";

// Runs after products-skus.spec.ts (files run alphabetically, one worker): Brand Katalog, its manager and viewer,
// and the SKU "Rose Lipstick / Rose 02" exist by now.
const adminEmail = "admin@agency.test";
const managerEmail = "manager@katalog.test";
const viewerEmail = "viewer@katalog.test";
const password = "correct horse battery";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

async function signedIn(browser: import("@playwright/test").Browser, email: string, viewport = { width: 1280, height: 800 }) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).toHaveURL(/\/dashboard$/); // the sidebar, and so the email, is collapsed on a phone
  return { context, page };
}

/** The Brand's sections live in the sidebar, which is a sheet on a phone. */
async function openSection(page: Page, section: string) {
  const trigger = page.getByRole("button", { name: "Buka atau tutup navigasi" });
  if (await trigger.isVisible()) await trigger.click();
  await page.getByRole("navigation", { name: "Klaim & izin" }).getByRole("link", { name: section }).click();
}

async function openBrandSection(page: Page, section: string) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  // The shell closes the phone's sheet on every path change: a trigger clicked before the Brand page has rendered opens a sheet the navigation then closes.
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await expect(page.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
  await openSection(page, section);
  await expect(page.getByRole("heading", { name: section, level: 1 })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Breadcrumb" })).toContainText(`Brand Katalog${section}`);
}

/** A Client Viewer's menu leaves these pages out, but a direct request still gets the read-only page. */
async function openAsViewer(page: Page, path: string) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await expect(page.getByRole("navigation", { name: "Klaim & izin" })).toHaveCount(0);
  await page.goto(`${page.url()}/${path}`);
}

test("an Account Manager records, versions and revokes Approved Claims that a Client Viewer only reads", async ({ browser }) => {
  const manager = await signedIn(browser, managerEmail);
  const m = manager.page;

  await test.step("the Brand starts without claims", async () => {
    await openBrandSection(m, "Klaim yang disetujui");
    await expect(m.getByText("Belum ada klaim yang disetujui")).toBeVisible();
    await expectNoAxeViolations(m);
  });

  await test.step("an incomplete claim is refused before it is sent", async () => {
    await m.getByRole("button", { name: "Tambah klaim" }).click();
    const dialog = m.getByRole("dialog");
    await dialog.getByRole("button", { name: "Simpan klaim" }).click();
    await expect(dialog.getByRole("alert")).toHaveText("Isi teks klaim.");
    await expectNoAxeViolations(m);
  });

  await test.step("a claim scoped to one SKU is saved", async () => {
    const dialog = m.getByRole("dialog");
    await dialog.getByLabel("Teks klaim").fill("Tahan air selama 12 jam");
    await dialog.getByLabel("Sumber").fill("Hasil uji laboratorium 2026");
    await dialog.getByRole("radio", { name: "SKU tertentu" }).click();
    await dialog.getByRole("button", { name: "Simpan klaim" }).click();
    await expect(dialog.getByRole("alert")).toHaveText("Pilih sedikitnya satu Product atau SKU untuk cakupan ini.");
    await dialog.getByRole("checkbox", { name: "Rose Lipstick / Rose 02" }).click();
    await dialog.getByLabel("Berlaku mulai").fill("2020-01-01T00:00");
    await dialog.getByLabel("Berlaku sampai").fill("2099-01-01T00:00");
    await expectNoAxeViolations(m);
    await dialog.getByRole("button", { name: "Simpan klaim" }).click();
    await expect(dialog).toBeHidden();
    const claim = m.getByRole("listitem").filter({ hasText: "Tahan air selama 12 jam" });
    await expect(claim.locator('[data-slot="badge"]')).toHaveText("Berlaku");
    await expect(claim.getByText("SKU: Rose Lipstick / Rose 02")).toBeVisible();
    await expect(claim.getByText("Hasil uji laboratorium 2026")).toBeVisible();
    await expectNoAxeViolations(m);
  });

  await test.step("a new version replaces the claim and keeps its history count", async () => {
    await m.getByRole("button", { name: "Versi baru untuk klaim Tahan air selama 12 jam" }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog.getByLabel("Teks klaim")).toHaveValue("Tahan air selama 12 jam");
    await dialog.getByLabel("Teks klaim").fill("Tahan air selama 8 jam");
    await dialog.getByRole("radio", { name: "Seluruh Brand" }).click();
    await dialog.getByRole("button", { name: "Simpan versi baru" }).click();
    await expect(dialog).toBeHidden();
    const claim = m.getByRole("listitem").filter({ hasText: "Tahan air selama 8 jam" });
    await expect(claim.getByText("Seluruh Brand")).toBeVisible();
    await expect(claim.getByText("Versi 2")).toBeVisible();
  });

  await test.step("a Client Viewer reads the claim and cannot change it", async () => {
    const viewer = await signedIn(browser, viewerEmail);
    await openAsViewer(viewer.page, "claims");
    await expect(viewer.page.getByText("Tahan air selama 8 jam")).toBeVisible();
    await expect(viewer.page.getByText("Anda hanya bisa melihat klaim yang disetujui di Brand ini.")).toBeVisible();
    await expect(viewer.page.getByRole("button", { name: /klaim|Versi baru|Cabut/ })).toHaveCount(0);
    await expectNoAxeViolations(viewer.page);
    await viewer.context.close();
  });

  await test.step("revoking ends the claim", async () => {
    await m.getByRole("button", { name: "Cabut klaim Tahan air selama 8 jam" }).click();
    await expectNoAxeViolations(m);
    await m.getByRole("dialog").getByRole("button", { name: "Cabut klaim", exact: true }).click();
    await expect(m.getByRole("dialog")).toBeHidden();
    const claim = m.getByRole("listitem").filter({ hasText: "Tahan air selama 8 jam" });
    await expect(claim.locator('[data-slot="badge"]')).toHaveText("Dicabut");
    await expect(claim.getByRole("button")).toHaveCount(0);
    await expectNoAxeViolations(m);
  });
  await manager.context.close();
});

test("an Agency Admin records Usage Grants and revokes the face and the Voice separately", async ({ browser }) => {
  // No page makes an Agency-owned Character or Voice yet, so they come in over the API.
  const api = await signIn(browser, serverEnv, adminEmail);
  await call(api, "POST", "/agency/characters", { multipart: { name: "Maya", file: picture("maya.png", "testsrc=size=512x640") } });
  await call(api, "POST", "/agency/voices", { data: { name: "Suara Agency" } });
  await api.page.context().close();

  const admin = await signedIn(browser, adminEmail);
  const a = admin.page;

  await test.step("without a Brand Assignment the Agency Admin cannot open the Brand's Usage Grants", async () => {
    await a.goto("/brands");
    await expect(a.getByText("Belum ada Brand")).toBeVisible();
  });

  await test.step("once assigned to the Brand, the Agency Admin reaches its Usage Grants", async () => {
    await a.goto("/clients");
    await a.getByRole("link", { name: /Mitra Katalog/ }).click();
    await a.getByRole("link", { name: /Brand Katalog/ }).click();
    await a.getByRole("button", { name: "Undang orang" }).click();
    const invitation = a.getByRole("dialog");
    await invitation.getByLabel("Email").fill(adminEmail);
    await invitation.getByRole("radio", { name: "Editor" }).click();
    await invitation.getByRole("button", { name: "Buat undangan" }).click();
    const link = await invitation.getByLabel("Tautan undangan").inputValue();
    await invitation.getByRole("button", { name: "Selesai" }).click();
    await a.goto(link);
    await a.getByRole("button", { name: "Terima undangan" }).click();
    await expect(a.getByRole("heading", { name: "Undangan diterima" })).toBeVisible();
    await openBrandSection(a, "Izin pakai");
    await expect(a.getByText("Belum ada izin pakai")).toBeVisible();
    await expectNoAxeViolations(a);
  });

  async function record(kind: "Character (wajah)" | "Voice (suara)", label: string, asset: string) {
    await a.getByRole("button", { name: "Catat izin pakai" }).click();
    const dialog = a.getByRole("dialog");
    await dialog.getByRole("radio", { name: kind }).click();
    await dialog.getByLabel(label).click();
    const option = a.getByRole("option");
    await expect(option).toHaveText([asset]); // only the Agency's assets of the chosen kind
    if (label === "Nama Character") await expect(option.locator("img")).toHaveJSProperty("naturalWidth", 512);
    await expectNoAxeViolations(a);
    await option.click();
    await expect(a.getByRole("listbox")).toBeHidden();
    await expect(dialog.getByLabel(label)).toContainText(asset);
    await dialog.getByLabel("Lingkup izin").fill("Kampanye skincare di media sosial");
    await dialog.getByLabel("Berlaku mulai").fill("2020-01-01T00:00");
    await dialog.getByLabel("Berlaku sampai").fill("2099-01-01T00:00");
    await dialog.getByRole("button", { name: "Simpan izin pakai" }).click();
    await expect(dialog).toBeHidden();
  }

  await test.step("an incomplete grant is refused, then a face grant and a Voice grant are recorded", async () => {
    await a.getByRole("button", { name: "Catat izin pakai" }).click();
    const dialog = a.getByRole("dialog");
    await dialog.getByRole("button", { name: "Simpan izin pakai" }).click();
    await expect(dialog.getByRole("alert")).toHaveText(["Pilih satu Character.", "Isi lingkup izin.", "Isi tanggal mulai.", "Isi tanggal berakhir."]);
    await expect(dialog.getByLabel("Nama Character")).toBeFocused();
    await expect(dialog.getByLabel("Nama Character")).toHaveAccessibleDescription("Pilih satu Character.");
    await expect(dialog.getByLabel("Berlaku sampai")).toHaveAccessibleDescription("Isi tanggal berakhir.");
    await expectNoAxeViolations(a);
    await dialog.getByRole("radio", { name: "Voice (suara)" }).click();
    await expect(dialog.getByRole("alert")).toHaveText(["Isi lingkup izin.", "Isi tanggal mulai.", "Isi tanggal berakhir."]); // the asset error named a Character
    await a.keyboard.press("Escape");
    await expect(a.getByRole("dialog")).toBeHidden();
    await record("Character (wajah)", "Nama Character", "Maya");
    await record("Voice (suara)", "Nama Voice", "Suara Agency");
    await expect(a.getByRole("listitem").filter({ hasText: "Character (wajah)" })).toBeVisible();
    await expect(a.getByRole("listitem").filter({ hasText: "Voice (suara)" })).toBeVisible();
    await expectNoAxeViolations(a);
  });

  await test.step("revoking the face leaves the Voice active", async () => {
    await a.getByRole("button", { name: "Cabut izin Character (wajah) Maya" }).click();
    await a.getByRole("dialog").getByRole("button", { name: "Cabut izin", exact: true }).click();
    await expect(a.getByRole("dialog")).toBeHidden();
    const face = a.getByRole("listitem").filter({ hasText: "Character (wajah)" });
    const voice = a.getByRole("listitem").filter({ hasText: "Voice (suara)" });
    await expect(face.locator('[data-slot="badge"]')).toHaveText("Dicabut");
    await expect(voice.locator('[data-slot="badge"]')).toHaveText("Berlaku");
    await expect(voice.getByRole("button", { name: /Cabut izin/ })).toBeVisible();
  });
  await admin.context.close();

  await test.step("a Client Viewer reads the grants and cannot change them", async () => {
    const viewer = await signedIn(browser, viewerEmail);
    await openAsViewer(viewer.page, "usage-grants");
    await expect(viewer.page.getByRole("listitem").filter({ hasText: "Voice (suara)" })).toBeVisible();
    await expect(viewer.page.getByText("Anda hanya bisa melihat izin pakai di Brand ini.")).toBeVisible();
    await expect(viewer.page.getByRole("button", { name: /Catat|Cabut/ })).toHaveCount(0);
    await expectNoAxeViolations(viewer.page);
    await viewer.context.close();
  });
});

test("the claim and Usage Grant pages and their forms fit a 390 px phone", async ({ browser }) => {
  const { context, page } = await signedIn(browser, managerEmail, { width: 390, height: 844 });
  await openBrandSection(page, "Klaim yang disetujui");
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await page.getByRole("button", { name: "Tambah klaim" }).click();
  await page.getByRole("dialog").getByRole("radio", { name: "Product tertentu" }).click();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await page.keyboard.press("Escape");

  await openSection(page, "Izin pakai");
  await expect(page.getByRole("listitem").filter({ hasText: "Voice (suara)" })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await page.getByRole("button", { name: "Catat izin pakai" }).click();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await page.getByRole("dialog").getByLabel("Nama Character").click();
  await expect(page.getByRole("option", { name: "Maya" })).toBeInViewport();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await context.close();
});
