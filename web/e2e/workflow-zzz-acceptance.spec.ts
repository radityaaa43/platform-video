import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { journeyEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";
import { passKeyframes } from "./keyframes";

// The journey group, after journey.setup.ts: the acceptance gate for the Campaign to
// publication spec (#13). Brand Katalog has its people, the SKU, the locked Character "Nadia", Approved Claims and three accounts by now.
// Flow 1 is a Brand with Approval: every step is made in the browser by the person who owns it. Flow 2 is the same Brand once its mandate
// waives Approval and human QC and turns Auto Publication on. Providers, Instagram and TikTok are the development fakes; nothing is live.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const reviewerEmail = "qc@katalog.test";
const approverEmail = "approver@katalog.test";
const password = "correct horse battery";

const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

const run = Date.now().toString(36); // each run makes its own Campaigns; the database is new for every Playwright run, as the failure-state test revokes an Approved Claim for good
const flow1 = { campaign: `Peluncuran Akhir ${run}`, message: `Serum Rose lembap, alur satu ${run}` };
const flow2 = { campaign: `Peluncuran Otomatis ${run}`, message: `Serum Rose lembap, alur dua ${run}` };

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t36-<name>.png there. The app scrolls inside its own panel, so the window is made tall for the shot. */
async function shot(page: Page, name: string, height = 2400) {
  if (!process.env.SHOTS_DIR) return;
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t36-${name}.png`) });
  await page.setViewportSize(size);
}

/** The page as the person sees it: no axe violation, nothing wider than the screen, and a screenshot. */
async function inspect(page: Page, name: string) {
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
  const res = await page.request.fetch(`/api/v1${path}`, { method, data, headers: { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": token } });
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

/** Records the next Brand Mandate version: Approval and human QC required or waived, Auto Publication on or off. */
async function setMandate(manager: Page, o: { waived: boolean; autoPublication: boolean }) {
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

const openCampaigns = async (page: Page) => {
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
async function createCampaign(manager: Page, name: string) {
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
async function draftWithAI(editor: Page, campaign: string, message: string, variants: number) {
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
async function openStoryboard(page: Page, campaign: string, message: string) {
  await openCampaign(page, campaign);
  await page.getByRole("link", { name: new RegExp(message) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
}

const variantLink = (page: Page, n: number) => page.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: new RegExp(`Variant ${n}`) });
const lockGaps = (page: Page) => page.getByRole("group", { name: "Syarat penguncian" }).or(page.getByRole("alert", { name: "Syarat penguncian" }));
const lockButton = (page: Page) => page.getByRole("button", { name: "Kunci Storyboard Version" });

async function openVariant(page: Page, n: number) {
  await variantLink(page, n).click();
  await expect(variantLink(page, n)).toHaveAttribute("aria-current", "page");
}

/** Changes one Shot's target seconds and, when given, its dialogue, using the keyboard only: focus the button, Enter, type, Enter submits. */
async function editShotByKeyboard(page: Page, label: string, f: { seconds: number; dialogue?: string }) {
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

async function lock(page: Page) {
  await lockButton(page).focus();
  await page.keyboard.press("Enter");
  await expectNoAxeViolations(page); // the confirmation dialog
  await page.getByRole("dialog").getByRole("button", { name: "Kunci versi" }).click();
  await page.getByRole("tab", { name: "Shot", exact: true }).click(); // the lock notice shows on the Shot tab only; the page may already have moved to Produksi
  await expect(page.getByRole("alert").filter({ hasText: "Dikunci pada" })).toBeVisible();
}

test("flow 1: the Account Manager creates a Campaign and the Editor drafts X = 2 Variants with AI", async ({ browser }) => {
  test.setTimeout(120_000);
  const manager = await newPerson(browser, managerEmail);
  await setMandate(manager, { waived: false, autoPublication: false });
  await createCampaign(manager, flow1.campaign);
  await inspect(manager, "f1-campaigns");

  const editor = await newPerson(browser, editorEmail);
  await draftWithAI(editor, flow1.campaign, flow1.message, 2);
  await expect(variantLink(editor, 1)).toBeVisible();
  await expect(variantLink(editor, 2)).toBeVisible();
  await inspect(editor, "f1-draft");
});

test("flow 1: the lock gate names what is missing in Indonesian, then the Editor fixes it by keyboard and locks both Variants", async ({ browser }) => {
  test.setTimeout(120_000);
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e, flow1.campaign, flow1.message);

  // The AI draft already meets the 30 second target, so nothing is missing until a Shot is changed.
  await expect(lockGaps(e)).toContainText("7 dari 7 selesai");
  await editShotByKeyboard(e, "Shot 3, Demonstration", { seconds: 18 });
  await expect(lockGaps(e).getByText("Total durasi 40 detik belum sama dengan target 30 detik.")).toBeVisible();
  await expect(lockGaps(e)).toContainText("6 dari 7 selesai");
  await expect(lockButton(e)).toHaveAccessibleDescription(/Selesaikan 1 syarat penguncian di atas/);
  await expectNoAxeViolations(e);

  // Variant 2 may not reuse Variant 1's Hook. The shared Demonstration Shot, shortened once, fixes both Variants' total.
  await editShotByKeyboard(e, "Shot 3, Demonstration", { seconds: 8 });
  await expect(e.getByText("Total 30 dari target 30 detik")).toBeVisible();
  await expect(lockGaps(e)).toContainText("7 dari 7 selesai");
  await openVariant(e, 2);
  await editShotByKeyboard(e, "Shot 1, Hook", { seconds: 5, dialogue: `Hook 1: ${flow1.message}` });
  await expect(lockGaps(e).getByText("Hook sama dengan Hook Variant 1. Tulis Hook yang berbeda.")).toBeVisible();
  await lockButton(e).click();
  await expect(e.getByRole("alert", { name: "Syarat penguncian" })).toBeVisible();
  await expectNoAxeViolations(e);
  await shot(e, "f1-lock-gate-1440");
  await editShotByKeyboard(e, "Shot 1, Hook", { seconds: 5, dialogue: `Hook 2: ${flow1.message}` });
  await expect(lockGaps(e)).toContainText("7 dari 7 selesai");

  await lock(e);
  await openVariant(e, 1);
  await lock(e);
  await e.getByRole("tab", { name: "Produksi", exact: true }).click();
  await expect(e.getByRole("region", { name: "Produksi" })).toBeVisible();
  await inspect(e, "f1-locked");
});

const openTab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true }).click();
const production = (page: Page) => page.getByRole("region", { name: "Produksi" });
const takeSection = (page: Page) => page.getByRole("region", { name: "Selected Take" });
const videoSection = (page: Page) => page.getByRole("region", { name: "Video Version" });

/** The Shots of Variant 1, in the order the Editor reads them. */
const variantOneShots = ["Shot 1, Hook", "Shot 2, Product reveal", "Shot 3, Demonstration", "Shot 4, Result detail", "Shot 5, CTA"];

test("flow 1: fake production completes, then the QC Reviewer passes a keyframe and a Take of every Shot of Variant 1, the first by keyboard", async ({ browser }) => {
  test.setTimeout(240_000);
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e, flow1.campaign, flow1.message);
  await openTab(e, "Produksi");
  await expect(production(e).getByText(/^(\d+) dari \1 proses pembuatan selesai$/)).toBeVisible({ timeout: 120_000 });
  await expectNoAxeViolations(e);

  const r = await newPerson(browser, reviewerEmail);
  await r.getByRole("navigation", { name: "Navigasi utama" }).getByRole("link", { name: "Antrean QC" }).click();
  await expect(r.getByRole("heading", { name: "Antrean QC", level: 1 })).toBeVisible();
  // A row reads "Shot 1, Hook · Take 1" over "Variant 1 · <Campaign>"; the queue holds every Brand Katalog Take, so pick this Campaign's.
  const rowPattern = (shotLabel: string, what = "Take") => new RegExp(`^${shotLabel} · ${what} 1[\\s\\S]*Variant ${/Hook|CTA/.test(shotLabel) ? 1 : "\\d"} · ${flow1.campaign}`);
  const take = (shotLabel: string) => r.getByRole("option").filter({ hasText: rowPattern(shotLabel) });
  const pane = r.getByRole("region", { name: "Tinjauan", exact: true });
  // Only a keyframe still that passed is animated: the reviewer passes the first still of each Shot, then its clip arrives.
  for (const label of variantOneShots) {
    const still = r.getByRole("option").filter({ hasText: rowPattern(label, "Gambar awal Shot") });
    await still.first().click();
    await expect(pane.getByRole("img", { name: /· Gambar awal Shot 1$/ })).toBeVisible();
    await pane.getByRole("button", { name: "Semua lulus" }).click();
    await pane.getByRole("button", { name: "Simpan keputusan" }).click();
    await expect(still).toHaveCount(0);
  }
  // The other 9 of the 14 stills (7 Shots: 3 shared, a Hook and a CTA per Variant) pass too, so Variant 2 is produced as well.
  await passKeyframes(r, 9);
  await expect(async () => {
    await r.reload();
    for (const label of variantOneShots) await expect(take(label).first()).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 120_000, intervals: [2000] });
  for (const [i, label] of variantOneShots.entries()) {
    const row = take(label).first();
    await expect(row).toBeVisible();
    if (i === 0) {
      // The whole review without a pointer: j moves down the list to the row, Enter opens the form and puts the focus on its first aspect.
      const options = r.getByRole("option");
      const index = (await options.allInnerTexts()).findIndex((t) => rowPattern(label).test(t));
      await options.first().focus();
      for (let n = 0; n < index; n++) await r.keyboard.press("j");
      await expect(row).toBeFocused();
      await r.keyboard.press("Enter");
      await expect(pane.getByRole("button", { name: "Identitas: lulus" })).toBeFocused();
    } else await row.click();
    await expect(pane.locator("video")).toHaveCount(1);
    await pane.locator("video").evaluate((v: HTMLVideoElement) => v.play().catch(() => undefined)); // "Semua lulus" waits for the Take to be played
    await expectNoAxeViolations(r);
    if (i === 0) await shot(r, "f1-take-qc-1440");
    await pane.getByRole("button", { name: "Semua lulus" }).click();
    await expect(pane.getByText("Hasil: Lulus.")).toBeVisible();
    await pane.getByRole("button", { name: "Simpan keputusan" }).click();
    await expect(r.getByText("Keputusan QC tersimpan").first()).toBeVisible();
    await expect(take(label)).toHaveCount(0); // a reviewed Take leaves the queue
  }
});

test("flow 1: the Editor picks the Selected Takes and the Video Version assembles by itself", async ({ browser }) => {
  test.setTimeout(240_000);
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e, flow1.campaign, flow1.message);
  await openVariant(e, 1);
  await openTab(e, "Take");
  const picks = takeSection(e).getByRole("button", { name: /^Pilih Take \d+ sebagai Selected Take$/ });
  await expect(picks).toHaveCount(variantOneShots.length); // only PASS Takes can be picked: one per Shot
  await expectNoAxeViolations(e);
  for (let left = variantOneShots.length; left > 0; left--) {
    await picks.first().click();
    await expect(picks).toHaveCount(left - 1);
  }
  await openTab(e, "Video");
  const player = videoSection(e).locator("video");
  await expect(player).toBeVisible({ timeout: 120_000 });
  await expect(videoSection(e).getByText("Versi 1, terbaru")).toBeVisible();
  await inspect(e, "f1-video-version");
});

test("flow 1: the QC Reviewer passes Final Video QC and the Editor submits the packages of the connected Instagram and the TikTok account", async ({ browser }) => {
  test.setTimeout(120_000);
  const r = await newPerson(browser, reviewerEmail);
  await r.goto("/qc");
  const row = r.getByRole("listbox", { name: "Antrean Final Video QC" }).getByRole("option").filter({ hasText: flow1.campaign });
  await expect(row).toHaveCount(1);
  await row.click();
  const review = r.getByRole("region", { name: "Tinjauan Final Video QC" });
  await expect(review.locator("video")).toBeVisible();
  await expectNoAxeViolations(r);
  await review.locator("video").evaluate((v: HTMLVideoElement) => v.play().catch(() => undefined)); // "Semua lulus" waits for the video to be played
  await review.getByRole("button", { name: "Semua lulus" }).click();
  await expect(review.getByText("Hasil: Lulus.")).toBeVisible();
  await review.getByRole("button", { name: "Simpan keputusan" }).click();
  await expect(row).toHaveCount(0);

  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e, flow1.campaign, flow1.message);
  await openVariant(e, 1);
  await openTab(e, "Paket posting");
  const ig = e.getByRole("region", { name: "Instagram @brand.instagram" });
  const tt = e.getByRole("region", { name: "TikTok @lumbung.oat" });
  await expect(ig.getByText("Draf, versi 1")).toBeVisible();
  await expect(tt.getByText("Draf, versi 1")).toBeVisible();
  await expect(ig.getByLabel("Caption", { exact: true })).toHaveValue(new RegExp(flow1.message));
  await expectNoAxeViolations(e);
  for (const pack of [ig, tt]) {
    await pack.getByRole("button", { name: "Ajukan" }).focus();
    await e.keyboard.press("Enter");
    await expect(pack.getByText("Menunggu persetujuan, versi 1")).toBeVisible();
  }
  await inspect(e, "f1-packages");
});

const waiting = (page: Page) => page.getByRole("region", { name: "Menunggu keputusan Anda" });
const accountRegion = (page: Page, name: string) => page.getByRole("region", { name });

/** On a phone the decision history of an account is folded under "Riwayat". */
async function openHistory(page: Page, name: string) {
  const history = accountRegion(page, name).getByRole("button", { name: "Riwayat" });
  if ((await history.getAttribute("aria-expanded")) === "false") await history.click();
}

async function openApprovals(page: Page) {
  await page.goto(`/brands/${await katalogId(page)}/approvals`);
  await expect(page.getByRole("heading", { name: "Persetujuan", level: 1 })).toBeVisible();
}

/** Opens the video of this flow, with all its accounts, from the approver's queue. */
async function openPackage(page: Page, account: string, message: string) {
  await openApprovals(page);
  await waiting(page).getByRole("listitem").filter({ hasText: message }).getByRole("link", { name: new RegExp(account.replace(".", "\\.")) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
}

test("flow 1: on a phone the Brand Approver is refused a revision without a comment, requests one by keyboard, and the Editor answers with version 2", async ({ browser }) => {
  test.setTimeout(120_000);
  const p = await newPerson(browser, approverEmail, screens[1]);
  await openApprovals(p);
  await expect(waiting(p).getByRole("listitem").filter({ hasText: flow1.message })).toHaveCount(1); // one video for two submitted accounts
  await inspect(p, "f1-approvals");

  await openPackage(p, "TikTok @lumbung.oat", flow1.message);
  await expect(p.getByLabel(`Video ${flow1.message}`)).toBeVisible();
  await expect(accountRegion(p, "TikTok @lumbung.oat")).toContainText(flow1.message); // its caption
  await expect(p.locator("body")).not.toContainText(/Biaya|Cost|US\$/); // an approver never sees cost
  await inspect(p, "f1-approval");

  // Keyboard only: leave Instagram out, focus the button and press Enter; the empty comment is refused with its reason.
  await p.getByRole("checkbox", { name: "Ikutkan Instagram @brand.instagram" }).press("Space");
  await p.getByRole("button", { name: "Minta revisi" }).focus();
  await p.keyboard.press("Enter");
  const comment = p.getByLabel("Komentar");
  await expect(comment).toHaveAccessibleDescription(/Isi komentar agar Editor tahu apa yang perlu diperbaiki\./);
  await expect(comment).toHaveAttribute("aria-invalid", "true");
  await expectNoAxeViolations(p);
  await shot(p, "f1-approval-error-390");
  await comment.focus();
  await p.keyboard.type("Perjelas ajakan beli di akhir caption.");
  await p.keyboard.press("Tab"); // from the comment to the button that sends it
  await expect(p.getByRole("button", { name: "Minta revisi" })).toBeFocused();
  await p.keyboard.press("Enter");
  await expect(p.getByText("Permintaan revisi untuk TikTok @lumbung.oat tercatat.")).toBeVisible();
  await openHistory(p, "TikTok @lumbung.oat");
  await expect(accountRegion(p, "TikTok @lumbung.oat")).toContainText("Meminta revisi");
  await inspect(p, "f1-approval-revision");

  // A Revision Request blocks the package: the Editor reads the comment, makes version 2 and submits it again.
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e, flow1.campaign, flow1.message);
  await openVariant(e, 1);
  await openTab(e, "Paket posting");
  const tt = e.getByRole("region", { name: "TikTok @lumbung.oat" });
  await expect(tt.getByText("Perlu revisi")).toBeVisible();
  await expect(tt.getByText(/Perjelas ajakan beli/)).toBeVisible();
  await tt.getByRole("button", { name: "Buat versi baru" }).click();
  await tt.getByLabel("Caption", { exact: true }).fill(`${flow1.message}. Beli sekarang di toko resmi.`);
  await tt.getByRole("button", { name: "Simpan versi baru" }).click();
  await expect(tt.getByText("Draf, versi 2")).toBeVisible();
  await tt.getByRole("button", { name: "Ajukan" }).click();
  await expect(tt.getByText("Menunggu persetujuan, versi 2")).toBeVisible();
});

/** "YYYY-MM-DDTHH:MM" of a moment on the wall clock of a zone. */
function wallClock(at: Date, timeZone: string) {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat("en-CA", { timeZone, hourCycle: "h23", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })
      .formatToParts(at)
      .map((p) => [p.type, p.value]),
  );
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`;
}

async function openPublication(page: Page) {
  await page.goto(`/brands/${await katalogId(page)}/publication`);
  await expect(page.getByRole("heading", { name: "Publikasi", level: 1 })).toBeVisible();
}

const schedule = (page: Page) => page.getByRole("region", { name: "Jadwal publikasi" });
const intentRow = (page: Page, account: string, message: string) => schedule(page).getByRole("listitem").filter({ hasText: account }).filter({ hasText: message });

test("flow 1: the Brand Approver approves both packages in one action on a phone; the Publisher schedules Instagram and TikTok is upload-ready", async ({ browser }) => {
  test.setTimeout(300_000);
  const p = await newPerson(browser, approverEmail, screens[1]);
  await openApprovals(p);
  await expect(waiting(p).getByRole("listitem").filter({ hasText: flow1.message })).toHaveCount(1);
  await openPackage(p, "Instagram @brand.instagram", flow1.message);
  await p.getByRole("button", { name: "Setujui 2 akun" }).focus(); // the Instagram package and TikTok version 2
  await p.keyboard.press("Enter");
  await p.getByRole("dialog").getByRole("button", { name: "Setujui paket posting" }).press("Enter");
  await expect(p.getByText("Persetujuan Anda untuk Instagram @brand.instagram dan TikTok @lumbung.oat tercatat.")).toBeVisible();
  for (const name of ["Instagram @brand.instagram", "TikTok @lumbung.oat"]) {
    await openHistory(p, name);
    await expect(accountRegion(p, name)).toContainText("Menyetujui");
  }
  await inspect(p, "f1-approved");

  // The Publisher (here the Account Manager) schedules the Instagram package far ahead and the TikTok package a minute or two ahead.
  const m = await newPerson(browser, managerEmail);
  await openPublication(m);
  for (const [account, at] of [
    [/brand\.instagram/, new Date(Date.now() + 365 * 24 * 3600 * 1000)],
    [/lumbung\.oat/, new Date(Date.now() + 100_000)],
  ] as const) {
    await m.getByRole("button", { name: "Jadwalkan", exact: true }).click();
    const dialog = m.getByRole("dialog", { name: "Jadwalkan publikasi" });
    await expectNoAxeViolations(m);
    await dialog.getByRole("combobox", { name: "Paket posting" }).click();
    await m.getByRole("option", { name: new RegExp(`${account.source}.*${flow1.message}`) }).click();
    await dialog.getByLabel("Tanggal dan jam").fill(wallClock(at, "Asia/Jakarta"));
    await dialog.getByRole("button", { name: "Jadwalkan" }).click();
    await expect(dialog).toHaveCount(0);
  }
  await expect(intentRow(m, "Instagram @brand.instagram", flow1.message).getByText("Terjadwal")).toBeVisible();
  await inspect(m, "f1-scheduled");
  await expect(async () => {
    await m.reload();
    await expect(intentRow(m, "TikTok @lumbung.oat", flow1.message).getByText("Siap diunggah manual", { exact: true })).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 200_000, intervals: [5000] });
  await expect(intentRow(m, "Instagram @brand.instagram", flow1.message).getByText("Terjadwal")).toBeVisible();
  await expect(intentRow(m, "TikTok @lumbung.oat", flow1.message).getByRole("link", { name: /Unduh paket/ })).toBeVisible();
  await inspect(m, "f1-publisher");
});

test("flow 1: a Shot at its Generation Limit stops with an Indonesian message and tells the Editor", async ({ browser }) => {
  test.setTimeout(120_000);
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e, flow1.campaign, flow1.message);
  await openVariant(e, 2);
  await openTab(e, "Produksi");
  // A Talking Shot is made twice by default: Variant 2's Hook has used both attempts, so one more request meets the limit.
  const hook = production(e).locator("[id^=shot-]").filter({ has: e.getByRole("heading", { name: "Shot 1, Hook", level: 3 }) });
  await expect(hook.getByText("Percobaan 2 dari 2")).toBeVisible();
  await hook.getByRole("button", { name: "Buat ulang Shot 1, Hook" }).click();
  // A talking Shot's Regenerate offers the SOP's setting first: Expressive by default, or the calmer Stable.
  const dialog = e.getByRole("dialog");
  await expect(dialog.getByRole("radio", { name: "Ekspresif" })).toBeChecked();
  await dialog.getByRole("radio", { name: "Stabil, gerak lebih tenang" }).click();
  await dialog.getByRole("button", { name: "Buat ulang", exact: true }).click();
  await expect(e.getByRole("dialog")).toHaveCount(0);
  await expect(hook.getByText("Menunggu perpanjangan batas")).toBeVisible();
  await expect(hook.getByText(/Batas generasi tercapai/)).toBeVisible();
  await expect(hook.getByRole("button", { name: "Buat ulang Shot 1, Hook" })).toHaveCount(0);
  await expect(e.getByRole("button", { name: /^Notifikasi, \d+ belum dibaca$/ })).toBeVisible();
  await inspect(e, "f1-generation-limit");
});

