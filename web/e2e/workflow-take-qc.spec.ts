import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { productionEnv as serverEnv } from "../playwright.config";

// Runs after workflow-storyboards-lock.spec.ts (files run alphabetically, one worker): Brand Katalog has its Account
// Manager, its Editor, its QC Reviewer and Variants 1 and 2 locked, whose fake Provider has finished. The three Shots they
// share each have one video Take, made from the keyframe still the QC Reviewer passed. This file works the queue and picks
// Selected Takes.
const adminEmail = "admin@agency.test";
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const reviewerEmail = "qc@katalog.test";
const viewerEmail = "viewer@katalog.test";
const password = "correct horse battery";
const message = "Serum Rose lembap 14 hari";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t26-<name>.png there. The app scrolls inside its own panel, so the window is made tall for the shot. */
async function shot(page: Page, name: string, height = 1700) {
  if (!process.env.SHOTS_DIR) return;
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t26-${name}.png`) });
  await page.setViewportSize(size);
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

async function openStoryboard(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.goto(`${page.url()}/campaigns`);
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await page.getByRole("link", { name: new RegExp(message) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
}

/** The video is the largest thing in the pane, the pinned references load beside it, and the save button is on screen when the last aspect is judged. */
async function expectReviewLayout(pane: Locator) {
  const refs = pane.getByRole("list", { name: "Referensi pembanding" });
  const portrait = refs.getByRole("img", { name: /Character versi \d+$/ });
  const sku = refs.getByRole("img", { name: /Referensi SKU versi \d+$/ });
  for (const img of [portrait, sku]) await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);
  const video = (await pane.locator("video").boundingBox())!;
  const beside = (await portrait.boundingBox())!;
  expect(video.width).toBeGreaterThan(360); // it was 208 px
  expect(beside.x).toBeGreaterThanOrEqual(video.x + video.width);
  expect(video.width * video.height).toBeGreaterThan(4 * beside.width * beside.height);
  await pane.getByRole("button", { name: "Hak pakai: gagal" }).scrollIntoViewIfNeeded();
  await expect(pane.getByRole("button", { name: "Simpan keputusan" })).toBeInViewport({ ratio: 1 });
  await expect(pane.locator("video")).toBeInViewport({ ratio: 0.5 }); // sticky beside the aspects, until the form ends
}

const openTab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true }).click();

const brandIdOf = (page: Page) => Number(page.url().match(/\/brands\/(\d+)/)![1]);

/** The Take rows of one Shot in the Editor's "Selected Take" section. */
const takeSection = (page: Page) => page.getByRole("region", { name: "Selected Take" });
const shotRows = (page: Page, role: string) =>
  takeSection(page).locator("div").filter({ has: page.getByRole("heading", { name: new RegExp(`^Shot \\d+, ${role}$`), level: 3 }) }).last().getByRole("listitem");

let passedRole = ""; // the Shot whose Take the reviewer passed
let failedRole = ""; // the Shot whose Take the reviewer failed
let takeStream = ""; // the media URL of the Take the reviewer passed

test("a person who is not a QC Reviewer has no queue link and sees an empty queue", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await expect(e.getByRole("navigation", { name: "Navigasi utama" }).getByRole("link", { name: "Antrean QC" })).toHaveCount(0);
  await e.goto("/qc");
  await expect(e.getByRole("heading", { name: "Antrean QC", level: 1 })).toBeVisible();
  await expect(e.getByText("Tidak ada Take yang menunggu")).toBeVisible();
  await expect(e.getByRole("listbox")).toHaveCount(0);
  await expectNoAxeViolations(e);
});

const queue = (page: Page) => page.getByRole("region", { name: "Perlu tindakan Anda" });
const qcItem = (page: Page) => page.getByRole("navigation", { name: "Navigasi utama" }).getByRole("listitem").filter({ has: page.getByRole("link", { name: "Antrean QC" }) });
for (const colorScheme of themes) {
  for (const screen of screens) {
    test(`the Dashboard is a work queue per role, with the QC count on Antrean QC, ${colorScheme} theme, ${screen.width} px`, async ({ browser }) => {
      // The QC Reviewer works the Takes waiting in Brand Katalog, and sees no cost.
      const r = await newPerson(browser, reviewerEmail, screen, colorScheme);
      await r.goto("/dashboard"); // a person with no Agency role lands on Brand saya
      await expect(r.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
      const item = queue(r).getByRole("link", { name: /\d+ Take menunggu QC/ });
      await expect(item).toBeVisible();
      await expect(item).toContainText("Brand Katalog");
      const waiting = Number((await item.textContent())!.match(/(\d+) Take menunggu QC/)![1]);
      expect(waiting).toBeGreaterThanOrEqual(3);
      await expect(r.getByText("Belum ada aktivitas")).toHaveCount(0);
      await expect(r.getByText("Semua beres")).toHaveCount(0);
      await expect(r.getByRole("region", { name: "Biaya" })).toHaveCount(0);
      if (screen.width >= 768) await expect(qcItem(r)).toContainText(String(waiting)); // the phone's sidebar is a closed sheet
      await expectNoAxeViolations(r);
      await expectNoHorizontalOverflow(r);
      await shot(r, `dashboard-qc-${colorScheme}-${screen.width}`, screen.height);
      await item.click();
      await expect(r).toHaveURL(/\/qc$/);
      await r.context().close();

      // The Editor has Shots without a PASS Take, no QC, and no cost.
      const e = await newPerson(browser, editorEmail, screen, colorScheme);
      await e.goto("/dashboard");
      await expect(queue(e).getByRole("link", { name: /Shot belum punya Take yang lulus/ }).first()).toBeVisible();
      await expect(queue(e).getByRole("link", { name: /Take menunggu QC/ })).toHaveCount(0);
      await expectNoAxeViolations(e);
      await expectNoHorizontalOverflow(e);
      await e.context().close();

      // A Client Viewer has nothing to do, and sees no cost.
      const v = await newPerson(browser, viewerEmail, screen, colorScheme);
      await v.goto("/dashboard");
      await expect(v.getByText("Semua beres")).toBeVisible();
      await expect(queue(v)).toHaveCount(0);
      await expect(v.getByRole("region", { name: "Biaya" })).toHaveCount(0);
      await expect(v.getByText("Belum ada aktivitas")).toHaveCount(0);
      await expectNoAxeViolations(v);
      await expectNoHorizontalOverflow(v);
      await shot(v, `dashboard-empty-${colorScheme}-${screen.width}`, screen.height);
      await v.context().close();

      // An Account Manager's queue holds one row per Campaign, at most five before "Lihat semua", and no cost tile.
      const m = await newPerson(browser, managerEmail, screen, colorScheme);
      await m.goto("/dashboard");
      const rows = queue(m).getByRole("listitem");
      await expect(rows.first()).toBeVisible();
      const titles = await rows.locator("a > span > span:first-of-type").allTextContents();
      expect(new Set(titles).size).toBe(titles.length); // repeated lock rows collapse into one row per Campaign
      const more = queue(m).getByRole("button", { name: /^Lihat semua/ });
      if (await more.count()) {
        expect(titles.length).toBe(5);
        await more.click();
        expect(await rows.count()).toBeGreaterThan(5);
      } else expect(titles.length).toBeLessThanOrEqual(5);
      await expect(m.getByRole("region", { name: "Biaya" })).toHaveCount(0);
      await expectNoAxeViolations(m);
      await expectNoHorizontalOverflow(m);
      await shot(m, `dashboard-manager-${colorScheme}-${screen.width}`, screen.height);
      await m.context().close();

      // Only the Agency Admin keeps the cost tile next to their queue.
      const a = await newPerson(browser, adminEmail, screen, colorScheme);
      await a.goto("/dashboard");
      await expect(a.getByRole("region", { name: "Biaya" })).toBeVisible();
      await expect(a.getByText("Belum ada aktivitas")).toHaveCount(0);
      await expectNoAxeViolations(a);
      await a.context().close();
    });
  }
}

test("a QC Reviewer works the queue with the keyboard: j and k, arrows, Enter, per-aspect PASS and FAIL", async ({ browser }) => {
  const p = await newPerson(browser, reviewerEmail);
  await p.getByRole("navigation", { name: "Navigasi utama" }).getByRole("link", { name: "Antrean QC" }).click();
  await expect(p.getByRole("heading", { name: "Antrean QC", level: 1 })).toBeVisible();
  const options = p.getByRole("option");
  const queued = await options.count();
  expect(queued).toBeGreaterThanOrEqual(3); // the three shared Shots of Brand Katalog
  await shot(p, "queue-full");
  await expectNoAxeViolations(p);

  // One tab stop on the list, with a visible focus ring; j, k and the arrows move the selection and the focus.
  await options.first().focus();
  await expect(options.first()).toBeFocused();
  await p.keyboard.press("j");
  await expect(options.nth(1)).toHaveAttribute("aria-selected", "true");
  await expect(options.nth(1)).toBeFocused();
  await expect(options.first()).toHaveAttribute("aria-selected", "false");
  expect(await options.nth(1).evaluate((el) => getComputedStyle(el).boxShadow)).not.toBe("none"); // the focus ring after a key press
  await p.keyboard.press("k");
  await expect(options.first()).toBeFocused();
  await p.keyboard.press("ArrowDown");
  await expect(options.nth(1)).toBeFocused();
  await p.keyboard.press("ArrowUp");
  await expect(options.first()).toBeFocused();
  await p.keyboard.press("End");
  await expect(options.nth(queued - 1)).toBeFocused();
  await p.keyboard.press("Home");
  await expect(options.first()).toBeFocused();

  // Enter moves on to the review form; nothing can be saved until every aspect is judged or one fails.
  // Review Takes of two different shared Shots: a hook or CTA belongs to one Variant, so the second Variant could not show its Selected Take.
  // A row reads "Shot 1, Hook · Take 2" over "Variant 1 · <Campaign>": the Brand is left out while the reviewer has one.
  const titles = (await options.allInnerTexts()).map((t) => t.split("\n")[0]!);
  for (const title of titles) expect(title).toMatch(/^Shot \d+, .+ · Take \d+$/);
  expect(await options.first().innerText()).toMatch(/\nVariant \d+ · /);
  const roles = titles.map((t) => /^Shot \d+, (.+) · Take \d+$/.exec(t)![1]!);
  const shared = (r: string) => !/^(hook|cta)$/i.test(r);
  const first = roles.findIndex(shared);
  const second = roles.findIndex((r, i) => i > first && shared(r) && r !== roles[first]);
  expect(second).toBeGreaterThan(first);
  passedRole = roles[first]!;
  failedRole = roles[second]!;
  for (let i = 0; i < first; i++) await p.keyboard.press("j");
  await expect(options.nth(first)).toBeFocused();
  await p.keyboard.press("Enter");
  await expect(p.getByRole("button", { name: "Identitas: lulus" })).toBeFocused();
  await expect(p.getByRole("button", { name: "Simpan keputusan" })).toBeDisabled();
  await expect(p.getByText("6 aspek belum dinilai.")).toBeVisible(); // lip-sync does not apply to a Take that is not of a Talking Shot
  await expect(p.getByRole("button", { name: "Sinkronisasi bibir: lulus" })).toHaveCount(0);
  // The footage is on the pane, and "Semua lulus" stays off, with its reason in view, until the Take has been played.
  const pane = p.getByRole("region", { name: "Tinjauan" });
  await expect(pane.locator("video")).toHaveCount(1);
  takeStream = (await pane.locator("video source").getAttribute("src"))!;
  expect(takeStream).toMatch(/\/api\/v1\/brands\/\d+\/takes\/\d+\/stream$/);
  // The player shows the Take's poster before play.
  const poster = (await pane.locator("video").getAttribute("poster"))!;
  expect(poster).toMatch(/\/api\/v1\/brands\/\d+\/takes\/\d+\/poster$/);
  const posterResponse = await p.request.get(poster);
  expect(posterResponse.status()).toBe(200);
  expect(posterResponse.headers()["content-type"]).toBe("image/jpeg");
  const allPass = p.getByRole("button", { name: "Semua lulus" });
  await expect(allPass).toBeDisabled();
  await expect(pane.getByText("Putar Take ini dulu sebelum menandai semua aspek lulus.")).toBeVisible();
  await shot(p, "review-unplayed");
  await expectNoAxeViolations(p);
  await expectReviewLayout(pane);
  await pane.locator("video").evaluate((v: HTMLVideoElement) => v.play().catch(() => undefined));
  await expect(allPass).toBeEnabled();
  await allPass.click();
  await expect(p.getByText("Hasil: Lulus.")).toBeVisible();
  await shot(p, "review-pass");
  await p.getByRole("button", { name: "Simpan keputusan" }).click();
  await expect(p.getByText("Keputusan QC tersimpan")).toBeVisible();
  await expect(options).toHaveCount(queued - 1);
  await expect(p.locator('[role="option"][tabindex="0"]')).toBeFocused(); // the list has the focus again, the next Take is one key away

  // One FAIL is enough, and it holds the Shot; it needs a reason, because the Editor regenerates on it.
  await p.keyboard.press("Home");
  for (let i = 0; i < second - 1; i++) await p.keyboard.press("j");
  await expect(options.nth(second - 1)).toContainText(failedRole);
  await p.keyboard.press("Enter");
  await p.getByRole("button", { name: "Klaim: gagal" }).click();
  await expect(p.getByText("Hasil: Gagal.")).toBeVisible();
  await p.getByRole("button", { name: "Simpan keputusan" }).click();
  const reason = p.getByLabel("Alasan gagal");
  await expect(reason).toBeFocused();
  await expect(reason).toHaveAccessibleDescription("Isi alasan agar Editor tahu apa yang perlu diperbaiki.");
  await expect(options).toHaveCount(queued - 1); // nothing was saved
  await shot(p, "review-fail");
  await expectNoAxeViolations(p);
  await reason.fill("Klaim di layar tidak ada di daftar.");
  await p.getByRole("button", { name: "Simpan keputusan" }).click();
  await expect(options).toHaveCount(queued - 2);

  // A Take of a Talking Shot (hook, CTA) is judged on lip-sync as well.
  await options.filter({ hasText: /^Shot \d+, (Hook|CTA) · / }).first().click();
  await expect(p.getByRole("button", { name: "Sinkronisasi bibir: lulus" })).toBeVisible();
  await expect(p.getByText("7 aspek belum dinilai.")).toBeVisible();
});

for (const colorScheme of themes) {
  for (const screen of screens) {
    test(`the review pane with its references, ${colorScheme} theme, ${screen.width} px`, async ({ browser }) => {
      const p = await newPerson(browser, reviewerEmail, screen, colorScheme);
      await p.goto("/qc");
      const pane = p.getByRole("region", { name: "Tinjauan", exact: true });
      await expect(pane.getByRole("list", { name: "Referensi pembanding" }).getByRole("img")).toHaveCount(2);
      await pane.getByRole("button", { name: "Klaim: lulus" }).scrollIntoViewIfNeeded();
      await expect(pane.getByRole("button", { name: "Simpan keputusan" })).toBeInViewport({ ratio: 1 });
      await expectNoAxeViolations(p);
      await expectNoHorizontalOverflow(p);
      await shot(p, `review-pane-${colorScheme}-${screen.width}`);
      await p.context().close();
    });
  }
}

test("an Editor picks a Selected Take among PASS Takes only, and uses it in another Variant on purpose", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  await openTab(e, "Take");
  await expect(takeSection(e)).toBeVisible();

  const passed = shotRows(e, passedRole).first();
  await expect(passed).toContainText("QC lulus");
  await expect(shotRows(e, failedRole).first()).toContainText("QC gagal");
  await expect(shotRows(e, failedRole).first()).toContainText("Aspek gagal: Klaim");
  await expect(shotRows(e, failedRole).first()).toContainText("Catatan QC Reviewer: Klaim di layar tidak ada di daftar.");
  await expect(shotRows(e, failedRole).first().getByRole("button", { name: /Pilih/ })).toHaveCount(0);
  // A Take nobody has reviewed cannot be picked either.
  const unreviewed = takeSection(e).getByRole("listitem").filter({ hasText: "Belum ditinjau" });
  await expect(unreviewed.first()).toBeVisible();
  await expect(unreviewed.getByRole("button", { name: /Pilih/ })).toHaveCount(0);
  // Every Take is a tile with its poster; a Take without one holds its place with a clapperboard.
  const tiles = takeSection(e).getByRole("listitem");
  expect(await tiles.count()).toBeGreaterThan(0);
  await expect(tiles.locator("xpath=self::li[.//img or .//*[local-name()='svg' and contains(@class,'lucide-clapperboard')]]")).toHaveCount(await tiles.count());
  await expect(passed.locator("img")).toHaveAttribute("src", /\/api\/v1\/brands\/\d+\/takes\/\d+\/poster$/);
  await expectNoAxeViolations(e);

  // Any Take can be played, and only one player is on the page: playing another Take moves it.
  await expect(e.locator("video")).toHaveCount(0);
  await passed.getByRole("button", { name: "Putar Take 1" }).click();
  await expect(e.locator("video")).toHaveCount(1);
  await expect(shotRows(e, passedRole).locator("video")).toHaveCount(1);
  await expect(shotRows(e, passedRole).locator("video source")).toHaveAttribute("src", /\/api\/v1\/brands\/\d+\/takes\/\d+\/stream$/);
  await expectNoAxeViolations(e);
  await unreviewed.first().getByRole("button", { name: /^Putar Take/ }).click();
  await expect(e.locator("video")).toHaveCount(1);
  await expect(passed.getByRole("button", { name: "Putar Take 1" })).toBeVisible(); // the first Take's player closed
  await takeSection(e).getByRole("button", { name: /^Tutup pemutar Take/ }).click();
  await expect(e.locator("video")).toHaveCount(0);

  // Selecting works by keyboard alone.
  await passed.getByRole("button", { name: /^Pilih Take 1/ }).focus();
  await e.keyboard.press("Enter");
  await expect(passed).toContainText("Selected Take");
  await expect(passed.getByRole("button", { name: /Pilih/ })).toHaveCount(0);
  await shot(e, "selected-take", 2600);

  // ADR-0016: the choice belongs to Variant 1's version. Variant 2 lists the same shared Shot and gets the Take only when the
  // Editor uses it there too.
  await passed.getByRole("button", { name: "Pakai juga di Variant lain (Take 1)" }).click();
  const use = e.getByRole("dialog", { name: "Pakai juga di Variant lain" });
  await expect(use.getByRole("button", { name: "Pakai", exact: true })).toBeDisabled();
  await use.getByRole("checkbox", { name: /^Variant 2, versi \d+$/ }).click();
  await expectNoAxeViolations(e);
  await use.getByRole("button", { name: "Pakai", exact: true }).click();
  await expect(use).toBeHidden();
  await expect(passed.getByRole("button", { name: /^Pakai juga di Variant lain/ })).toHaveCount(0); // no other Variant is left to use it in
  await e.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: /Variant 2/ }).click();
  await expect(e.getByRole("navigation", { name: "Variant" }).getByRole("link", { name: /Variant 2/ })).toHaveAttribute("aria-current", "page");
  await openTab(e, "Take");
  await expect(shotRows(e, passedRole).first()).toContainText("Selected Take");
});

test("two Takes of one Shot are marked with Bandingkan and play side by side", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  await openTab(e, "Take");
  // A Shot regenerated into a second Take (workflow-storyboards-regeneration.spec.ts) has two tiles.
  const shotGroup = takeSection(e)
    .locator("div")
    .filter({ has: e.getByRole("heading", { level: 3 }) })
    .filter({ has: e.getByRole("button", { name: "Bandingkan Take 2" }) })
    .last();
  const compare = shotGroup.getByRole("group", { name: /^Perbandingan Shot/ });
  await expect(compare).toHaveCount(0);
  const first = shotGroup.getByRole("button", { name: "Bandingkan Take 1" });
  await first.click();
  await expect(first).toHaveAttribute("aria-pressed", "true");
  await expect(compare).toHaveCount(0); // one Take is not a comparison
  await shotGroup.getByRole("button", { name: "Bandingkan Take 2" }).click();
  await expect(compare).toBeVisible();
  const videos = compare.locator("video");
  await expect(videos).toHaveCount(2);
  const [a, b] = [await videos.nth(0).boundingBox(), await videos.nth(1).boundingBox()];
  expect(Math.abs(a!.y - b!.y)).toBeLessThan(2); // side by side
  expect(b!.x).toBeGreaterThan(a!.x + a!.width - 2);
  await expect(compare.getByRole("button", { name: "Putar bersama" })).toBeVisible();
  await expectNoAxeViolations(e);
  await first.click();
  await expect(compare).toHaveCount(0);
  await e.context().close();
});

test("Take footage is served to Agency staff of the Brand with Range, and a Client Viewer gets none", async ({ browser }) => {
  expect(takeStream).not.toBe("");
  for (const [email, status] of [[reviewerEmail, 200], [editorEmail, 200], [viewerEmail, 403]] as const) {
    const person = await newPerson(browser, email);
    const whole = await person.request.get(takeStream);
    expect(whole.status(), email).toBe(status);
    if (status === 200) {
      expect(whole.headers()["content-type"]).toBe("video/mp4");
      const part = await person.request.get(takeStream, { headers: { Range: "bytes=0-31" } });
      expect(part.status()).toBe(206);
      expect((await part.body()).length).toBe(32);
    }
    await person.context().close();
  }
  // Without a session there is no media either.
  const anonymous = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL });
  expect((await anonymous.request.get(takeStream)).status()).toBe(401);
  await anonymous.close();
});

test("with Segregation of Duties on, a QC Reviewer cannot review a Take they created", async ({ browser }) => {
  // The Editor locked both Variants, so they created every Take. Give them the QC Reviewer role too.
  const admin = await newPerson(browser, adminEmail);
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  const brandId = brandIdOf(e);
  const { csrfToken } = (await (await admin.request.get("/api/v1/session")).json()) as { csrfToken: string };
  const granted = await admin.request.post(`/api/v1/brands/${brandId}/assignments`, {
    headers: { "X-CSRF-Token": csrfToken, Origin: serverEnv.PUBLIC_URL },
    data: { email: editorEmail, role: "qc_reviewer" },
  });
  expect(granted.status()).toBe(204);

  const mandate = async (on: boolean) => {
    const m = await newPerson(browser, managerEmail);
    await m.goto(`/brands/${brandId}/settings`);
    const sod = m.getByRole("switch", { name: "Pemeriksa tidak boleh menilai hasilnya sendiri" });
    if ((await sod.isChecked()) !== on) await sod.click();
    await m.getByRole("button", { name: "Simpan sebagai versi baru" }).click();
    await expect(m.getByText(/Versi \d+ tersimpan dan berlaku sekarang\./)).toBeVisible();
    await m.context().close();
  };

  await mandate(true);
  await e.goto("/qc");
  await expect(e.getByRole("option").first()).toBeVisible();
  await expect(e.getByText("Take ini tidak bisa Anda tinjau")).toBeVisible();
  await expect(e.getByRole("button", { name: "Simpan keputusan" })).toHaveCount(0);
  await shot(e, "segregation-of-duties");
  await expectNoAxeViolations(e);
  await mandate(false); // leave the Brand as it was found
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the QC queue and the Selected Take section are accessible and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const reviewer = await newPerson(browser, reviewerEmail, screen, theme);
      await reviewer.goto("/qc");
      await expect(reviewer.getByRole("option").first()).toBeVisible();
      await expect(reviewer.locator("video")).toHaveCount(1);
      await expectNoHorizontalOverflow(reviewer);
      await expectNoAxeViolations(reviewer);
      await shot(reviewer, `qc-${theme}-${screen.width}`);

      const editor = await newPerson(browser, editorEmail, screen, theme);
      await openStoryboard(editor);
      await openTab(editor, "Take");
      await expect(takeSection(editor)).toBeVisible();
      await takeSection(editor).getByRole("button", { name: "Putar Take 1" }).first().click();
      await expect(editor.locator("video")).toHaveCount(1);
      await expectNoHorizontalOverflow(editor);
      if (screen.width === 390) {
        // One tile per row on a phone.
        const boxes = await takeSection(editor).getByRole("listitem").evaluateAll((li) => li.map((el) => Math.round(el.getBoundingClientRect().left)));
        expect(new Set(boxes).size).toBe(1);
      }
      await expectNoAxeViolations(editor);
      await shot(editor, `variant-takes-${theme}-${screen.width}`, 2600);
    });
  }
}
