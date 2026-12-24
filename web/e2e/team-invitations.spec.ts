import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

import { teamEnv as serverEnv } from "../playwright.config";

// Runs after pilot-shape.spec.ts (files run alphabetically, one worker): the Agency Admin exists by now.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const editorEmail = "editor@mitra.test";
const viewerEmail = "viewer@mitra.test";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

async function signIn(page: Page, email: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
}

/** A browser with its own cookies, like another person's computer. */
async function newPerson(browser: Browser) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
  return { context, page: await context.newPage() };
}

/** Opens the invitation form, picks the role, and returns the link shown once. */
async function invite(page: Page, email: string, role: string): Promise<string> {
  await page.getByRole("button", { name: "Undang orang" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Email").fill(email);
  await dialog.getByRole("radio", { name: role }).click();
  await dialog.getByRole("button", { name: "Buat undangan" }).click();
  const link = await dialog.getByLabel("Tautan undangan").inputValue();
  expect(link).toMatch(/\/invitation#[\w-]+$/);
  await expectNoAxeViolations(page);
  await dialog.getByRole("button", { name: "Selesai" }).click();
  await expect(dialog).toBeHidden();
  return link;
}

/** Accepts an Invitation as a new person and signs in. */
async function acceptAndSignIn(browser: Browser, link: string, email: string) {
  const { context, page } = await newPerson(browser);
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "Terima undangan" })).toBeVisible();
  await expect(page.getByText(email)).toBeVisible();
  await expectNoAxeViolations(page);
  await page.getByLabel("Kata sandi baru").fill(password);
  await page.getByLabel("Ulangi kata sandi").fill(password);
  await page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(page).toHaveURL(/\/login\?accepted=1$/);
  await signIn(page, email);
  await expect(page.getByText(email)).toBeVisible(); // the signed-in sidebar names the account
  return { context, page };
}