test("flow 2: on a waived Brand with Auto Publication nobody reviews, approves or schedules; the packages reach sent and upload-ready", async ({ browser }) => {
  test.setTimeout(420_000);
  const manager = await newPerson(browser, managerEmail);
  await setMandate(manager, { waived: true, autoPublication: true });
  await createCampaign(manager, flow2.campaign);

  // The Editor drafts one Variant with AI, which already meets the 30 second target, and locks. That is the last
  // time a person touches production: Automated QC passes the Takes, selects them and passes the Video Version.
  const e = await newPerson(browser, editorEmail);
  await draftWithAI(e, flow2.campaign, flow2.message, 1);
  await expect(lockGaps(e)).toContainText("7 dari 7 selesai");
  await lock(e);
  await inspect(e, "f2-locked");
  // The page keeps polling through production, assembly and Automated QC, so the Editor never reloads to see the Video Version.
  await openTab(e, "Video");
  await expect(videoSection(e).locator("video")).toBeVisible({ timeout: 240_000 });
  await expect(videoSection(e).getByText("Versi 1, terbaru")).toBeVisible();
  await expect(videoSection(e)).toContainText("Automated QC", { timeout: 30_000 });
  await inspect(e, "f2-video-version");

  // Nobody presses "Ajukan": with Approval waived and Auto Publication on, the platform submits each package once its caption is drafted.
  await openTab(e, "Paket posting");
  const ig = e.getByRole("region", { name: "Instagram @brand.instagram" });
  const tt = e.getByRole("region", { name: "TikTok @lumbung.oat" });
  await expect(e.getByRole("status").filter({ hasText: "Terbitkan otomatis aktif" })).toBeVisible();
  await expect(e.getByRole("status").filter({ hasText: "Paket posting diajukan otomatis" })).toBeVisible();
  await expect(async () => {
    await e.reload();
    await openTab(e, "Paket posting");
    for (const pack of [ig, tt]) await expect(pack.getByText(/^(Disetujui|Terjadwal|Siap diunggah manual|Sedang dikirim|Tayang), versi 1$/)).toBeVisible({ timeout: 3000 }); // no Approval to wait for: it moves on by itself
  }).toPass({ timeout: 60_000, intervals: [2000] });
  await expect(e.getByRole("button", { name: "Ajukan" })).toHaveCount(0);
  await inspect(e, "f2-packages");

  // The publish worker sends Instagram through its fake channel and leaves TikTok for manual upload, all without a Publisher.
  await openPublication(manager);
  await expect(async () => {
    await manager.reload();
    await expect(intentRow(manager, "Instagram @brand.instagram", flow2.message).getByText("Tayang", { exact: true })).toBeVisible({ timeout: 3000 });
    await expect(intentRow(manager, "TikTok @lumbung.oat", flow2.message).getByText("Siap diunggah manual", { exact: true })).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 120_000, intervals: [3000] });
  await expect(intentRow(manager, "Instagram @brand.instagram", flow2.message)).toContainText("Dijadwalkan lewat Terbitkan otomatis, tanpa Publisher.");
  await inspect(manager, "f2-publication");

  // Nobody else had anything to do for this Campaign.
  const reviewer = await newPerson(browser, reviewerEmail);
  await reviewer.goto("/qc");
  await expect(reviewer.getByRole("heading", { name: "Antrean QC", level: 1 })).toBeVisible();
  await expect(reviewer.getByText(flow2.campaign)).toHaveCount(0);
  const approver = await newPerson(browser, approverEmail);
  await openApprovals(approver);
  await expect(waiting(approver).getByText(flow2.message)).toHaveCount(0);
});

