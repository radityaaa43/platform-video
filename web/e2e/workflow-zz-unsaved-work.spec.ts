import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";
import { join } from "node:path";

import { unsavedEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";
import { password } from "./seed";

// The unsaved group, after views.setup.ts: Brand Katalog has its Campaign, a draft Variant 3, and draft packages on Variant 1.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const message = "Serum Rose lembap 14 hari";

async function signIn(page: Page, email: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
}

async function newPerson(browser: Browser, email: string, viewport = { width: 1440, height: 900 }, colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await signIn(page, email);
  return page;
}

async function brandPath(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  return new URL(page.url()).pathname;
}

async function openCampaign(page: Page) {
  await page.goto(`${await brandPath(page)}/campaigns`);
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await expect(page.getByRole("button", { name: "Ubah brief" })).toBeVisible();
}

async function openVariant(page: Page, n: number, tab: string) {
  await page.goto(`${await brandPath(page)}/campaigns`);
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await page.getByRole("link", { name: new RegExp(message) }).click();
  const link = page.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: new RegExp(`Variant ${n}`) });
  await link.click();
  await expect(link).toHaveAttribute("aria-current", "page");
  await page.getByRole("tab", { name: tab, exact: true }).click();
  await expect(page.getByRole("tab", { name: tab, exact: true, selected: true })).toBeVisible();
}

const question = (page: Page) => page.getByRole("dialog", { name: "Buang perubahan yang belum disimpan?" });
const instagram = (page: Page) => page.getByRole("region", { name: "Instagram @lumbung.oat" });

/** `leave` is asked about: "Batal" stays with the value still in `field`; the next time, "Buang perubahan" goes through with it. */
async function expectAsks(page: Page, field: Locator, leave: () => Promise<unknown>) {
  const typed = await field.inputValue();
  await leave();
  await expect(question(page)).toBeVisible();
  await question(page).getByRole("button", { name: "Batal" }).click();
  await expect(question(page)).toHaveCount(0);
  await expect(field).toHaveValue(typed);
  await leave();
  await question(page).getByRole("button", { name: "Buang perubahan" }).click();
  await expect(question(page)).toHaveCount(0);
}

test("the Campaign wizard closes at once when unchanged and asks when something was typed", async ({ browser }) => {
  const m = await newPerson(browser, managerEmail);
  await openCampaign(m);
  const open = () => m.getByRole("button", { name: "Ubah brief" }).click();
  const form = m.getByRole("dialog", { name: "Ubah brief Campaign" });
  const goal = form.getByLabel("Tujuan");

  await open();
  const original = await goal.inputValue();
  await m.keyboard.press("Escape");
  await expect(m.getByRole("dialog")).toHaveCount(0);

  await open();
  await goal.fill("Tujuan sementara");
  await goal.fill(original);
  await m.keyboard.press("Escape");
  await expect(m.getByRole("dialog")).toHaveCount(0);

  await open();
  await goal.fill("Tujuan baru");
  await expectAsks(m, goal, () => m.keyboard.press("Escape"));
  await expect(m.getByRole("dialog")).toHaveCount(0);

  await open();
  await expect(goal).toHaveValue(original);
  await goal.fill("Tujuan baru");
  await expectAsks(m, goal, () => form.getByRole("button", { name: "Tutup" }).click());
  await expect(m.getByRole("dialog")).toHaveCount(0);

  await open();
  await goal.fill("Tujuan baru");
  await expectAsks(m, goal, () => m.evaluate(() => history.back()));
  await expect(m).toHaveURL(/\/campaigns$/);
});

test("the Shot dialog asks before it drops a change", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openVariant(e, 3, "Shot");
  const open = () => e.getByRole("button", { name: /^Ubah Shot 1/ }).click();
  const action = e.getByRole("dialog").getByLabel("Aksi");

  await open();
  await expect(action).toBeVisible();
  await e.keyboard.press("Escape");
  await expect(e.getByRole("dialog")).toHaveCount(0);

  await open();
  await action.fill("Tangan membuka tutup botol");
  await expectAsks(e, action, () => e.getByRole("dialog").getByRole("button", { name: "Batal" }).click());
  await expect(e.getByRole("dialog")).toHaveCount(0);
});

