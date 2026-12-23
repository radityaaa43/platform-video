import { expect, test, type Browser, type Page } from "@playwright/test";

import { serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after pilot-shape.spec.ts (files run alphabetically, one worker): the Agency Admin exists by now.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const managerEmail = "manager@mandat.test";
const editorEmail = "editor@mandat.test";
const approverEmail = "approver@mandat.test";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

async function signIn(page: Page, email: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
}

/** Opens the invitation form, picks the role, and returns the link shown once. */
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

/** Accepts an Invitation as a new person in their own browser context and signs in. */
async function acceptAndSignIn(browser: Browser, link: string, email: string, viewport?: { width: number; height: number }) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", ...(viewport ? { viewport } : {}) });
  const page = await context.newPage();
  await page.goto(link);
  await page.getByLabel("Kata sandi baru").fill(password);
  await page.getByLabel("Ulangi kata sandi").fill(password);
  await page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(page).toHaveURL(/\/login\?accepted=1$/);
  await signIn(page, email);
  await expect(page.getByText(email)).toBeVisible();
  return { context, page };
}

async function openSettings(page: Page, viaMenu = true) {
  if (viaMenu) await page.getByRole("link", { name: "Brand saya", exact: true }).click(); // the menu is collapsed on a phone
  await page.getByRole("link", { name: /Brand Mandat/ }).click();
  if (viaMenu) await page.getByRole("link", { name: "Pengaturan Brand" }).click();
  else {
    await page.waitForURL(/\/brands\/\d+$/);
    await page.goto(`${page.url()}/settings`); // the sidebar is a sheet on a phone
  }
  await expect(page.getByRole("heading", { name: "Pengaturan Brand", level: 1 })).toBeVisible();
}

const approvalSwitch = (page: Page) => page.getByRole("switch", { name: "Persetujuan Brand dan QC manusia wajib" });

