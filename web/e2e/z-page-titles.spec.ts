import { expect, test } from "@playwright/test";

import { expectNoAxeViolations } from "./axe";

// Runs last (files run alphabetically, one worker): the Agency Admin exists. Builds its own Client "Mitra Judul" with Brand Judul.
test("every page sets its own document title, Brand pages name their Brand", async ({ page }) => {
  const titles: string[] = [];
  const expectTitle = async (path: string, title: string) => {
    await page.goto(path);
    await expect(page).toHaveTitle(title);
    titles.push(title);
  };

  await expectTitle("/login", "Masuk ke Studio, Studio");
  await page.getByLabel("Email").fill("admin@agency.test");
  await page.getByLabel("Kata sandi", { exact: true }).fill("correct horse battery");
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);

  await page.goto("/clients");
  await page.getByRole("button", { name: "Tambah Client" }).click();
  await page.getByRole("dialog").getByLabel("Nama Client").fill("Mitra Judul");
  await page.getByRole("dialog").getByRole("button", { name: "Simpan Client" }).click();
  await expect(page).toHaveURL(/\/clients\/\d+$/);
  const clientURL = new URL(page.url()).pathname;
  await page.getByRole("button", { name: "Tambah Brand" }).click();
  await page.getByRole("dialog").getByLabel("Nama Brand").fill("Brand Judul");
  await page.getByRole("dialog").getByRole("button", { name: "Simpan Brand" }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  const brandURL = new URL(page.url()).pathname;
  const brandId = brandURL.split("/").pop();
  // The Brand pages other than its access page need an assignment.
  await page.getByRole("region", { name: "Brand", exact: true }).getByRole("button", { name: "Tetapkan diri saya" }).click();
  await page.getByRole("dialog").getByRole("radio", { name: "Editor" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Tetapkan diri saya" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await expectTitle("/dashboard", "Dashboard, Studio");
  await expectTitle("/clients", "Client, Studio");
  await expectTitle(clientURL, "Mitra Judul, Client, Studio");
  await expectTitle(brandURL, "Brand Judul, Mitra Judul, Studio");
  await expectTitle(`/brands/${brandId}`, "Brand Judul, Brand saya, Studio");
  await expectTitle(`/brands/${brandId}/products`, "Product, Brand Judul, Studio");
  await expectTitle(`/brands/${brandId}/scenes`, "Scene, Brand Judul, Studio");
  await expectTitle(`/brands/${brandId}/publication`, "Publikasi, Brand Judul, Studio");
  await expectTitle(`/brands/${brandId}/settings`, "Pengaturan Brand, Brand Judul, Studio");
  await expectTitle("/agency/voices", "Voice, Library Agency, Studio");
  await expectTitle("/agency/characters", "Character, Library Agency, Studio");
  await expectTitle("/qc", "Antrean QC, Studio");
  await expectNoAxeViolations(page);

  expect(new Set(titles).size).toBe(titles.length);
});
