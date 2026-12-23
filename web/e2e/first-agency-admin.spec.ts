import { execFileSync } from "node:child_process";

import { expect, test } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

import { serverEnv } from "../playwright.config";

const email = "admin@agency.test";
const password = "correct horse battery";

/** Runs the bootstrap command as an operator would and returns the link it prints once. */
function bootstrapAdmin(): string {
  const out = execFileSync("go", ["run", "./cmd/api", "bootstrap-admin", "-email", email], {
    cwd: "..",
    env: { ...process.env, ...serverEnv },
    encoding: "utf8",
  });
  const link = out.match(/^http\S+\/invitation#[\w-]+$/m)?.[0];
  if (!link) throw new Error(`no Invitation link in bootstrap output:\n${out}`);
  return link;
}

test("first Agency Admin accepts the Invitation, signs in, sees Clients and signs out", async ({ page }) => {
  await test.step("signed out, the Clients page sends the browser to sign-in", async () => {
    await page.goto("/clients");
    await expect(page).toHaveURL(/\/login\?next=%2Fclients$/);
    await expect(page.getByRole("heading", { name: "Masuk ke Studio" })).toBeVisible();
    await expect(page.getByText("Akun dibuat lewat undangan. Belum punya akun? Hubungi Agency Admin Anda.")).toBeVisible();
    if (process.env.SHOTS_DIR) await page.screenshot({ path: `${process.env.SHOTS_DIR}/t82-login.png`, fullPage: true });
    await expectNoAxeViolations(page);
  });

  const link = bootstrapAdmin();

  await test.step("accept the Invitation by choosing a password", async () => {
    await page.goto(link);
    await expect(page.getByRole("heading", { name: "Terima undangan" })).toBeVisible();
    await expect(page.getByText(email)).toBeVisible();
    await expectNoAxeViolations(page);

    await page.getByLabel("Kata sandi baru").fill(password);
    await page.getByLabel("Ulangi kata sandi").fill("a different password");
    await page.getByRole("button", { name: "Simpan kata sandi" }).click();
    await expect(page.getByLabel("Ulangi kata sandi")).toHaveAccessibleDescription(/Kedua kata sandi belum sama/);
    await expect(page.getByLabel("Kata sandi baru")).not.toHaveAttribute("aria-invalid", "true");
    await expectNoAxeViolations(page);

    await page.getByLabel("Ulangi kata sandi").fill(password);
    await page.getByRole("button", { name: "Simpan kata sandi" }).click();
    await expect(page).toHaveURL(/\/login\?accepted=1$/);
    await expect(page.getByText("Kata sandi tersimpan.")).toBeVisible();
    await expectNoAxeViolations(page);
  });

  await test.step("the used Invitation link no longer works", async () => {
    await page.goto(link);
    await expect(page.getByRole("heading", { name: "Undangan tidak bisa dipakai" })).toBeVisible();
    await expectNoAxeViolations(page);
    await page.getByRole("link", { name: "Ke halaman masuk" }).click();
    await expect(page).toHaveURL(/\/login$/);
  });

  await test.step("a wrong password is refused", async () => {
    await page.goto("/login");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Kata sandi", { exact: true }).fill("wrong password!");
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(page.getByRole("alert")).toHaveText("Email atau kata sandi salah. Periksa lagi, lalu masuk kembali.");
    await expectNoAxeViolations(page);
  });

  await test.step("sign in, land on the Dashboard and see the empty Clients page", async () => {
    await page.getByLabel("Kata sandi", { exact: true }).fill(password);
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(page).toHaveURL(/\/dashboard$/);
    await page.goto("/clients");
    await expect(page.getByRole("heading", { name: "Client", exact: true })).toBeVisible();
    await expect(page.getByText("Belum ada Client")).toBeVisible();
    await expectNoAxeViolations(page);
  });

  await test.step("sign out; the next visit shows sign-in again", async () => {
    await page.getByRole("button", { name: "Keluar" }).click();
    await expect(page).toHaveURL(/\/login$/);
    await page.goto("/clients");
    await expect(page).toHaveURL(/\/login\?next=%2Fclients$/); // signed out by choice: no word about an ended session
  });
});

test("repeated failed sign-ins are throttled, whether or not the email has an account", async ({ page }) => {
  await page.goto("/login");
  const wrong = "Email atau kata sandi salah. Periksa lagi, lalu masuk kembali.";
  const attempt = async (alert: string) => {
    await page.getByLabel("Email").fill("ghost@agency.test");
    await page.getByLabel("Kata sandi", { exact: true }).fill("wrong password!");
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(page.getByRole("alert")).toHaveText(alert);
  };
  for (let i = 0; i < 5; i++) await attempt(wrong);
  await attempt("Terlalu banyak percobaan masuk yang gagal. Tunggu sekitar 15 menit, lalu coba lagi.");
  await expectNoAxeViolations(page);
});
