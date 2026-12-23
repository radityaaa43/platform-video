import { expect, test, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

// Runs after first-agency-admin.spec.ts (files run alphabetically, one worker), which bootstraps this admin.
const email = "admin@agency.test";
const password = "correct horse battery";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** Opens a NameDialog by its button, submits the name and waits for the dialog to close. */
async function submitName(page: Page, button: string, label: string, name: string) {
  await page.getByRole("button", { name: button }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel(label).fill(name);
  await dialog.getByRole("button", { name: /^Simpan/ }).click();
  await expect(dialog).toBeHidden();
}

test("Agency Admin sets up the pilot shape: Client A with Brands A1 and A2, Client B with Brand B1", async ({ page }) => {
  await test.step("sign in and open the empty Clients page", async () => {
    await page.goto("/clients");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Kata sandi", { exact: true }).fill(password);
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(page.getByText("Belum ada Client")).toBeVisible();
    await expectNoAxeViolations(page);
  });

  await test.step("an empty or duplicate name is refused inside the dialog", async () => {
    await page.getByRole("button", { name: "Tambah Client" }).click();
    const dialog = page.getByRole("dialog", { name: "Tambah Client" });
    await dialog.getByRole("button", { name: "Simpan Client" }).click();
    await expect(dialog.getByLabel("Nama Client")).toHaveAccessibleDescription("Isi nama, paling banyak 100 karakter.");
    await expect(dialog.getByLabel("Nama Client")).toHaveAttribute("aria-invalid", "true");
    await expectNoAxeViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
  });

  await test.step("create Client A and Client B", async () => {
    // A saved Client or Brand opens on its own page; going back returns to the list it was added from.
    await submitName(page, "Tambah Client", "Nama Client", "Kopi Lereng");
    await expect(page.getByRole("heading", { name: "Kopi Lereng", level: 1 })).toBeVisible();
    await page.goBack();
    await submitName(page, "Tambah Client", "Nama Client", "Glow Lab");
    await page.goto("/clients");
    await expect(page.getByRole("link", { name: /^Kopi Lereng/ })).toBeVisible();
    await expect(page.getByRole("link", { name: /^Glow Lab/ })).toBeVisible();

    await page.getByRole("button", { name: "Tambah Client" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Nama Client").fill(" kopi LERENG ");
    await dialog.getByRole("button", { name: "Simpan Client" }).click();
    await expect(dialog.getByLabel("Nama Client")).toHaveAccessibleDescription("Nama ini sudah dipakai. Gunakan nama lain.");
    await expectNoAxeViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expectNoAxeViolations(page);
    await expectNoHorizontalOverflow(page);
  });

  await test.step("Client A: add Brands A1 and A2, then rename the Client", async () => {
    await page.getByRole("link", { name: /^Kopi Lereng/ }).click();
    await expect(page.getByRole("heading", { name: "Kopi Lereng", level: 1 })).toBeVisible();
    await expect(page.getByText("Belum ada Brand")).toBeVisible();
    await expectNoAxeViolations(page);

    await submitName(page, "Tambah Brand", "Nama Brand", "Kopi Pagi");
    await expect(page.getByRole("heading", { name: "Kopi Pagi", level: 1 })).toBeVisible();
    await page.goBack();
    await submitName(page, "Tambah Brand", "Nama Brand", "Kopi Senja");
    await page.goBack();
    await expect(page.getByRole("listitem").filter({ hasText: "Kopi Pagi" })).toBeVisible();
    await expect(page.getByRole("listitem").filter({ hasText: "Kopi Senja" })).toBeVisible();

    await submitName(page, "Ubah nama", "Nama Client", "Kopi Lereng Nusantara");
    await expect(page.getByRole("heading", { name: "Kopi Lereng Nusantara", level: 1 })).toBeVisible();
    await expectNoAxeViolations(page);
    await expectNoHorizontalOverflow(page);
  });

  await test.step("Client A: record the Retention Policy, refuse a bad value, keep the saved one", async () => {
    const months = page.getByLabel("Masa simpan (bulan)");
    const save = page.getByRole("button", { name: "Simpan Retention Policy" });
    await months.fill("0");
    await save.click();
    await expect(page.getByText("Isi masa simpan dengan bilangan bulat positif, dalam bulan.")).toBeVisible();
    await expectNoAxeViolations(page);

    await page.getByLabel("Tanggal akhir kontrak").fill("2027-06-30");
    await months.fill("12");
    await save.click();
    await expect(page.getByText("Retention Policy tersimpan.")).toBeVisible();
    await page.reload();
    await expect(page.getByLabel("Tanggal akhir kontrak")).toHaveValue("2027-06-30");
    await expect(months).toHaveValue("12");
    await expectNoAxeViolations(page);
    await expectNoHorizontalOverflow(page);
  });

  await test.step("Client B: add Brand B1; the list counts Brands per Client", async () => {
    await page.getByRole("link", { name: "Client", exact: true }).first().click();
    await page.getByRole("link", { name: /^Glow Lab/ }).click();
    await submitName(page, "Tambah Brand", "Nama Brand", "Glow Skin");
    await expect(page.getByRole("heading", { name: "Glow Skin", level: 1 })).toBeVisible();
    await page.goBack();
    await expect(page.getByRole("listitem").filter({ hasText: "Glow Skin" })).toBeVisible();

    await page.getByRole("link", { name: "Client", exact: true }).first().click();
    await expect(page.getByRole("link", { name: /^Kopi Lereng Nusantara\s*2 Brand/ })).toBeVisible();
    await expect(page.getByRole("link", { name: /^Glow Lab\s*1 Brand/ })).toBeVisible();
    await expectNoAxeViolations(page);
  });

  await test.step("a Client that does not exist shows the not-found page", async () => {
    await page.goto("/clients/999999");
    await expect(page.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
    await expectNoAxeViolations(page);
  });
});

test("the Clients pages fit a 390 px phone", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/clients");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.getByRole("heading", { name: "Client", exact: true })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);

  await page.getByRole("link", { name: /^Kopi Lereng Nusantara/ }).click();
  await expect(page.getByRole("heading", { name: "Kopi Lereng Nusantara", level: 1 })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
});
