import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { campaignEnv as serverEnv } from "../playwright.config";

// Runs after workflow-campaign.spec.ts (files run alphabetically, one worker): Brand Katalog has its Editor, its
// Client Viewer and the Campaign "Peluncuran Serum Rose" (target 30 seconds, SKU "Rose Lipstick / Rose 02").
const password = "correct horse battery";
const editorEmail = "editor@katalog.test";
const viewerEmail = "viewer@katalog.test";
const message = "Serum Rose membuat kulit lembap seharian";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t19-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t19-${name}.png`), fullPage: true });
}

async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0], colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

/** Brands list, then Brand Katalog, the Campaign list through the sidebar (the menu button opens it on a phone), then the Campaign. */
async function openCampaign(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  if ((page.viewportSize()?.width ?? 1440) < 768) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
  await page.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await expect(page.getByRole("heading", { name: "Peluncuran Serum Rose", level: 1 })).toBeVisible();
}

/** Opens a Variant and waits until its storyboard has loaded, so the next step does not act on the previous one. */
const openVariant = async (page: Page, n: number) => {
  const link = page.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: new RegExp(`Variant ${n}`) });
  await link.click();
  await expect(link).toHaveAttribute("aria-current", "page");
};

/** The roles of the Shots in the list, top to bottom, read from the move buttons' labels ("Naikkan Shot 2, Product reveal"). */
const order = (page: Page) => page.getByRole("button", { name: /^Naikkan Shot/ }).evaluateAll((buttons) => buttons.map((b) => b.getAttribute("aria-label")!.replace(/^Naikkan Shot \d+, /, "")));

test("an Editor creates a storyboard, edits, reorders and duplicates Shots, and sees the timeline against the target", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openCampaign(e);
  await expect(e.getByText("Belum ada Storyboard")).toBeVisible();
  await expectNoAxeViolations(e);

  await e.getByRole("button", { name: "Buat Storyboard" }).first().click();
  const dialog = e.getByRole("dialog");
  await expectNoAxeViolations(e);
  await expect(dialog.getByRole("radio", { name: "Tulis sendiri" })).toBeChecked();
  await expect(dialog.getByRole("radio", { name: /Draf dengan AI/ })).toBeEnabled();
  await expect(dialog.getByText(/Perkiraan biaya US\$/)).toBeVisible(); // information only, for staff
  // The two choice cards are one radio group: the arrow keys move the choice.
  await dialog.getByRole("radio", { name: "Tulis sendiri" }).focus();
  await e.keyboard.press("ArrowRight");
  await expect(dialog.getByRole("radio", { name: /Draf dengan AI/ })).toBeChecked();
  await e.keyboard.press("ArrowLeft");
  await expect(dialog.getByRole("radio", { name: "Tulis sendiri" })).toBeChecked();

  await dialog.getByRole("button", { name: "Buat Storyboard" }).click();
  await expect(dialog.getByText("Tulis pesan inti untuk Ad ini.")).toBeVisible();
  await expectNoAxeViolations(e);

  await dialog.getByLabel("Pesan inti").fill(message);
  await dialog.getByLabel("Jumlah Variant").fill("3");
  await dialog.getByRole("button", { name: "Buat Storyboard" }).click();

  await expect(e.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  const crumbs = e.getByRole("navigation", { name: "Breadcrumb" });
  await expect(crumbs).toContainText("Brand saya");
  await expect(crumbs).toContainText("Brand Katalog");
  await expect(crumbs.getByRole("link", { name: "Campaign", exact: true })).toBeVisible();
  await expect(crumbs.getByRole("link", { name: "Peluncuran Serum Rose" })).toBeVisible();
  await expect(crumbs.getByText(message)).toBeVisible();
  // The storyboard is a Brand page: the sidebar keeps the Brand menu open on it.
  await expect(e.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true })).toBeVisible();
  await expect(e.getByRole("navigation", { name: "Variant" }).getByRole("link")).toHaveCount(3);
  expect(await order(e)).toEqual(["Hook", "Product reveal", "Demonstration", "Result detail", "CTA"]);
  await expect(e.getByText("Total 20 dari target 30 detik")).toBeVisible();
  await expect(e.getByText("Kurang 10 detik")).toBeVisible();
  await expect(e.getByText("Dibagikan ke 3 Variant")).toHaveCount(3);
  await expectNoAxeViolations(e);

  // Edit the Product reveal Shot: the route follows the action's risk, and the timeline follows the duration.
  await e.getByRole("button", { name: "Ubah Shot 2, Product reveal" }).click();
  const form = e.getByRole("dialog");
  await expect(form.getByText("Shot ini dibagikan ke 3 Variant. Perubahan berlaku untuk semuanya.")).toBeVisible();
  await form.getByLabel("Durasi target (detik)").fill("12");
  await form.getByLabel("Aksi").fill("Tangan mengoleskan serum ke pipi");
  await form.getByLabel("Dialog atau voice-over").fill("Rasakan lembapnya.");
  await form.getByRole("combobox", { name: "Mode audio" }).click();
  await e.getByRole("option", { name: "Voice-over" }).click();
  await expect(e.getByRole("listbox")).toBeHidden();
  await form.getByRole("combobox", { name: "Product State" }).click();
  await e.getByRole("option", { name: "Terbuka" }).click();
  await expect(e.getByRole("listbox")).toBeHidden();
  await expectNoAxeViolations(e);
  await form.getByRole("button", { name: "Simpan Shot" }).click();
  await expect(e.getByText("Shot tersimpan.")).toBeVisible();
  await expect(e.getByRole("dialog")).toHaveCount(0);
  // The Product State is part of the Shot's specification: the form shows it again.
  await e.getByRole("button", { name: "Ubah Shot 2, Product reveal" }).click();
  await expect(e.getByRole("dialog").getByRole("combobox", { name: "Product State" })).toContainText("Terbuka");
  await e.keyboard.press("Escape");
  await expect(e.getByRole("dialog")).toHaveCount(0);
  await expect(e.getByText("Real Footage, saran")).toBeVisible();
  await expect(e.getByText("Total 28 dari target 30 detik")).toBeVisible();
  await expect(e.getByText("Kurang 2 detik")).toBeVisible();

  // The same Shot in another Variant carries the change; the order is that Variant's own.
  await openVariant(e, 2);
  await expect(e.getByText("Tangan mengoleskan serum ke pipi")).toBeVisible();
  await expect(e.getByText("Total 28 dari target 30 detik")).toBeVisible();
  await openVariant(e, 1);

  // Reorder with the buttons, by keyboard: the Hook goes down one place.
  await e.getByRole("button", { name: "Turunkan Shot 1, Hook" }).focus();
  await e.keyboard.press("Enter");
  await expect.poll(() => order(e)).toEqual(["Product reveal", "Hook", "Demonstration", "Result detail", "CTA"]);
  await expect(e.getByRole("button", { name: "Naikkan Shot 1, Product reveal" })).toBeDisabled();
  await openVariant(e, 2);
  expect(await order(e)).toEqual(["Hook", "Product reveal", "Demonstration", "Result detail", "CTA"]);
  await openVariant(e, 1);

  // Duplicate: the copy follows the original and belongs to this Variant alone.
  await e.getByRole("button", { name: "Duplikat Shot 3, Demonstration" }).click();
  await expect.poll(() => order(e)).toEqual(["Product reveal", "Hook", "Demonstration", "Demonstration", "Result detail", "CTA"]);
  await expect(e.getByText("Milik Variant ini")).toHaveCount(0); // a Shot only its Variant uses carries no badge
  await expectNoAxeViolations(e);
});

test("a save or a move based on an old draft is refused: the text stays, and the latest version can be loaded", async ({ browser }) => {
  const [first, second] = [await newPerson(browser, editorEmail), await newPerson(browser, editorEmail)];
  for (const page of [first, second]) {
    await openCampaign(page);
    await page.getByRole("link", { name: new RegExp(message) }).click();
    await openVariant(page, 3);
    await page.getByRole("button", { name: "Ubah Shot 4, Result detail" }).click();
  }
  await first.getByRole("dialog").getByLabel("Aksi").fill("Pipi tampak lembap");
  await first.getByRole("button", { name: "Simpan Shot" }).click();
  await expect(first.getByText("Shot tersimpan.")).toBeVisible();

  const form = second.getByRole("dialog");
  await form.getByLabel("Aksi").fill("Bibir tampak merona");
  await form.getByRole("button", { name: "Simpan Shot" }).click();
  await expect(form.getByText("Belum tersimpan: Shot ini sudah diubah orang lain")).toBeVisible();
  await expect(form.getByLabel("Aksi")).toHaveValue("Bibir tampak merona");
  // The page behind the form has reloaded, and saving again still does not overwrite the other person's work.
  await expect(form.getByRole("button", { name: "Muat versi terbaru" })).toBeEnabled();
  const again = second.waitForResponse((r) => r.request().method() === "PUT");
  await form.getByRole("button", { name: "Simpan Shot" }).click();
  expect((await again).status()).toBe(409);
  await expect(form.getByLabel("Aksi")).toHaveValue("Bibir tampak merona");
  for (const theme of themes) {
    await second.emulateMedia({ colorScheme: theme });
    for (const screen of screens) {
      await second.setViewportSize(screen);
      await expectNoHorizontalOverflow(second);
      await form.getByRole("button", { name: "Muat versi terbaru" }).scrollIntoViewIfNeeded();
      await expectNoAxeViolations(second);
      await shot(second, `stale-${theme}-${screen.width}`);
    }
  }

  await form.getByRole("button", { name: "Muat versi terbaru" }).click();
  await expect(form.getByLabel("Aksi")).toHaveValue("Pipi tampak lembap");
  await expect(form.getByLabel("Durasi target (detik)")).toBeFocused();
  await form.getByLabel("Aksi").fill("Pipi tampak lembap, bibir merona");
  await form.getByRole("button", { name: "Simpan Shot" }).click();
  await expect(second.getByText("Shot tersimpan.")).toBeVisible();

  // The first person's list is old now: a move from it is refused, and the page shows the newer order.
  await second.setViewportSize(screens[0]);
  await second.getByRole("button", { name: "Turunkan Shot 1, Hook" }).click();
  await expect.poll(() => order(second)).toEqual(["Product reveal", "Hook", "Demonstration", "Result detail", "CTA"]);
  await first.getByRole("button", { name: "Naikkan Shot 5, CTA" }).click();
  await expect(first.getByText(/Storyboard ini sudah diubah orang lain/)).toBeVisible();
  await expect.poll(() => order(first)).toEqual(["Product reveal", "Hook", "Demonstration", "Result detail", "CTA"]);

  // A duration typed on the timeline follows the same rule.
  const seconds = (page: Page) => page.getByRole("spinbutton", { name: "Shot 1, Product reveal, durasi dalam detik" });
  const original = await seconds(first).inputValue();
  const save = async (page: Page, value: string, status: number) => {
    const answer = page.waitForResponse((r) => r.request().method() === "PUT");
    await seconds(page).fill(value);
    await seconds(page).press("Enter");
    expect((await answer).status()).toBe(status);
  };
  await save(first, "9", 200);
  await save(second, "7", 409);
  await expect(second.getByText("Belum tersimpan: Shot ini sudah diubah orang lain.")).toBeVisible();
  await expect(seconds(second)).toHaveValue("7");
  await second.getByRole("button", { name: "Muat versi terbaru" }).click();
  await expect(seconds(second)).toHaveValue("9");
  await expect(seconds(second)).toBeFocused();
  await save(second, original, 200);
});

test("an Editor removes Shots from one Variant's draft until one is left", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openCampaign(e);
  await e.getByRole("link", { name: new RegExp(message) }).click();
  await openVariant(e, 3);
  await expect.poll(() => order(e)).toEqual(["Product reveal", "Hook", "Demonstration", "Result detail", "CTA"]);
  const row = (label: string) => e.getByRole("listitem").filter({ has: e.getByRole("button", { name: `Hapus ${label}` }) });

  // The question names the Shot and says who keeps it; Batal changes nothing.
  const trigger = e.getByRole("button", { name: "Hapus Shot 3, Demonstration" });
  await trigger.focus();
  await e.keyboard.press("Enter");
  const dialog = e.getByRole("dialog", { name: "Hapus Shot 3, Demonstration?" });
  await expect(dialog.getByText("2 Variant lain tetap memakainya")).toBeVisible();
  for (const theme of themes) {
    await e.emulateMedia({ colorScheme: theme });
    for (const screen of screens) {
      await e.setViewportSize(screen);
      await expectNoHorizontalOverflow(e);
      await expectNoAxeViolations(e);
      await shot(e, `remove-${theme}-${screen.width}`);
    }
  }
  await dialog.getByRole("button", { name: "Batal" }).click();
  await expect(trigger).toBeFocused();

  // The next Shot takes the place and the keyboard focus; after the last Shot of the list, the one before it does.
  await e.keyboard.press("Enter");
  await dialog.getByRole("button", { name: "Hapus Shot" }).focus();
  await e.keyboard.press("Enter");
  await expect.poll(() => order(e)).toEqual(["Product reveal", "Hook", "Result detail", "CTA"]);
  await expect(row("Shot 3, Result detail")).toBeFocused();
  const remove = async (label: string) => {
    await e.getByRole("button", { name: `Hapus ${label}` }).click();
    await e.getByRole("dialog").getByRole("button", { name: "Hapus Shot" }).click();
  };
  await remove("Shot 4, CTA");
  await expect(row("Shot 3, Result detail")).toBeFocused();
  await expect.poll(() => order(e)).toEqual(["Product reveal", "Hook", "Result detail"]);

  // The only Shot left stays, and the page says why.
  await remove("Shot 1, Product reveal");
  await expect(row("Shot 1, Hook")).toBeFocused();
  await remove("Shot 2, Result detail");
  await expect(row("Shot 1, Hook")).toBeFocused();
  const last = e.getByRole("button", { name: "Hapus Shot 1, Hook" });
  await expect(last).toBeDisabled();
  await expect(last).toHaveAccessibleDescription("Storyboard harus berisi minimal satu Shot, jadi Shot terakhir tidak bisa dihapus.");
  for (const theme of themes) {
    await e.emulateMedia({ colorScheme: theme });
    for (const screen of screens) {
      await e.setViewportSize(screen);
      await expectNoHorizontalOverflow(e);
      await expectNoAxeViolations(e);
      await shot(e, `last-shot-${theme}-${screen.width}`);
    }
  }

  // The other Variants keep every Shot.
  await openVariant(e, 2);
  await expect.poll(() => order(e)).toEqual(["Hook", "Product reveal", "Demonstration", "Result detail", "CTA"]);
});

test("a Client Viewer reads the storyboard with no change control and no cost", async ({ browser }) => {
  const v = await newPerson(browser, viewerEmail);
  await openCampaign(v);
  await expect(v.getByRole("button", { name: "Buat Storyboard" })).toHaveCount(0);
  await v.getByRole("link", { name: new RegExp(message) }).click();
  await expect(v.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(v.getByRole("region", { name: "Shot" })).toBeVisible();
  await expect(v.getByText(/Dibagikan ke \d+ Variant|Milik Variant ini|Full-AI|Hybrid|Real Footage|, saran/)).toHaveCount(0); // no production jargon for a Client Viewer
  await expect(v.getByRole("button", { name: /^(Ubah|Duplikat|Hapus|Naikkan|Turunkan)/ })).toHaveCount(0);
  await expect(v.getByText(/biaya|cost|US\$|\bRp\b/i)).toHaveCount(0);
  await expectNoAxeViolations(v);
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the storyboard pages are accessible and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const page = await newPerson(browser, editorEmail, screen, theme);
      await openCampaign(page);
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `campaign-${theme}-${screen.width}`);

      await page.getByRole("button", { name: "Buat Storyboard" }).first().click();
      await expectNoAxeViolations(page);
      await shot(page, `create-${theme}-${screen.width}`);
      await page.keyboard.press("Escape");

      await page.getByRole("link", { name: new RegExp(message) }).click();
      await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `storyboard-${theme}-${screen.width}`);

      await page.getByRole("button", { name: /^Ubah Shot 1/ }).click();
      await expectNoAxeViolations(page);
      await shot(page, `shot-${theme}-${screen.width}`);
    });
  }
}