test("the pages of both flows are accessible and fit a 390 px phone", async ({ browser }) => {
  test.setTimeout(180_000);
  const phone = screens[1];
  const e = await newPerson(browser, editorEmail, phone);
  await openStoryboard(e, flow1.campaign, flow1.message);
  await inspect(e, "f1-storyboard");
  for (const tab of ["Produksi", "Take", "Video", "Paket posting"]) {
    await openTab(e, tab);
    await inspect(e, `f1-${tab.toLowerCase()}`);
  }
  await openStoryboard(e, flow2.campaign, flow2.message);
  await openTab(e, "Paket posting");
  await expect(e.getByRole("status").filter({ hasText: "Terbitkan otomatis aktif" })).toBeVisible();
  await inspect(e, "f2-packages");

  const m = await newPerson(browser, managerEmail, phone);
  await openCampaigns(m);
  await expect(m.getByRole("link", { name: new RegExp(flow1.campaign) })).toBeVisible();
  await inspect(m, "campaigns");
  await openPublication(m);
  await expect(intentRow(m, "TikTok @lumbung.oat", flow2.message)).toBeVisible();
  await inspect(m, "publication");

  const r = await newPerson(browser, reviewerEmail, phone);
  await r.goto("/qc");
  await expect(r.getByRole("heading", { name: "Antrean QC", level: 1 })).toBeVisible();
  await inspect(r, "qc");
});