test("Brand settings ask before a link, a sign-out or closing the tab drops a change", async ({ browser }) => {
  const m = await newPerson(browser, managerEmail);
  await m.goto(`${await brandPath(m)}/settings`);
  const takes = m.getByLabel("Take bicara per Shot");
  const original = await takes.inputValue();
  const natively: string[] = [];
  m.on("dialog", (d) => {
    natively.push(d.type());
    void d.dismiss();
  });

  await takes.fill("9");
  await m.close({ runBeforeUnload: true });
  await expect.poll(() => natively).toEqual(["beforeunload"]);
  await expect(takes).toHaveValue("9");

  await m.getByRole("button", { name: "Keluar" }).click();
  await expect(question(m)).toBeVisible();
  await question(m).getByRole("button", { name: "Batal" }).click();
  await expect(takes).toHaveValue("9");

  const overview = m.getByRole("link", { name: "Ringkasan", exact: true });
  await expectAsks(m, takes, () => overview.click());
  await expect(m).toHaveURL(/\/brands\/\d+$/);

  // Back at its first value the form is unchanged, and the page is left without a question.
  await m.goto(`${new URL(m.url()).pathname}/settings`);
  await expect(takes).toHaveValue(original);
  await takes.fill("9");
  await takes.fill(original);
  await overview.click();
  await expect(m).toHaveURL(/\/brands\/\d+$/);
  expect(natively).toEqual(["beforeunload"]);
});

test("a caption asks before another tab drops it, and not once it is saved", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openVariant(e, 1, "Paket posting");
  const caption = instagram(e).getByLabel("Caption", { exact: true });
  const toVideo = () => e.getByRole("tab", { name: "Video", exact: true }).click();
  const videoOpen = e.getByRole("tab", { name: "Video", exact: true, selected: true });
  const toPackages = () => e.getByRole("tab", { name: "Paket posting", exact: true }).click();

  // The Approved Claims load after the form; their arrival is not a change.
  await expect(instagram(e).getByText("Memuat klaim yang disetujui...")).toHaveCount(0);
  await toVideo();
  await expect(videoOpen).toBeVisible();

  await toPackages();
  await caption.fill("Kulit lembap sepanjang hari.");
  // An AI draft would replace what was typed.
  await instagram(e).getByRole("button", { name: "Draf caption dengan AI" }).click();
  await expect(question(e)).toBeVisible();
  await question(e).getByRole("button", { name: "Batal" }).click();
  await expectAsks(e, caption, toVideo);
  await expect(videoOpen).toBeVisible();

  await toPackages();
  await caption.fill("Kulit lembap sepanjang hari.");
  await instagram(e).getByRole("button", { name: "Simpan", exact: true }).click();
  await expect(e.getByText("Perubahan disimpan.")).toBeVisible();
  await toVideo();
  await expect(videoOpen).toBeVisible();
});