test("an Account Manager versions the Brand Mandate that other roles only read", async ({ page, browser }) => {
  let managerLink = "";
  let editorLink = "";
  let approverLink = "";

  await test.step("the Agency Admin sets up a Brand and invites a manager, an editor and an approver", async () => {
    await page.goto("/clients");
    await signIn(page, adminEmail);
    await page.getByRole("button", { name: "Tambah Client" }).click();
    await page.getByRole("dialog").getByLabel("Nama Client").fill("Mitra Mandat");
    await page.getByRole("dialog").getByRole("button", { name: "Simpan Client" }).click();
    await expect(page).toHaveURL(/\/clients\/\d+$/); // a saved Client opens on its own page
    await page.getByRole("button", { name: "Tambah Brand" }).click();
    await page.getByRole("dialog").getByLabel("Nama Brand").fill("Brand Mandat");
    await page.getByRole("dialog").getByRole("button", { name: "Simpan Brand" }).click();
    await expect(page).toHaveURL(/\/brands\/\d+$/); // a saved Brand opens on its access page
    managerLink = await invite(page, managerEmail, "Account Manager");
    editorLink = await invite(page, editorEmail, "Editor");
    approverLink = await invite(page, approverEmail, "Brand Approver");
  });

  const editor = await acceptAndSignIn(browser, editorLink, editorEmail);
  const approver = await acceptAndSignIn(browser, approverLink, approverEmail);
  const manager = await acceptAndSignIn(browser, managerLink, managerEmail);
  const m = manager.page;

  await test.step("a new Brand shows the default mandate as version 1", async () => {
    await openSettings(m);
    await expect(m.getByText("Versi 1", { exact: true })).toBeVisible();
    await expect(m.getByText("Pengaturan awal Brand")).toBeVisible();
    await expect(m.getByRole("note")).toContainText("Belum ada akun media sosial");
    await expect(approvalSwitch(m)).toBeChecked();
    await expect(m.getByRole("radio", { name: /Salah satu Brand Approver/ })).toBeChecked();
    await expect(m.getByRole("switch", { name: "Pemeriksa tidak boleh menilai hasilnya sendiri" })).not.toBeChecked();
    await expect(m.getByRole("switch", { name: "Terbitkan otomatis" })).not.toBeChecked();
    await expect(m.getByLabel("Gambar awal per Shot, minimal")).toHaveValue("2");
    await expect(m.getByLabel("Gambar awal per Shot, maksimal")).toHaveValue("4");
    await expect(m.getByLabel("Take bicara per Shot")).toHaveValue("2");
    await expect(m.getByLabel("Ronde koreksi aksi per Shot")).toHaveValue("2");
    await expect(m.getByRole("alert")).toHaveCount(0); // no read-only banner for the Account Manager
    await expect(m.getByText("Belum ada Brand Approver yang dipilih")).toBeVisible(); // nobody can approve or publish yet
    await expect(m.getByText("Belum ada Publisher yang dipilih")).toBeVisible();
    await expect(m.getByRole("button", { name: "Simpan sebagai versi baru" })).toBeDisabled();
    await expectNoAxeViolations(m);
  });

  await test.step("a Brand Approver nobody selected is told why nothing waits for them, and whom to contact", async () => {
    const a = approver.page;
    await a.goto(`${new URL(m.url()).pathname.replace(/\/settings$/, "")}/approvals`);
    const notice = a.getByRole("status").filter({ hasText: "Anda belum dipilih sebagai Brand Approver" });
    await expect(notice).toContainText(`Hubungi Account Manager Brand ini: ${managerEmail}.`);
    await expect(a.getByText("Tidak ada paket posting yang menunggu Anda")).toHaveCount(0);
    await expectNoAxeViolations(a);
  });

  await test.step("waiving Approval hides Approval Policy and Segregation of Duties and saves version 2", async () => {
    await approvalSwitch(m).click();
    await expect(m.getByText("Syarat persetujuan", { exact: true })).toBeHidden();
    await expect(m.getByRole("switch", { name: "Pemeriksa tidak boleh menilai hasilnya sendiri" })).toBeHidden();
    await expectNoAxeViolations(m);
    await m.getByRole("button", { name: "Simpan sebagai versi baru" }).click();
    await expect(m.getByText("Versi 2 tersimpan dan berlaku sekarang.")).toBeVisible();
    await expect(m.getByText("Versi 2", { exact: true })).toBeVisible();
    await expect(m.getByText(`Diubah oleh ${managerEmail}`)).toBeVisible();
    await expect(m.getByText("Belum ada Brand Approver yang dipilih")).toBeHidden(); // no Approval, so none is needed
    await expect(m.getByText("Belum ada Publisher yang dipilih")).toBeVisible();
    await expect(approvalSwitch(m)).not.toBeChecked();
    await expect(m.getByText("Pemeriksa tidak boleh menilai hasilnya sendiri", { exact: true })).toBeHidden();
  });

  await test.step("requiring Approval again, ALL policy, Segregation of Duties, limits and approver save version 3", async () => {
    await approvalSwitch(m).click();
    await m.getByRole("radio", { name: /Semua Brand Approver/ }).click();
    await m.getByRole("switch", { name: "Pemeriksa tidak boleh menilai hasilnya sendiri" }).click();
    await m.getByRole("switch", { name: "Terbitkan otomatis" }).click();
    await m.getByLabel("Take bicara per Shot").fill("3");
    await m.getByRole("checkbox", { name: approverEmail }).check();
    await expectNoAxeViolations(m);
    await m.getByRole("button", { name: "Simpan sebagai versi baru" }).click();
    await expect(m.getByText("Versi 3 tersimpan dan berlaku sekarang.")).toBeVisible();
    await m.reload();
    await expect(approvalSwitch(m)).toBeChecked();
    await expect(m.getByRole("radio", { name: /Semua Brand Approver/ })).toBeChecked();
    await expect(m.getByRole("switch", { name: "Pemeriksa tidak boleh menilai hasilnya sendiri" })).toBeChecked();
    await expect(m.getByRole("switch", { name: "Terbitkan otomatis" })).toBeChecked();
    await expect(m.getByLabel("Take bicara per Shot")).toHaveValue("3");
    await expect(m.getByRole("checkbox", { name: approverEmail })).toBeChecked();
  });

  await test.step("an invalid Generation Limit is explained and saves nothing", async () => {
    await m.getByLabel("Gambar awal per Shot, minimal").fill("5");
    await m.getByRole("button", { name: "Simpan sebagai versi baru" }).click();
    await expect(m.getByRole("alert")).toContainText("gambar awal minimal tidak boleh lebih besar dari gambar awal maksimal");
    await expectNoAxeViolations(m);
    await m.reload();
    await expect(m.getByText("Versi 3", { exact: true })).toBeVisible();
  });

  await test.step("the Editor sees the mandate read-only with an explanation", async () => {
    const e = editor.page;
    await openSettings(e);
    await expect(e.getByRole("status").filter({ hasText: "Hanya bisa dilihat" })).toContainText("Aturan persetujuan Brand hanya bisa diubah oleh Account Manager");
    await expect(e.getByRole("status").filter({ hasText: "Belum ada Publisher yang dipilih" })).toContainText(`Hubungi Account Manager Brand ini: ${managerEmail}.`);
    await expect(e.getByText("Versi 3", { exact: true })).toBeVisible();
    await expect(approvalSwitch(e)).toBeDisabled();
    await expect(e.getByLabel("Take bicara per Shot")).toBeDisabled();
    await expect(e.getByLabel("Take bicara per Shot")).toHaveValue("3");
    await expect(e.getByText(approverEmail)).toBeVisible();
    await expect(e.getByRole("button", { name: "Simpan sebagai versi baru" })).toHaveCount(0);
    await expectNoAxeViolations(e);
  });

  await test.step("an approver who lost the role is dropped from the form, so the next version still saves", async () => {
    await page.reload(); // the member list was loaded before the invitations were accepted
    const revoke = page.getByRole("button", { name: `Cabut peran Brand Approver dari ${approverEmail}` });
    await revoke.click();
    await page.getByRole("dialog").getByRole("button", { name: "Cabut peran" }).click();
    await expect(page.getByRole("dialog")).toBeHidden(); // saved; until then the open dialog hides the button behind it
    await expect(revoke).toHaveCount(0);
    await m.reload();
    await expect(m.getByRole("checkbox", { name: approverEmail })).toHaveCount(0);
    await m.getByLabel("Take bicara per Shot").fill("2");
    await m.getByRole("button", { name: "Simpan sebagai versi baru" }).click();
    await expect(m.getByText("Versi 4 tersimpan dan berlaku sekarang.")).toBeVisible();
    await m.reload();
    await expect(m.getByText(approverEmail)).toHaveCount(0);
  });

  await editor.context.close();
  await approver.context.close();
  await manager.context.close();
});

