import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-z-instagram-publishing.spec.ts (files run alphabetically, one worker): the Video Version that spec finished
// has a draft package on the manual TikTok account @lumbung.oat. This spec approves it, the Account Manager schedules it for the next
// whole minute, the publish worker (cmd/publisher, running beside the API) makes it upload-ready, and the Publisher downloads the
// package and records the manual proof. The send-time rules (revalidation, holds, no TikTok call) are proved at the API seam in
// internal/api/tiktok_test.go.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const approverEmail = "approver@katalog.test";
const password = "correct horse battery";
const postLink = "https://www.tiktok.com/@lumbung.oat/video/7300000000000000001";

const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t34-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t34-${name}.png`), fullPage: true });
}

const csrfTokens = new WeakMap<Page, string>();

async function csrf(page: Page) {
  let token = csrfTokens.get(page);
  if (!token) {
    token = ((await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string }).csrfToken;
    csrfTokens.set(page, token);
  }
  return token;
}

/** Calls the JSON API as the person signed in on `page`, the way the app does. */
async function call<T = unknown>(page: Page, method: string, path: string, data?: unknown): Promise<T> {
  const res = await page.request.fetch(`/api/v1${path}`, { method, data, headers: { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": await csrf(page) } });
  expect(res.status(), `${method} ${path}`).toBeLessThan(300);
  return res.status() === 204 ? (undefined as T) : ((await res.json()) as T);
}

async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0]) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

async function katalogId(page: Page) {
  return (await call<{ brands: { id: number; name: string }[] }>(page, "GET", "/brands")).brands.find((b) => b.name === "Brand Katalog")!.id;
}

async function openPublication(page: Page) {
  await page.goto(`/brands/${await katalogId(page)}/publication`);
  await expect(page.getByRole("heading", { name: "Publikasi", level: 1 })).toBeVisible();
}

/** The Dashboard row of a publishing job: it leads to the place on the Publikasi page where the job is done. */
async function openJob(page: Page, name: RegExp) {
  await page.goto("/dashboard");
  const job = page.getByRole("region", { name: "Perlu tindakan Anda" }).getByRole("link", { name });
  await expect(job).toBeVisible();
  await expectNoAxeViolations(page);
  await expectNoHorizontalOverflow(page);
  await job.click();
}

const schedule = (page: Page) => page.getByRole("region", { name: "Jadwal publikasi" });
const tiktokRow = (page: Page) => schedule(page).getByRole("listitem").filter({ hasText: "TikTok @lumbung.oat" });

/** "YYYY-MM-DDTHH:MM" of a moment on the wall clock of a zone. */
function wallClock(at: Date, timeZone: string) {
  const parts = Object.fromEntries(new Intl.DateTimeFormat("en-CA", { timeZone, hourCycle: "h23", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" }).formatToParts(at).map((p) => [p.type, p.value]));
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`;
}

test("the TikTok package of the newest Video Version is approved", async ({ browser }) => {
  const editor = await newPerson(browser, editorEmail);
  const brandId = await katalogId(editor);
  const { packages } = await call<{ packages: { id: number; status: string; account: { channel: string; mode: string } }[] }>(editor, "GET", `/brands/${brandId}/publication-packages`);
  const draft = packages.find((p) => p.account.channel === "tiktok" && p.account.mode === "manual" && p.status === "draft")!;
  await call(editor, "POST", `/brands/${brandId}/publication-packages/${draft.id}/submissions`);
  const approver = await newPerson(browser, approverEmail);
  await call(approver, "POST", `/brands/${brandId}/publication-packages/${draft.id}/approvals`, { decision: "approved", comment: "" });
});