test.describe("an ended session", () => {
  const restored = (page: Page) => page.getByText("Isian Anda dipulihkan");

  /** Ends the session, `send`s the form, signs in again and finds `field` as it was typed, with the stored copy gone. */
  async function expectKept(page: Page, email: string, field: Locator, send: () => Promise<unknown>) {
    const typed = await field.inputValue();
    await page.context().clearCookies(); // what the server's idle limit does to a browser left open
    await send();
    await expect(page.getByText("Sesi Anda sudah berakhir. Masuk lagi untuk melanjutkan.")).toBeVisible();
    await signIn(page, email);
    await expect(restored(page)).toBeVisible();
    await expect(field).toHaveValue(typed);
    expect(await page.evaluate(() => Object.keys(sessionStorage).filter((k) => k.startsWith("studio-unsaved:")))).toEqual([]);
    await expectNoAxeViolations(page);
  }

  test("keeps the Campaign brief", async ({ browser }) => {
    const m = await newPerson(browser, managerEmail);
    await openCampaign(m);
    await m.getByRole("button", { name: "Ubah brief" }).click();
    const form = m.getByRole("dialog", { name: "Ubah brief Campaign" });
    const goal = form.getByLabel("Tujuan");
    await goal.fill("Baris satu\nBaris dua & 100%");
    await form.getByRole("checkbox", { name: "TikTok" }).click();
    const tiktok = await form.getByRole("checkbox", { name: "TikTok" }).isChecked();
    await expectKept(m, managerEmail, goal, async () => {
      await form.getByRole("button", { name: "Lanjut" }).click();
      await form.getByRole("button", { name: "Lanjut" }).click();
      await form.getByRole("button", { name: "Simpan perubahan" }).click();
    });
    expect(await form.getByRole("checkbox", { name: "TikTok" }).isChecked()).toBe(tiktok);
    // Restored is not saved: closing still asks.
    await expectAsks(m, goal, () => m.keyboard.press("Escape"));
    await m.getByRole("button", { name: "Ubah brief" }).click();
    await expect(goal).not.toHaveValue(/Baris satu/);
  });

  test("keeps the Shot", async ({ browser }) => {
    const e = await newPerson(browser, editorEmail);
    await openVariant(e, 3, "Shot");
    await e.getByRole("button", { name: /^Ubah Shot 1/ }).click();
    const form = e.getByRole("dialog");
    await form.getByRole("combobox", { name: "Framing" }).click();
    await e.getByRole("option").last().click();
    await expect(e.getByRole("listbox")).toBeHidden();
    const framing = await form.getByRole("combobox", { name: "Framing" }).textContent();
    const action = form.getByLabel("Aksi");
    await action.fill("Tangan membuka tutup botol");
    await expectKept(e, editorEmail, action, () => form.getByRole("button", { name: "Simpan Shot" }).click());
    await expect(form.getByRole("combobox", { name: "Framing" })).toHaveText(framing!);
  });

  test("keeps the Brand settings", async ({ browser }) => {
    const m = await newPerson(browser, managerEmail);
    await m.goto(`${await brandPath(m)}/settings`);
    const takes = m.getByLabel("Take bicara per Shot");
    await takes.fill("9");
    await expectKept(m, managerEmail, takes, () => m.getByRole("button", { name: "Simpan sebagai versi baru" }).click());
    await expect(m.getByRole("button", { name: "Simpan sebagai versi baru" })).toBeEnabled();
  });

  test("keeps a caption for the person who typed it, and for nobody else", async ({ browser }) => {
    const e = await newPerson(browser, editorEmail);
    await openVariant(e, 1, "Paket posting");
    await e.reload(); // the tab's loaders may still run, and their late answer would cover the sign-in page with this one
    const caption = instagram(e).getByLabel("Caption", { exact: true });
    const save = () => instagram(e).getByRole("button", { name: "Simpan", exact: true }).click();
    await caption.fill("Lembap 14 hari, #serumrose");
    await expectKept(e, editorEmail, caption, save);

    await e.context().clearCookies();
    await save();
    await signIn(e, managerEmail);
    await expect(caption).toBeVisible();
    await expect(caption).not.toHaveValue("Lembap 14 hari, #serumrose");
    await expect(restored(e)).toHaveCount(0);
  });
});

for (const theme of ["light", "dark"] as const) {
  for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
    test(`the question and the restored form are accessible and fit the screen, ${theme} theme, ${viewport.width} px`, async ({ browser }) => {
      const m = await newPerson(browser, managerEmail, viewport, theme);
      const settle = async (name: string) => {
        await expectNoAxeViolations(m);
        expect(await m.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
        if (process.env.SHOTS_DIR) await m.screenshot({ path: join(process.env.SHOTS_DIR, `unsaved-${name}-${theme}-${viewport.width}.png`) });
      };
      await openCampaign(m);
      await m.getByRole("button", { name: "Ubah brief" }).click();
      const form = m.getByRole("dialog", { name: "Ubah brief Campaign" });
      await form.getByLabel("Tujuan").fill("Tujuan baru");
      await m.keyboard.press("Escape");
      await expect(question(m).getByRole("button", { name: "Batal" })).toBeFocused();
      await settle("question");
      // Escape answers the question only; the form under it stays.
      await m.keyboard.press("Escape");
      await expect(question(m)).toHaveCount(0);
      await expect(form.getByLabel("Tujuan")).toHaveValue("Tujuan baru");

      await m.context().clearCookies();
      await form.getByRole("button", { name: "Lanjut" }).click();
      await form.getByRole("button", { name: "Lanjut" }).click();
      await form.getByRole("button", { name: "Simpan perubahan" }).click();
      await signIn(m, managerEmail);
      await expect(m.getByText("Isian Anda dipulihkan")).toBeVisible();
      await settle("restored");
    });
  }
}