test("the Brand Mandate page fits a 390 px phone", async ({ browser }) => {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: { width: 390, height: 844 } });
  const page = await context.newPage();
  await page.goto("/login");
  await signIn(page, managerEmail);
  await expect(page).toHaveURL(/\/dashboard$/);
  await page.goto("/brands");
  await openSettings(page, false);
  await expect(page.getByText("Versi 4", { exact: true })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await context.close();
});

test("an Account Manager who gives a role can select the person in the Brand Mandate at once", async ({ page, browser }) => {
  await page.goto("/login");
  await signIn(page, managerEmail);
  await expect(page).toHaveURL(/\/dashboard$/);
  await page.goto("/brands");
  await openSettings(page, false);
  const settings = page.url();
  const offer = page.getByRole("dialog").getByRole("checkbox", { name: "Pilih juga di Aturan persetujuan Brand" });

  await test.step("assigning a Publisher with the offer ticked makes version 5", async () => {
    await page.getByRole("link", { name: "Akses Brand" }).click();
    await page.getByRole("button", { name: "Aksi lain" }).click();
    await page.getByRole("menuitem", { name: "Beri akses" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Email akun").fill(editorEmail);
    await expect(offer).toHaveCount(0); // an Editor needs no selection
    await dialog.getByRole("radio", { name: "Publisher" }).click();
    await expect(offer).not.toBeChecked();
    await offer.check();
    await dialog.getByRole("radio", { name: "Brand Approver" }).click();
    await expect(offer).not.toBeChecked(); // a tick never carries over to another role
    await dialog.getByRole("radio", { name: "Publisher" }).click();
    await offer.check();
    await expectNoAxeViolations(page);
    await dialog.getByRole("button", { name: "Beri akses" }).click();
    await expect(dialog).toBeHidden();
    await page.goto(settings);
    await expect(page.getByText("Versi 5", { exact: true })).toBeVisible();
    await expect(page.getByRole("checkbox", { name: editorEmail })).toBeChecked();
    await expect(page.getByText("Belum ada Publisher yang dipilih")).toHaveCount(0);
    await expect(page.getByText("Belum ada Brand Approver yang dipilih")).toBeVisible();
  });

  await test.step("an invited Brand Approver is selected once they accept, as version 6", async () => {
    const invited = "approver2@mandat.test";
    await page.getByRole("link", { name: "Akses Brand" }).click();
    await page.getByRole("button", { name: "Undang orang" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Email").fill(invited);
    await dialog.getByRole("radio", { name: "Brand Approver" }).click();
    await offer.check();
    await expectNoAxeViolations(page);
    await dialog.getByRole("button", { name: "Buat undangan" }).click();
    const link = await dialog.getByLabel("Tautan undangan").inputValue();
    await page.goto(settings);
    await expect(page.getByText("Versi 5", { exact: true })).toBeVisible();
    const joined = await acceptAndSignIn(browser, link, invited);
    await joined.context.close();
    await page.reload();
    await expect(page.getByText("Versi 6", { exact: true })).toBeVisible();
    await expect(page.getByRole("checkbox", { name: invited })).toBeChecked();
    await expect(page.getByText("Belum ada Brand Approver yang dipilih")).toHaveCount(0);
  });
});