test("an Agency Admin invites an Editor and a Client Viewer, and both accept", async ({ page, browser }) => {
  let editorLink = "";
  let viewerLink = "";

  await test.step("create a Client and a Brand, then open the Brand", async () => {
    await page.goto("/clients");
    await signIn(page, adminEmail);
    await page.getByRole("button", { name: "Tambah Client" }).click();
    await page.getByRole("dialog").getByLabel("Nama Client").fill("Mitra Undangan");
    await page.getByRole("dialog").getByRole("button", { name: "Simpan Client" }).click();
    await expect(page).toHaveURL(/\/clients\/\d+$/); // a saved Client opens on its own page
    await page.getByRole("button", { name: "Tambah Brand" }).click();
    await page.getByRole("dialog").getByLabel("Nama Brand").fill("Brand Undangan");
    await page.getByRole("dialog").getByRole("button", { name: "Simpan Brand" }).click();
    await expect(page).toHaveURL(/\/brands\/\d+$/); // a saved Brand opens on its access page
    await expect(page.getByRole("heading", { name: "Brand Undangan", level: 1 })).toBeVisible();
    await expect(page.getByText("Belum ada anggota")).toBeVisible();
    await expect(page.getByText("Belum ada undangan")).toBeVisible();
    await expectNoAxeViolations(page);
  });

  await test.step("the form refuses a bad email inside the dialog", async () => {
    await page.getByRole("button", { name: "Undang orang" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Email").fill("bukan-email");
    await dialog.getByRole("button", { name: "Buat undangan" }).click();
    await expect(dialog.getByLabel("Email")).toHaveAccessibleDescription(/alamat email yang valid/);
    await expect(dialog.getByLabel("Email")).toHaveAttribute("aria-invalid", "true");
    await expectNoAxeViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
  });

  await test.step("invite an Editor and a Client Viewer; the links show once", async () => {
    editorLink = await invite(page, editorEmail, "Editor");
    viewerLink = await invite(page, viewerEmail, "Client Viewer");
    const rows = page.getByRole("listitem").filter({ hasText: "Menunggu" });
    await expect(rows).toHaveCount(2);
    await expect(rows.filter({ hasText: editorEmail })).toContainText("Editor");
    await expect(rows.filter({ hasText: viewerEmail })).toContainText("Client Viewer");
    await expect(page.getByText(/\/invitation#/)).toHaveCount(0); // no link is kept on the page
    await expectNoAxeViolations(page);
  });

  await test.step("a revoked Invitation shows as Dibatalkan and its link stops working", async () => {
    const revokedLink = await invite(page, "salah@mitra.test", "Publisher");
    const revoke = page.getByRole("button", { name: "Cabut undangan untuk salah@mitra.test" });
    const row = page.getByRole("listitem").filter({ hasText: "salah@mitra.test" });
    await revoke.click();
    const confirm = page.getByRole("dialog", { name: "Cabut undangan" });
    await expect(confirm).toContainText("salah@mitra.test");
    await expectNoAxeViolations(page);
    await confirm.getByRole("button", { name: "Batal" }).click();
    await expect(confirm).toBeHidden();
    await page.reload();
    await expect(revoke).toBeVisible(); // cancelling changed nothing
    await expect(row).not.toContainText("Dibatalkan");

    await revoke.click();
    await confirm.getByRole("button", { name: "Cabut undangan" }).click();
    await expect(row).toContainText("Dibatalkan");
    await expect(confirm).toBeHidden();

    const { context, page: stranger } = await newPerson(browser);
    await stranger.goto(revokedLink);
    await expect(stranger.getByRole("heading", { name: "Undangan tidak bisa dipakai" })).toBeVisible();
    await expect(stranger.getByRole("alert")).toContainText("Undangan ini sudah dibatalkan");
    await expectNoAxeViolations(stranger);
    await context.close();
  });

  const editor = await acceptAndSignIn(browser, editorLink, editorEmail);
  const viewer = await acceptAndSignIn(browser, viewerLink, viewerEmail);

  await test.step("the member list shows both people with their roles", async () => {
    await page.reload();
    const members = page.getByRole("listitem").filter({ hasText: /@mitra\.test/ });
    await expect(members.filter({ hasText: editorEmail }).filter({ hasText: "Diterima" })).toContainText("Editor");
    await expect(members.filter({ hasText: viewerEmail }).filter({ hasText: "Diterima" })).toContainText("Client Viewer");
    await expect(page.getByText("Belum ada anggota")).toBeHidden();
    await expectNoAxeViolations(page);
  });

  await test.step("an existing person claims a second Invitation while signed in", async () => {
    const second = await invite(page, editorEmail, "QC Reviewer");
    await editor.page.goto(second);
    await expect(editor.page.getByRole("heading", { name: "Terima undangan" })).toBeVisible();
    await expectNoAxeViolations(editor.page);
    await editor.page.getByRole("button", { name: "Terima undangan" }).click();
    await expect(editor.page.getByRole("heading", { name: "Undangan diterima" })).toBeVisible();
    await expect(editor.page.getByText("QC Reviewer di Brand Undangan")).toBeVisible();

    await page.reload();
    await expect(page.getByRole("listitem").filter({ hasText: editorEmail }).filter({ hasText: "QC Reviewer" }).first()).toContainText("Editor");
  });

  await test.step("a signed-out existing person signs in first; another account is turned away", async () => {
    const third = await invite(page, viewerEmail, "Brand Approver");
    const tab = await editor.context.newPage(); // a new tab: a link opened in a new tab loads the page afresh
    await tab.goto(third);
    await expect(tab.getByText(`Anda masuk sebagai ${editorEmail}`)).toBeVisible();
    await expectNoAxeViolations(tab);

    const { context, page: fresh } = await newPerson(browser);
    await fresh.goto(third);
    await expect(fresh.getByText("Email ini sudah punya akun")).toBeVisible();
    await expectNoAxeViolations(fresh);
    await fresh.getByRole("link", { name: "Masuk untuk menerima" }).click();
    await signIn(fresh, viewerEmail);
    await expect(fresh.getByRole("button", { name: "Terima undangan" })).toBeVisible();
    await fresh.getByRole("button", { name: "Terima undangan" }).click();
    await expect(fresh.getByText("Brand Approver di Brand Undangan")).toBeVisible();
    await context.close();
  });

  await editor.context.close();
  await viewer.context.close();
});

test("the Brand members page fits a 390 px phone", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/clients");
  await signIn(page, adminEmail);
  await page.getByRole("link", { name: /^Mitra Undangan/ }).click();
  await page.getByRole("link", { name: /Brand Undangan/ }).click();
  await expect(page.getByRole("heading", { name: "Brand Undangan", level: 1 })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);

  await page.getByRole("button", { name: "Undang orang" }).click();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
});
