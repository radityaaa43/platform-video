import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { seedKatalogEditor } from "./seed";

import { themeEnv as serverEnv } from "../playwright.config";

// The theme group: theme.setup.ts makes the admin and the Client Kopi Lereng Nusantara that pilot-shape.spec.ts leaves in the admin group.
const email = "admin@agency.test";
const password = "correct horse battery";
const emptyClient = "Klien Tanpa Brand";
const editorEmail = "editor@katalog.test"; // seeded below with Brand Katalog, Rose Lipstick / Rose 02 and rose-02.png

const themes = ["light", "dark"] as const;
const screens = [
  { name: "desktop", width: 1440, height: 900 },
  { name: "mobile", width: 390, height: 844 },
] as const;

/** Axe, no horizontal overflow, and (with SHOTS_DIR set) a screenshot to look at. */
async function check(page: Page, shot: string) {
  await expectNoAxeViolations(page);
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `${shot}.png`) });
}

async function signIn(page: Page) {
  await page.goto("/clients");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).toHaveURL(/\/clients$/);
}

async function personPage(browser: Browser, theme: (typeof themes)[number], screen: (typeof screens)[number]) {
  const context = await browser.newContext({ colorScheme: theme, viewport: { width: screen.width, height: screen.height }, locale: "id-ID" });
  const page = await context.newPage();
  await page.goto("/brands");
  await page.getByLabel("Email").fill(editorEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).toHaveURL(/\/brands$/);
  return { context, page };
}

// The Katalog specs run in another group, with their own database; the Editor's pages need their Brand and SKU here too.
test.beforeAll(async ({ browser }) => {
  await seedKatalogEditor(browser, serverEnv);
});

