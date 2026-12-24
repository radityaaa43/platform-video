import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { expectNoAxeViolations } from "./axe";

// What the two acceptance specs share (workflow-zzz-acceptance*.spec.ts): the people journey.setup.ts makes, and how each opens the pages.
const baseURL = () => test.info().project.use.baseURL!; // each flow runs in its own group, against its own server
export const managerEmail = "manager@katalog.test";
export const editorEmail = "editor@katalog.test";
export const reviewerEmail = "qc@katalog.test";
export const approverEmail = "approver@katalog.test";
const password = "correct horse battery";

export const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t36-<name>.png there. The app scrolls inside its own panel, so the window is made tall for the shot. */
export async function shot(page: Page, name: string, height = 2400) {
  if (!process.env.SHOTS_DIR) return;
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t36-${name}.png`) });
  await page.setViewportSize(size);
}

/** The page as the person sees it: no axe violation, nothing wider than the screen, and a screenshot. */
export async function inspect(page: Page, name: string) {
  await expectNoAxeViolations(page);
  await expectNoHorizontalOverflow(page);
  await shot(page, `${name}-${page.viewportSize()!.width}`);
}

const csrfTokens = new WeakMap<Page, string>();

/** Calls the JSON API as the person signed in on `page`, the way the app does. */
async function call<T = unknown>(page: Page, method: string, path: string, data?: unknown): Promise<T> {
  let token = csrfTokens.get(page);
  if (!token) {
    token = ((await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string }).csrfToken;
    csrfTokens.set(page, token);
  }
  const res = await page.request.fetch(`/api/v1${path}`, { method, data, headers: { Origin: baseURL(), "X-CSRF-Token": token } });
  expect(res.status(), `${method} ${path}`).toBeLessThan(300);
  return res.status() === 204 ? (undefined as T) : ((await res.json()) as T);
}

export async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0]) {
  const context = await browser.newContext({ baseURL: baseURL(), locale: "id-ID", viewport });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

export async function katalogId(page: Page) {
  return (await call<{ brands: { id: number; name: string }[] }>(page, "GET", "/brands")).brands.find((b) => b.name === "Brand Katalog")!.id;
}

/** Records the next Brand Mandate version: Approval and human QC required or waived, Auto Publication on or off. */
export async function setMandate(manager: Page, o: { waived: boolean; autoPublication: boolean }) {
  const brandId = await katalogId(manager);
  const view = await call<{
    version: { version: number; approvalPolicy: string; segregationOfDuties: boolean; generationLimit: unknown; brandApprovers: { id: number }[]; publishers: { id: number }[] };
  }>(manager, "GET", `/brands/${brandId}/mandate`);
  const v = view.version;
  await call(manager, "PUT", `/brands/${brandId}/mandate`, {
    baseVersion: v.version,
    approvalAndQcRequired: !o.waived,
    approvalPolicy: v.approvalPolicy,
    segregationOfDuties: v.segregationOfDuties,
    autoPublication: o.autoPublication,
    generationLimit: v.generationLimit,
    brandApproverIds: v.brandApprovers.map((p) => p.id),
    publisherIds: v.publishers.map((p) => p.id),
  });
}

export const openCampaigns = async (page: Page) => {
  await page.goto(`/brands/${await katalogId(page)}/campaigns`);
  await expect(page.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
};

const openCampaign = async (page: Page, name: string) => {
  await openCampaigns(page);
  await page.getByRole("link", { name: new RegExp(name) }).click();
  await expect(page.getByRole("heading", { name, level: 1 })).toBeVisible();
};

const brief = (name: string) => ({
  name,
  goal: "Naikkan penjualan serum baru di Instagram dan TikTok",
  audience: "Perempuan 25-34 tahun di kota besar",
});

/** The Account Manager's Campaign form: the brief, both channels, the locked Character and the SKU. */
export async function createCampaign(manager: Page, name: string) {
  const b = brief(name);
  await openCampaigns(manager);
  await manager.getByRole("button", { name: "Buat Campaign" }).click();
  const dialog = manager.getByRole("dialog");
  await expectNoAxeViolations(manager);
  await dialog.getByLabel("Nama Campaign").fill(b.name);
  await dialog.getByLabel("Tujuan").fill(b.goal);
  await dialog.getByLabel("Audiens").fill(b.audience);
  await dialog.getByRole("checkbox", { name: "Instagram" }).check();
  await dialog.getByRole("checkbox", { name: "TikTok" }).check();
  await dialog.getByLabel("Jumlah Deliverable").fill("2");
  await dialog.getByLabel("Durasi target (detik)").fill("30");
  await dialog.getByLabel("Tenggat").fill("2027-12-31");
  await dialog.getByLabel("Tone").fill("Hangat dan jujur");
  await dialog.getByLabel("CTA").fill("Beli sekarang di toko resmi");
  await dialog.getByRole("button", { name: "Lanjut" }).click();
  await dialog.getByRole("combobox", { name: "Character default" }).click();
  await manager.getByRole("option", { name: "Nadia, versi 1" }).click();
  await dialog.getByRole("checkbox", { name: "Rose Lipstick / Rose 02" }).check();
  await dialog.getByRole("button", { name: "Lanjut" }).click();
  await dialog.getByRole("button", { name: "Simpan Campaign" }).click();
  await expect(manager.getByText("Campaign tersimpan.")).toBeVisible();
  await expect(manager.getByRole("link", { name: new RegExp(name) })).toBeVisible();
}

/** 'Buat Storyboard' with "Draf dengan AI": the Fake planner drafts X Variants that share three Shots. */
export async function draftWithAI(editor: Page, campaign: string, message: string, variants: number) {
  await openCampaign(editor, campaign);
  await editor.getByRole("button", { name: "Buat Storyboard" }).first().click();
  const dialog = editor.getByRole("dialog");
  await dialog.getByRole("radio", { name: "Draf dengan AI" }).check();
  await dialog.getByLabel("Pesan inti").fill(message);
  await dialog.getByLabel("Jumlah Variant").fill(String(variants));
  await expectNoAxeViolations(editor);
  await dialog.getByRole("button", { name: "Buat Storyboard" }).click();
  await expect(editor.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(editor.getByText("Draf dari AI", { exact: true })).toBeVisible();
}

/** From the Campaign page to the Storyboard drafted from `message`. */
export async function openStoryboard(page: Page, campaign: string, message: string) {
  await openCampaign(page, campaign);
  await page.getByRole("link", { name: new RegExp(message) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
}

export const variantLink = (page: Page, n: number) => page.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: new RegExp(`Variant ${n}`) });
export const lockGaps = (page: Page) => page.getByRole("group", { name: "Syarat penguncian" }).or(page.getByRole("alert", { name: "Syarat penguncian" }));
export const lockButton = (page: Page) => page.getByRole("button", { name: "Kunci Storyboard Version" });

export async function openVariant(page: Page, n: number) {
  await variantLink(page, n).click();
  await expect(variantLink(page, n)).toHaveAttribute("aria-current", "page");
}

/** Changes one Shot's target seconds and, when given, its dialogue, using the keyboard only: focus the button, Enter, type, Enter submits. */
export async function editShotByKeyboard(page: Page, label: string, f: { seconds: number; dialogue?: string }) {
  await page.getByRole("button", { name: `Ubah ${label}` }).focus();
  await page.keyboard.press("Enter");
  const form = page.getByRole("dialog");
  await expect(form).toBeVisible();
  if (f.dialogue !== undefined) {
    await form.getByLabel("Dialog atau voice-over").focus();
    await page.keyboard.press("Control+A");
    await page.keyboard.type(f.dialogue);
  }
  await form.getByLabel("Durasi target (detik)").focus();
  await page.keyboard.press("Control+A");
  await page.keyboard.type(String(f.seconds));
  await page.keyboard.press("Enter"); // an Enter in a field submits the form
  await expect(page.getByRole("dialog")).toHaveCount(0);
}

export async function lock(page: Page) {
  await lockButton(page).focus();
  await page.keyboard.press("Enter");
  await expectNoAxeViolations(page); // the confirmation dialog
  await page.getByRole("dialog").getByRole("button", { name: "Kunci versi" }).click();
  await page.getByRole("tab", { name: "Shot", exact: true }).click(); // the lock notice shows on the Shot tab only; the page may already have moved to Produksi
  await expect(page.getByRole("alert").filter({ hasText: "Dikunci pada" })).toBeVisible();
}
export const openTab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true }).click();
export const production = (page: Page) => page.getByRole("region", { name: "Produksi" });
export const takeSection = (page: Page) => page.getByRole("region", { name: "Selected Take" });
export const videoSection = (page: Page) => page.getByRole("region", { name: "Video Version" });

/** The Shots of Variant 1, in the order the Editor reads them. */
export const variantOneShots = ["Shot 1, Hook", "Shot 2, Product reveal", "Shot 3, Demonstration", "Shot 4, Result detail", "Shot 5, CTA"];
export const waiting = (page: Page) => page.getByRole("region", { name: "Menunggu keputusan Anda" });
export const accountRegion = (page: Page, name: string) => page.getByRole("region", { name });

/** On a phone the decision history of an account is folded under "Riwayat". */
export async function openHistory(page: Page, name: string) {
  const history = accountRegion(page, name).getByRole("button", { name: "Riwayat" });
  if ((await history.getAttribute("aria-expanded")) === "false") await history.click();
}

export async function openApprovals(page: Page) {
  await page.goto(`/brands/${await katalogId(page)}/approvals`);
  await expect(page.getByRole("heading", { name: "Persetujuan", level: 1 })).toBeVisible();
}

/** Opens the video of this flow, with all its accounts, from the approver's queue. */
export async function openPackage(page: Page, account: string, message: string) {
  await openApprovals(page);
  await waiting(page).getByRole("listitem").filter({ hasText: message }).getByRole("link", { name: new RegExp(account.replace(".", "\\.")) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
}
/** "YYYY-MM-DDTHH:MM" of a moment on the wall clock of a zone. */
export function wallClock(at: Date, timeZone: string) {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat("en-CA", { timeZone, hourCycle: "h23", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })
      .formatToParts(at)
      .map((p) => [p.type, p.value]),
  );
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`;
}

export async function openPublication(page: Page) {
  await page.goto(`/brands/${await katalogId(page)}/publication`);
  await expect(page.getByRole("heading", { name: "Publikasi", level: 1 })).toBeVisible();
}

const schedule = (page: Page) => page.getByRole("region", { name: "Jadwal publikasi" });
export const intentRow = (page: Page, account: string, message: string) => schedule(page).getByRole("listitem").filter({ hasText: account }).filter({ hasText: message });