test("the Account Manager schedules it, and once due it waits as a package for manual upload", async ({ browser }) => {
  test.setTimeout(240_000);
  const p = await newPerson(browser, managerEmail);
  await openJob(p, /1 paket posting siap dijadwalkan/);
  await expect(p).toHaveURL(/\/publication\?jadwalkan=\d+$/); // the form is open on that package
  const dialog = p.getByRole("dialog", { name: "Jadwalkan publikasi" });
  await expect(dialog.getByRole("combobox", { name: "Paket posting" })).toContainText("@lumbung.oat");
  // The form takes whole minutes: the first one at least 15 s away, so the row reads Terjadwal before the worker acts on it.
  const due = new Date(Math.ceil((Date.now() + 15_000) / 60_000) * 60_000);
  await dialog.getByLabel("Tanggal dan jam").fill(wallClock(due, "Asia/Jakarta"));
  await dialog.getByRole("button", { name: "Jadwalkan" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(tiktokRow(p).getByText("Terjadwal")).toBeVisible();

  await expect(async () => {
    await p.reload();
    await expect(tiktokRow(p).getByText("Siap diunggah manual", { exact: true })).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 200_000, intervals: [2000] });
  const row = tiktokRow(p);
  await expect(row).toContainText("Belum ada yang tayang");
  await expect(row.getByRole("link", { name: /Unduh paket/ })).toBeVisible();
  await expectNoAxeViolations(p);
  await shot(p, "upload-ready-1440");

  // The package is a zip with the video, the caption and the instructions.
  const href = (await row.getByRole("link", { name: /Unduh paket/ }).getAttribute("href"))!;
  const res = await p.request.get(href);
  expect(res.status()).toBe(200);
  expect(res.headers()["content-type"]).toBe("application/zip");
  expect((await res.body()).subarray(0, 2).toString()).toBe("PK");
});

test("an Editor sees the package wait but cannot download or prove it", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openPublication(p);
  await expect(tiktokRow(p).getByText("Siap diunggah manual", { exact: true })).toBeVisible();
  await expect(tiktokRow(p).getByRole("link")).toHaveCount(0);
  await expect(tiktokRow(p).getByRole("button")).toHaveCount(0);
  await expectNoAxeViolations(p);
});

test("the Account Manager records the manual proof and only then is the post live", async ({ browser }) => {
  const p = await newPerson(browser, managerEmail);
  await openJob(p, /1 unggahan TikTok belum dicatat/);
  await expect(p).toHaveURL(/\/publication#intent-\d+$/);
  await expect(tiktokRow(p)).toBeInViewport();
  await tiktokRow(p).getByRole("button", { name: /Catat bukti unggah/ }).click();
  const dialog = p.getByRole("dialog", { name: "Catat bukti unggah" });

  await dialog.getByLabel("Tautan postingan").fill("https://example.com/video/1");
  await dialog.getByLabel("Waktu posting").fill("2026-01-01T10:00");
  await dialog.getByRole("button", { name: "Catat bukti" }).click();
  await expect(dialog.getByLabel("Waktu posting")).toHaveAccessibleDescription(/Isi tautan postingan TikTok/);
  await expect(p.getByText("Siap diunggah manual", { exact: true })).toBeVisible(); // a refused proof changes nothing; the page behind the dialog is hidden from roles
  await expectNoAxeViolations(p);
  await shot(p, "proof-error-1440");

  await dialog.getByLabel("Tautan postingan").fill(postLink);
  await dialog.getByRole("button", { name: "Catat bukti" }).click();
  await expect(dialog).toHaveCount(0);
  const row = tiktokRow(p);
  await expect(row.getByText("Tayang", { exact: true })).toBeVisible();
  await expect(row).toContainText(`Bukti unggah manual: ${postLink}`);
  await expect(row.getByRole("link", { name: /Unduh paket/ })).toHaveCount(0);
  await expectNoAxeViolations(p);
  await shot(p, "published-1440");
  await p.goto("/dashboard");
  await expect(p.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
  await expect(p.getByRole("link", { name: /unggahan TikTok belum dicatat/ })).toHaveCount(0);
});

for (const screen of screens) {
  test(`the Jadwal publikasi section with a manual proof fits the screen, ${screen.width} px`, async ({ browser }) => {
    const p = await newPerson(browser, managerEmail, screen);
    await openPublication(p);
    await expect(tiktokRow(p).getByText("Tayang", { exact: true })).toBeVisible();
    await expectNoHorizontalOverflow(p);
    await expectNoAxeViolations(p);
    await shot(p, `schedule-${screen.width}`);
  });
}

// No fake channel here loses an answer, so the queue's answer is stubbed: which posts are in it is proved in internal/api. The post is real.
for (const colorScheme of ["light", "dark"] as const) {
  for (const screen of screens) {
    test(`a post with an unknown result says so on the Dashboard and opens on Publikasi, ${colorScheme} theme, ${screen.width} px`, async ({ browser }) => {
      const p = await newPerson(browser, managerEmail, screen);
      await p.emulateMedia({ colorScheme });
      const brandId = await katalogId(p);
      const { intents } = await call<{ intents: { id: number; account: { channel: string } }[] }>(p, "GET", `/brands/${brandId}/publication-intents`);
      const intentId = intents.find((i) => i.account.channel === "tiktok")!.id;
      await p.route("**/api/v1/work-queue", (route) =>
        route.fulfill({
          json: {
            items: [
              {
                kind: "publication_uncertain", count: 1, brandId, brandName: "Brand Katalog", campaignId: 1, campaignName: "Serum", adId: 1, variantId: 1, variantPosition: 2,
                packageId: 1, intentId, coreMessage: "Pesan", channel: "instagram", accountHandle: "lumbung.oat",
              },
            ],
          },
        }),
      );
      await openJob(p, /Hasil kiriman belum diketahui.*Brand Katalog, Serum, Instagram @lumbung\.oat, Variant 2\. Coba ulang memeriksa channel lebih dulu/);
      await expect(p).toHaveURL(new RegExp(`/publication#intent-${intentId}$`));
      await expect(tiktokRow(p)).toBeInViewport();
    });
  }
}