for (const theme of themes) {
  for (const screen of screens) {
    test.describe(`${theme} theme, ${screen.name}`, () => {
      test.use({ colorScheme: theme, viewport: { width: screen.width, height: screen.height } });

      test("every page passes axe and fits the screen", async ({ page }) => {
        test.setTimeout(90_000); // one long walk through every page, with screenshots when SHOTS_DIR is set
        const shot = (name: string) => `${name}-${theme}-${screen.width}`;

        await test.step("signed-out pages", async () => {
          await page.goto("/login");
          await expect(page.locator("html")).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);
          await check(page, shot("login"));

          await page.getByLabel("Email").fill(email);
          await page.getByLabel("Kata sandi", { exact: true }).fill("wrong password!");
          await page.getByRole("button", { name: "Masuk" }).click();
          await expect(page.getByRole("alert")).toBeVisible();
          await check(page, shot("login-error"));

          await page.route("**/api/v1/invitations/lookup", (route) =>
            route.fulfill({ json: { email: "editor@agency.test", agencyRole: "account_manager" } }),
          );
          await page.goto("/invitation#sample-token");
          await expect(page.getByRole("heading", { name: "Terima undangan" })).toBeVisible();
          await check(page, shot("invitation"));
          await page.getByLabel("Kata sandi baru").fill("short");
          await page.getByLabel("Ulangi kata sandi").fill("short");
          await page.getByRole("button", { name: "Simpan kata sandi" }).click();
          await expect(page.getByLabel("Kata sandi baru")).toHaveAccessibleDescription(/minimal 12 karakter/);
          await check(page, shot("invitation-error"));
          await page.unroute("**/api/v1/invitations/lookup");

          await page.goto("/login"); // a change of #fragment alone would not run the loader again
          await page.goto("/invitation#used-token");
          await expect(page.getByRole("heading", { name: "Undangan tidak bisa dipakai" })).toBeVisible();
          await check(page, shot("invitation-invalid"));
        });

        await signIn(page);

        await test.step("Dashboard", async () => {
          if (screen.width < 768) {
            await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
            await expect(page.getByRole("link", { name: "Dashboard", exact: true })).toBeVisible();
            await check(page, shot("navigation"));
            await page.getByRole("link", { name: "Dashboard", exact: true }).click();
          } else {
            await page.getByRole("link", { name: "Dashboard", exact: true }).click();
          }
          await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
          await check(page, shot("dashboard"));
        });

        await test.step("Clients list and its dialog", async () => {
          await page.goto("/clients");
          await expect(page.getByRole("link", { name: /^Kopi Lereng Nusantara/ })).toBeVisible();
          await check(page, shot("clients"));

          await page.getByRole("button", { name: "Tambah Client" }).click();
          const dialog = page.getByRole("dialog", { name: "Tambah Client" });
          await dialog.getByRole("button", { name: "Simpan Client" }).click();
          await expect(dialog.getByLabel("Nama Client")).toHaveAttribute("aria-invalid", "true");
          await check(page, shot("clients-dialog"));
          await page.keyboard.press("Escape");
          await expect(dialog).toBeHidden();
        });

        await test.step("a Client without Brands, then one with Brands", async () => {
          if ((await page.getByRole("link", { name: new RegExp(`^${emptyClient}`) }).count()) === 0) {
            await page.getByRole("button", { name: "Tambah Client" }).click();
            const dialog = page.getByRole("dialog");
            await dialog.getByLabel("Nama Client").fill(emptyClient);
            await dialog.getByRole("button", { name: "Simpan Client" }).click();
            await expect(page.getByText("Client tersimpan.", { exact: true })).toBeVisible();
          } else {
            await page.getByRole("link", { name: new RegExp(`^${emptyClient}`) }).click();
          }
          await expect(page.getByText("Belum ada Brand")).toBeVisible();
          await check(page, shot("client-empty"));

          await page.goto("/clients");
          await page.getByRole("link", { name: /^Kopi Lereng Nusantara/ }).click();
          await expect(page.getByRole("heading", { name: "Kopi Lereng Nusantara", level: 1 })).toBeVisible();
          await check(page, shot("client"));
        });

        await test.step("Brand members page, its invite dialog and a pending Invitation", async () => {
          await page.getByRole("link", { name: /^Kopi Pagi/ }).click();
          await expect(page.getByRole("heading", { name: "Kopi Pagi", level: 1 })).toBeVisible();
          await check(page, shot("brand"));

          await page.getByRole("button", { name: "Undang orang" }).click();
          const dialog = page.getByRole("dialog");
          await dialog.getByLabel("Email").fill("bukan-email");
          await dialog.getByRole("button", { name: "Buat undangan" }).click();
          await expect(dialog.getByLabel("Email")).toHaveAttribute("aria-invalid", "true");
          await check(page, shot("brand-invite-error"));

          await dialog.getByLabel("Email").fill(`tamu-${theme}-${screen.width}@mitra.test`);
          await dialog.getByRole("button", { name: "Buat undangan" }).click();
          await expect(dialog.getByLabel("Tautan undangan")).toBeVisible();
          await check(page, shot("brand-invite-link"));
          await page.keyboard.press("Escape");
          await expect(dialog).toBeHidden();
          await expect(page.getByRole("listitem").filter({ hasText: "Menunggu" }).first()).toBeVisible();
          await check(page, shot("brand-invited"));
        });

        await test.step("design system page and its overlays", async () => {
          await page.goto("/design-system");
          await expect(page.getByRole("heading", { name: "Design system", level: 1 })).toBeVisible();
          await check(page, shot("design-system"));

          const panel = page.locator(`[data-theme-panel="${theme}"]`);
          await panel.getByRole("button", { name: "Dialog", exact: true }).click();
          await expect(page.getByRole("dialog")).toBeVisible();
          await check(page, shot("design-system-dialog"));
          await page.keyboard.press("Escape");
          await expect(page.getByRole("dialog")).toBeHidden();

          await panel.getByRole("button", { name: "Menu" }).click();
          await expect(page.getByRole("menuitem", { name: "Ubah nama" })).toBeVisible();
          await check(page, shot("design-system-menu"));
          await page.keyboard.press("Escape");

          await panel.getByRole("button", { name: "Popover", exact: true }).click();
          await expect(page.getByText("Judul popover")).toBeVisible();
          await check(page, shot("design-system-popover"));
          await page.keyboard.press("Escape");

          await panel.getByRole("combobox", { name: "Peran" }).click();
          await expect(page.getByRole("option", { name: "QC Reviewer" })).toBeVisible();
          await check(page, shot("design-system-select"));
          await page.keyboard.press("Escape");

          await panel.getByRole("button", { name: "Sheet", exact: true }).click();
          await expect(page.getByRole("dialog")).toBeVisible();
          await check(page, shot("design-system-sheet"));
          await page.keyboard.press("Escape");
          await expect(page.getByRole("dialog")).toBeHidden();
        });

        await test.step("the Agency's Voices and the dialog for a new version", async () => {
          await page.goto("/agency/voices");
          await expect(page.getByLabel("Pratinjau Suara Maya, versi 1")).toBeVisible();
          await check(page, shot("agency-voices"));
          await page.getByRole("button", { name: "Simpan Voice Version untuk Suara Maya" }).click();
          await expect(page.getByRole("dialog")).toBeVisible();
          await check(page, shot("agency-voices-version"));
          await page.keyboard.press("Escape");
          await expect(page.getByRole("dialog")).toBeHidden();
        });

        await test.step("the Agency's Characters, and one draft with its Scene test dialog", async () => {
          await page.goto("/agency/characters");
          await expect(page.getByRole("img", { name: "Potret master Maya" })).toBeVisible();
          await check(page, shot("agency-characters"));
          await page.getByRole("link", { name: "Buka Maya" }).click();
          await expect(page.getByText("dicatat sebagai Overhead Agency")).toBeVisible();
          await check(page, shot("agency-character"));
          await page.getByRole("button", { name: "Catat Uji di dua latar berbeda" }).click();
          await expect(page.getByRole("dialog")).toBeVisible();
          await check(page, shot("agency-character-setting"));
          await page.keyboard.press("Escape");
          await expect(page.getByRole("dialog")).toBeHidden();
        });

        await test.step("not found", async () => {
          await page.goto("/clients/999999");
          await expect(page.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
          await check(page, shot("not-found"));
        });
      });

      test("Users, Brands, Products and SKU pages pass axe and fit the screen", async ({ page, browser }) => {
        test.setTimeout(90_000);
        const shot = (name: string) => `${name}-${theme}-${screen.width}`;

        await test.step("Agency Admin: Users and the Brand access dialog", async () => {
          await signIn(page);
          await page.goto("/users");
          await expect(page.getByRole("heading", { name: "Pengguna", level: 1 })).toBeVisible();
          await check(page, shot("users"));

          await page.goto("/audit");
          await expect(page.getByRole("heading", { name: "Jejak audit", level: 1 })).toBeVisible();
          await check(page, shot("audit"));

          await page.goto("/brands");
          await expect(page.getByRole("heading", { name: "Brand saya", level: 1 })).toBeVisible();
          await check(page, shot("brands-empty"));

          await page.goto("/clients");
          await page.getByRole("link", { name: /^Kopi Lereng Nusantara/ }).click();
          await page.getByRole("link", { name: /^Kopi Pagi/ }).click();
          await page.getByRole("button", { name: "Aksi lain" }).click();
          await page.getByRole("menuitem", { name: "Beri akses" }).click();
          await expect(page.getByRole("dialog")).toBeVisible();
          await check(page, shot("brand-access-dialog"));
          await page.keyboard.press("Escape");
        });

        await test.step("Editor: Brand saya, Products and the SKU references", async () => {
          const { context, page: editor } = await personPage(browser, theme, screen);
          await check(editor, shot("brands"));
          await editor.getByRole("link", { name: /Brand Katalog/ }).click();
          await expect(editor).toHaveURL(/\/brands\/\d+$/);
          await editor.goto(`${editor.url()}/products`);
          await expect(editor.getByRole("heading", { name: "Rose Lipstick", level: 2 })).toBeVisible();
          await check(editor, shot("products"));
          await editor.getByRole("link", { name: "Rose 02" }).click();
          await expect(editor.getByRole("img", { name: /rose-02\.png/ })).toBeVisible();
          await check(editor, shot("sku"));
          await editor.getByRole("button", { name: "Impor referensi" }).click();
          await expect(editor.getByRole("dialog")).toBeVisible();
          await check(editor, shot("sku-import"));
          await context.close();
        });
      });
    });
  }

  test.describe(`${theme} theme, keyboard`, () => {
    test.use({ colorScheme: theme });

    test("the skip link and every control show a focus indicator", async ({ page }) => {
      await signIn(page);
      // The client-side sign-in leaves focus on the removed submit button; start from the document like a fresh load.
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
      await page.keyboard.press("Tab");
      const skip = page.getByRole("link", { name: "Langsung ke konten" });
      await expect(skip).toBeFocused();
      expect((await skip.boundingBox())?.y).toBeGreaterThanOrEqual(0);

      // Tab through the sidebar and the page; each focused control must draw an outline or a ring.
      for (let i = 0; i < 12; i++) {
        await page.keyboard.press("Tab");
        const visible = await page.evaluate(() => {
          const el = document.activeElement;
          if (!el || el === document.body) return true;
          const s = getComputedStyle(el);
          return (s.outlineStyle !== "none" && parseFloat(s.outlineWidth) >= 2) || s.boxShadow !== "none";
        });
        expect(visible).toBe(true);
      }
    });
  });
}

