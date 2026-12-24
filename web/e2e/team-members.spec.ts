import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

import { teamEnv as serverEnv } from "../playwright.config";

// Runs after team-invitations.spec.ts (files run alphabetically, one worker): Brand Undangan and its people exist.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const viewerEmail = "viewer@mitra.test";
const leaverEmail = "pindah@mitra.test";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

async function signIn(page: Page, email: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
}

/** The access page keeps one primary action; the others open from the menu next to it. */
async function openHeaderMenuItem(page: Page, name: string) {
  await page.getByRole("button", { name: "Aksi lain" }).click();
  await page.getByRole("menuitem", { name }).click();
}

/** Disabling lives in the row menu and still asks for confirmation in a dialog. */
async function disableFromMenu(page: Page, email: string) {
  await page.getByRole("button", { name: `Aksi untuk ${email}` }).click();
  await page.getByRole("menuitem", { name: "Nonaktifkan" }).click();
}

async function openBrand(page: Page) {
  await page.getByRole("link", { name: /^Mitra Undangan/ }).click();
  await page.getByRole("link", { name: /Brand Undangan/ }).click();
  await expect(page.getByRole("heading", { name: "Brand Undangan", level: 1 })).toBeVisible();
}

test("an Agency Admin self-assigns, grants a role to an existing account and revokes it", async ({ page }) => {
  await page.goto("/clients");
  await signIn(page, adminEmail);
  await openBrand(page);

  await test.step("self-assignment opens the Brand's member list to the admin", async () => {
    await openHeaderMenuItem(page, "Tetapkan diri saya");
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("radio", { name: "Account Manager" })).toHaveCount(0); // an Agency Admin cannot be one
    await expectNoAxeViolations(page);
    await dialog.getByRole("radio", { name: "Editor" }).click();
    await dialog.getByRole("button", { name: "Tetapkan diri saya" }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("button", { name: `Cabut peran Editor dari ${adminEmail}` })).toBeVisible();
  });

  await test.step("an unknown email is refused inside the dialog", async () => {
    await openHeaderMenuItem(page, "Beri akses");
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Email akun").fill("tidak-ada@mitra.test");
    await dialog.getByRole("button", { name: "Beri akses" }).click();
    await expect(dialog.getByLabel("Email akun")).toHaveAccessibleDescription(/Tidak ada akun dengan email ini/);
    await expectNoAxeViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
  });

  await test.step("grant a role to an existing account, then revoke it", async () => {
    await openHeaderMenuItem(page, "Beri akses");
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Email akun").fill(viewerEmail);
    await dialog.getByRole("radio", { name: "Publisher" }).click();
    await dialog.getByRole("button", { name: "Beri akses" }).click();
    await expect(dialog).toBeHidden();
    const revoke = page.getByRole("button", { name: `Cabut peran Publisher dari ${viewerEmail}` });
    await expect(revoke).toBeVisible();
    await expectNoAxeViolations(page);

    await revoke.click();
    const confirm = page.getByRole("dialog", { name: "Cabut peran Publisher" });
    await expect(confirm).toContainText(viewerEmail);
    await expectNoAxeViolations(page);
    await confirm.getByRole("button", { name: "Batal" }).click();
    await expect(confirm).toBeHidden();
    await page.reload();
    await expect(revoke).toBeVisible(); // cancelling changed nothing

    await revoke.click();
    await confirm.getByRole("button", { name: "Cabut peran" }).click();
    await expect(revoke).toHaveCount(0);
    await expect(confirm).toBeHidden();
    await expect(page.getByRole("button", { name: `Cabut peran Client Viewer dari ${viewerEmail}` })).toBeVisible(); // the other roles stay
  });

  await test.step("the admin takes their own assignment away again", async () => {
    await page.getByRole("button", { name: `Cabut peran Editor dari ${adminEmail}` }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Cabut peran" }).click();
    await expect(page.getByRole("dialog")).toBeHidden(); // saved; until then the open dialog hides the button behind it
    await expect(page.getByRole("button", { name: `Cabut peran Editor dari ${adminEmail}` })).toHaveCount(0);
  });
});

/** A browser with its own cookies, like another person's computer. */
async function newPerson(browser: Browser) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
  return { context, page: await context.newPage() };
}

test("disabling a user ends their session and sign-in at once", async ({ page, browser }) => {
  await page.goto("/clients");
  await signIn(page, adminEmail);
  await openBrand(page);

  // Invite the person who will leave, and let them accept and sign in.
  await page.getByRole("button", { name: "Undang orang" }).click();
  const invite = page.getByRole("dialog");
  await invite.getByLabel("Email").fill(leaverEmail);
  await invite.getByRole("radio", { name: "Editor" }).click();
  await invite.getByRole("button", { name: "Buat undangan" }).click();
  const link = await invite.getByLabel("Tautan undangan").inputValue();
  await invite.getByRole("button", { name: "Selesai" }).click();

  const leaver = await newPerson(browser);
  await leaver.page.goto(link);
  await leaver.page.getByLabel("Kata sandi baru").fill(password);
  await leaver.page.getByLabel("Ulangi kata sandi").fill(password);
  await leaver.page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await signIn(leaver.page, leaverEmail);
  await expect(leaver.page.getByText(leaverEmail)).toBeVisible();
  await expect(leaver.page.getByRole("link", { name: "Pengguna" })).toHaveCount(0); // only an Agency Admin administers users

  await test.step("the Pengguna page lists accounts and asks before disabling", async () => {
    await page.getByRole("link", { name: "Pengguna" }).click();
    await expect(page.getByRole("heading", { name: "Pengguna", level: 1 })).toBeVisible();
    await expect(page.getByRole("button", { name: `Aksi untuk ${adminEmail}` })).toHaveCount(0); // not oneself
    await disableFromMenu(page, leaverEmail);
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("heading", { name: `Nonaktifkan ${leaverEmail}?` })).toBeVisible();
    await expectNoAxeViolations(page);
    await dialog.getByRole("button", { name: "Batal" }).click();
    await expect(dialog).toBeHidden();
    await leaver.page.reload();
    await expect(leaver.page.getByText(leaverEmail)).toBeVisible(); // cancelling changed nothing
  });

  await test.step("after confirming, the person's next request is refused and they cannot sign in", async () => {
    await disableFromMenu(page, leaverEmail);
    await page.getByRole("dialog").getByRole("button", { name: "Nonaktifkan akun" }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
    const row = page.getByRole("listitem").filter({ hasText: leaverEmail });
    await expect(row).toContainText("Dinonaktifkan");
    await expect(row.getByRole("button")).toHaveCount(0);
    await expectNoAxeViolations(page);

    await leaver.page.reload();
    await expect(leaver.page.getByText("Sesi Anda sudah berakhir.")).toBeVisible();
    await signIn(leaver.page, leaverEmail);
    await expect(leaver.page.getByRole("alert")).toContainText("Email atau kata sandi salah");
  });
  await leaver.context.close();
});

test("the Pengguna page and the grant dialog fit a 390 px phone", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/login");
  await signIn(page, adminEmail);
  await expect(page).toHaveURL(/\/dashboard$/);
  await page.goto("/users");
  await expect(page.getByRole("heading", { name: "Pengguna", level: 1 })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);

  await page.goto("/clients");
  await openBrand(page);
  await expectNoHorizontalOverflow(page);
  await openHeaderMenuItem(page, "Beri akses");
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
});