test("failure state: revoking the Approved Claim holds the upload-ready packages and opens a Takedown Task for the post already sent", async ({ browser }) => {
  test.setTimeout(120_000);
  const m = await newPerson(browser, managerEmail);
  await m.goto(`/brands/${await katalogId(m)}/claims`);
  await expect(m.getByRole("heading", { name: "Klaim yang disetujui", level: 1 })).toBeVisible();
  await m.getByRole("button", { name: "Cabut klaim Kulit terasa lembap 24 jam" }).click();
  await m.getByRole("dialog").getByRole("button", { name: "Cabut klaim", exact: true }).click();
  await expect(m.getByRole("dialog")).toBeHidden();

  await openPublication(m);
  for (const message of [flow1.message, flow2.message]) {
    const row = intentRow(m, "TikTok @lumbung.oat", message);
    await expect(row).toContainText("Posting ditahan: Klaim yang disetujui dicabut atau kedaluwarsa.");
    await expect(row.getByText("Posting ditahan", { exact: true })).toBeVisible();
    await expect(row.getByRole("link", { name: /Unduh paket/ })).toHaveCount(0); // a held package is not offered for upload
  }
  // Instagram was already sent for the waived Brand: nothing is deleted, a person takes the post down.
  await expect(intentRow(m, "Instagram @brand.instagram", flow2.message)).toContainText("Posting harus diturunkan");
  await inspect(m, "f1-hold");
  await m.setViewportSize(screens[1]);
  await inspect(m, "f1-hold");
});