test.describe("theme choice", () => {
  test("follows the system, switches from the sidebar and survives a reload", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "dark" });
    await signIn(page);
    await expect(page.locator("html")).toHaveClass(/dark/);

    await page.getByRole("button", { name: "Mode terang" }).click();
    await expect(page.locator("html")).not.toHaveClass(/dark/);
    await expect(page.getByRole("button", { name: "Mode gelap" })).toBeVisible();
    expect(await page.evaluate(() => localStorage.getItem("studio-theme"))).toBe("light");

    await page.reload();
    await expect(page.locator("html")).not.toHaveClass(/dark/);
    await expect(page.getByRole("button", { name: "Mode gelap" })).toBeVisible();

    await page.getByRole("button", { name: "Mode gelap" }).click();
    await page.reload();
    await expect(page.locator("html")).toHaveClass(/dark/);
  });

  test("is applied before the app loads, so there is no flash", async ({ page }) => {
    await page.route("**/assets/*.js", (route) => route.abort());
    await page.emulateMedia({ colorScheme: "light" });
    await page.goto("/login");
    await expect(page.locator("html")).not.toHaveClass(/dark/);

    await page.evaluate(() => localStorage.setItem("studio-theme", "dark"));
    await page.goto("/login");
    await expect(page.locator("html")).toHaveClass(/dark/);
  });
});
