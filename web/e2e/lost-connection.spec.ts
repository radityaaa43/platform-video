import { expect, test, type Page } from "@playwright/test";

import { expectNoAxeViolations } from "./axe";

const password = "correct horse battery";

async function signIn(page: Page) {
  await page.goto("/clients");
  await page.getByLabel("Email").fill("admin@agency.test");
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).toHaveURL(/\/clients$/);
}

/** axe, and no sideways scroll, at both widths and in both themes. */
async function checkLook(page: Page, shot: string) {
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    for (const colorScheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme });
      await expectNoAxeViolations(page);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
      if (process.env.SHOTS_DIR) await page.screenshot({ path: `${process.env.SHOTS_DIR}/t257-${shot}-${width}-${colorScheme}.png` });
    }
  }
  await page.setViewportSize({ width: 1280, height: 720 });
}

// Runs after first-agency-admin.spec.ts (files run alphabetically, one worker): the Agency Admin exists. It saves nothing.
test("a page opened offline says so, and Coba lagi opens it once the connection is back", async ({ page, context }) => {
  await signIn(page);
  await context.setOffline(true);
  await page.getByRole("link", { name: "Brand saya" }).click();
  await expect(page.getByRole("heading", { name: "Halaman gagal dimuat", level: 1 })).toBeVisible();
  await expect(page.getByText("Periksa koneksi Anda, lalu coba lagi.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Brand saya" })).toBeVisible(); // the shell stays
  await checkLook(page, "offline-page");

  await context.setOffline(false);
  await page.getByRole("button", { name: "Coba lagi" }).click();
  await expect(page.getByRole("heading", { name: "Brand saya", level: 1 })).toBeVisible();
});

test("a chunk missing after a new build reloads the page once, then shows the error", async ({ page }) => {
  await signIn(page);
  // The API answers an unknown asset with index.html, as it would after a build replaced the chunk.
  await page.route("**/assets/brands-*.js", (route) => route.fulfill({ contentType: "text/html", body: "<!doctype html>" }));
  let documents = 0;
  page.on("request", (r) => {
    if (r.isNavigationRequest()) documents++;
  });
  await page.getByRole("link", { name: "Brand saya" }).click();
  await expect(page.getByRole("heading", { name: "Halaman gagal dimuat", level: 1 })).toBeVisible();
  await expect(page).toHaveURL(/\/brands$/);
  expect(documents).toBe(1);

  await page.unroute("**/assets/brands-*.js");
  await page.getByRole("button", { name: "Coba lagi" }).click();
  await expect(page.getByRole("heading", { name: "Brand saya", level: 1 })).toBeVisible();
});

test("a form whose request fails keeps its dialog and values, and does not blame the field", async ({ page, context }) => {
  await signIn(page);
  await page.getByRole("button", { name: "Tambah Client" }).first().click();
  const dialog = page.getByRole("dialog");
  const name = dialog.getByLabel("Nama Client");
  await name.fill("PT Koneksi Terputus");

  await test.step("offline", async () => {
    let posts = 0;
    page.on("request", (r) => {
      if (r.method() === "POST") posts++;
    });
    await context.setOffline(true);
    await dialog.getByRole("button", { name: "Simpan Client" }).click();
    await expect(dialog.getByRole("alert")).toContainText("Koneksi terputus");
    await expect(name).toHaveValue("PT Koneksi Terputus");
    await expect(name).not.toHaveAttribute("aria-invalid", "true");
    expect(posts).toBe(1); // never sent again by itself
    await checkLook(page, "offline-form");
    await context.setOffline(false);
  });

  await test.step("server error", async () => {
    await page.route("**/api/v1/clients", (route) => (route.request().method() === "POST" ? route.fulfill({ status: 500, json: { error: "internal_error" } }) : route.continue()));
    await dialog.getByRole("button", { name: "Simpan Client" }).click();
    await expect(dialog.getByRole("alert")).toContainText("Permintaan gagal diproses.");
    await expect(name).toHaveValue("PT Koneksi Terputus");
    await expect(name).not.toHaveAttribute("aria-invalid", "true");
  });

  await test.step("a wrong name is still shown on the field", async () => {
    await name.fill("");
    await dialog.getByRole("button", { name: "Simpan Client" }).click();
    await expect(name).toHaveAccessibleDescription(/Isi nama/);
    await expect(dialog.getByRole("alert")).toHaveText("Isi nama, paling banyak 100 karakter."); // the field's own error, and no other
  });
});
