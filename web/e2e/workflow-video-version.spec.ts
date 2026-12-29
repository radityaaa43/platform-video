import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { videoEnv as serverEnv } from "../playwright.config";

// Runs after video.setup.ts (files run alphabetically, one worker): Brand Katalog has Variants 1 and 2 locked and
// produced. This file has the QC Reviewer pass every Take of Variant 1 (asking for a new one where a Shot has none that
// passed), lets the Editor pick the Selected Takes, and watches the Video Version assemble by itself.
const editorEmail = "editor@katalog.test";
const reviewerEmail = "qc@katalog.test";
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

/** When SHOTS_DIR is set, saves a screenshot named t27-<name>.png there. The app scrolls inside its own panel, so the window is made tall for the shot. */
async function shot(page: Page, name: string, height = 2400) {
  if (!process.env.SHOTS_DIR) return;
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t27-${name}.png`) });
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

type Take = { id: number; shotId: number; kind: string; qc?: "PASS" | "FAIL"; selected: boolean };
type Version = { shots: { id: number; position: number; audioMode: string }[]; production: { takes: Take[]; pending: boolean }; video?: { versions: { id: number; version: number }[]; assembling: boolean } };

/** The API as a signed-in person calls it: the page's own session and CSRF token. */
async function apiOf(page: Page) {
  const { csrfToken } = (await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string };
  const send = (method: string, url: string, data?: unknown) =>
    page.request.fetch(url, { method, headers: { "X-CSRF-Token": csrfToken, Origin: serverEnv.PUBLIC_URL }, data });
  return { send, get: async <T,>(url: string) => (await (await page.request.get(url)).json()) as T };
}

const openTab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true }).click();

const section = (page: Page) => page.getByRole("region", { name: "Video Version" });
const takeSection = (page: Page) => page.getByRole("region", { name: "Selected Take" });
const shotGroup = (page: Page, position: number) =>
  takeSection(page).locator("div").filter({ has: page.getByRole("heading", { name: new RegExp(`^Shot ${position}, `), level: 3 }) }).last();

let versionPath = ""; // /api/v1/brands/<b>/storyboard-versions/<v>
let brandPath = "";

test("the QC Reviewer passes every Take of Variant 1 and the Editor picks all but the last Selected Take: nothing is assembled yet", async ({ browser }) => {
  test.setTimeout(240_000);
  const editor = await newPerson(browser, editorEmail);
  await openStoryboard(editor);
  const [, brandId, campaignId, adId] = editor.url().match(/\/brands\/(\d+)\/campaigns\/(\d+)\/storyboards\/(\d+)/)!.map(Number) as [number, number, number, number];
  brandPath = `/api/v1/brands/${brandId}`;
  const ed = await apiOf(editor);
  const ad = await ed.get<{ ad: { variants: { storyboardVersionId: number }[] } }>(`${brandPath}/campaigns/${campaignId}/ads/${adId}`);
  versionPath = `${brandPath}/storyboard-versions/${ad.ad.variants[0]!.storyboardVersionId}`;
  const version = () => ed.get<Version>(versionPath);
  const videoTakes = async (shotId: number) => (await version()).production.takes.filter((t) => t.shotId === shotId && t.kind === "video");
  await expect.poll(async () => (await version()).production.pending, { timeout: 60_000 }).toBe(false);

  const reviewer = await apiOf(await newPerson(browser, reviewerEmail));
  const { shots } = await version();
  for (const sh of shots) {
    const aspects = Object.fromEntries(["identity", "anatomy", "contact", "sku_colour_logo", "claims", "rights", ...(sh.audioMode === "talking" ? ["lip_sync"] : [])].map((a) => [a, "PASS"]));
    for (let tries = 0; tries < 3; tries++) {
      for (const t of (await videoTakes(sh.id)).filter((t) => !t.qc)) {
        expect((await reviewer.send("POST", `${brandPath}/takes/${t.id}/review`, { aspects, notes: "" })).status()).toBe(201);
      }
      const takes = await videoTakes(sh.id);
      if (takes.some((t) => t.qc === "PASS")) break;
      // Every Take of this Shot failed in an earlier test: ask for a new one, and extend the Generation Limit if it stopped.
      const asked = (await (await ed.send("POST", `${versionPath}/shots/${sh.id}/regenerations`)).json()) as { outcome: string; step: string };
      if (asked.outcome === "awaiting_limit_extension") expect((await ed.send("POST", `${brandPath}/shots/${sh.id}/limit-extensions`, { step: asked.step, attempts: 1 })).status()).toBe(200);
      await expect.poll(async () => (await videoTakes(sh.id)).length, { timeout: 60_000 }).toBeGreaterThan(takes.length);
    }
  }

  // Pick the first PASS Take of every Shot but the last, whose pick the next test makes in the browser.
  const last = shots.at(-1)!;
  for (const sh of shots.slice(0, -1)) {
    const pass = (await videoTakes(sh.id)).find((t) => t.qc === "PASS")!;
    expect((await ed.send("PUT", `${brandPath}/shots/${sh.id}/selected-take`, { takeId: pass.id, storyboardVersionIds: [ad.ad.variants[0]!.storyboardVersionId] })).status()).toBe(200);
  }
  await expect.poll(async () => (await videoTakes(last.id)).filter((t) => t.qc === "PASS").length).toBeGreaterThan(0);
  expect((await videoTakes(last.id)).some((t) => t.selected)).toBe(false);
  await new Promise((r) => setTimeout(r, 1500)); // an assembly would have started by now
  const v = await version();
  expect(v.video?.versions).toEqual([]);
  expect(v.video?.assembling).toBe(false);
});

test("the last Selected Take starts the assembly by itself; the Video Version plays in the Studio and downloads", async ({ browser }) => {
  test.setTimeout(180_000);
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  await openTab(e, "Video");
  await expect(section(e).getByText("Belum ada Video Version.")).toBeVisible();
  await expectNoAxeViolations(e);

  const { shots } = await (await apiOf(e)).get<Version>(versionPath);
  await openTab(e, "Take");
  const lastGroup = shotGroup(e, shots.at(-1)!.position);
  await lastGroup.getByRole("button", { name: /^Pilih Take/ }).first().click();
  await expect(lastGroup.getByText("Selected Take")).toBeVisible();
  await openTab(e, "Video");

  // No other action: the page shows the assembly under way, then the finished video.
  const player = section(e).locator("video");
  await expect(player).toBeVisible({ timeout: 120_000 });
  await expect(section(e).getByText("Versi 1, terbaru")).toBeVisible();
  await expect(player.locator("source")).toHaveAttribute("src", /\/video-versions\/\d+\/stream$/);
  await expect(player).toHaveAttribute("poster", /\/video-versions\/\d+\/poster$/);
  await expect(player.locator("track")).toHaveAttribute("src", /\/video-versions\/\d+\/subtitles$/);
  await section(e).getByRole("button", { name: "Detail teknis" }).click(); // format, size and checksum sit behind it
  await expect(section(e).getByText("1080×1920, 30 fps, MP4 H.264")).toBeVisible();
  await expect(section(e).getByRole("listitem")).toHaveCount(shots.length);
  await expect(section(e).getByText(/target 6/).first()).toBeVisible();
  await expectNoAxeViolations(e);
  await expectNoHorizontalOverflow(e);
  await shot(e, "video-version");

  // The stream answers Range requests, and the download is an attachment holding an MP4.
  const stream = await player.locator("source").getAttribute("src");
  const ranged = await e.request.get(stream!, { headers: { Range: "bytes=0-31" } });
  expect(ranged.status()).toBe(206);
  expect((await ranged.body()).subarray(4, 8).toString()).toBe("ftyp");
  const [download] = await Promise.all([e.waitForEvent("download"), section(e).getByRole("link", { name: "Unduh MP4" }).click()]);
  expect(download.suggestedFilename()).toMatch(/^video-version-\d+\.mp4$/);
  for (const kind of ["SRT", "WebVTT"]) {
    const [subtitles] = await Promise.all([e.waitForEvent("download"), section(e).getByRole("link", { name: `Unduh ${kind}` }).click()]);
    expect(subtitles.suggestedFilename()).toMatch(kind === "SRT" ? /^video-version-\d+\.srt$/ : /^video-version-\d+\.vtt$/);
  }
});

test("choosing another Selected Take makes version 2 and keeps version 1 playable", async ({ browser }) => {
  test.setTimeout(180_000);
  const e = await newPerson(browser, editorEmail);
  // The pick's answer comes late, so it lands while the Editor presses the Video tab: it must not take the focus (and scroll the panel) away.
  await e.route(/\/shots\/\d+\/selected-take$/, async (route) => {
    const res = await route.fetch();
    await new Promise((r) => setTimeout(r, 1500));
    await route.fulfill({ response: res });
  });
  await openStoryboard(e);
  await expect(section(e).locator("video")).toBeVisible();
  await openTab(e, "Take");
  const other = takeSection(e).getByRole("button", { name: /^Pilih Take/ }).first(); // a PASS Take that is not selected
  await expect(other).toBeVisible();
  const tile = await other.evaluateHandle((el) => el.closest("li")!);
  await other.click();
  const videoTab = e.getByRole("tab", { name: "Video", exact: true });
  await videoTab.scrollIntoViewIfNeeded();
  const box = (await videoTab.boundingBox())!;
  await e.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await e.mouse.down();
  await expect.poll(() => tile.evaluate((li) => li.textContent)).toContain("Selected Take"); // the answer has landed
  await e.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))); // and the page has run its effects
  await e.mouse.up();
  await expect(videoTab).toHaveAttribute("aria-selected", "true");

  const versions = section(e).getByRole("group", { name: "Versi video" });
  await expect(versions.getByRole("button", { name: "Versi 2" })).toBeVisible({ timeout: 120_000 });
  await expect(section(e).getByText("Versi 2, terbaru")).toBeVisible();
  await versions.getByRole("button", { name: "Versi 1" }).click();
  await expect(section(e).getByText("Versi 1, lama")).toBeVisible();
  await expect(section(e).locator("video source")).toHaveAttribute("src", /\/video-versions\/\d+\/stream$/);
  await expectNoAxeViolations(e);
  await shot(e, "two-versions");
});

test("a failed assembly says why and an Editor asks for it again with Rakit ulang", async ({ browser }) => {
  // The API's answer for a Variant whose last assembly ran out of attempts (the Go tests force a real FFmpeg failure).
  const e = await newPerson(browser, editorEmail);
  await e.route(/\/api\/v1\/brands\/\d+\/storyboard-versions\/\d+$/, async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    body.video = { versions: [], assembling: false, canRetry: true, failure: { code: "encode_failed" }, awaitingSpeech: [] };
    await route.fulfill({ response: res, json: body });
  });
  let retried = 0;
  await e.route(/assembly-retries$/, async (route) => {
    retried++;
    await route.fulfill({ status: 202 });
  });
  await openStoryboard(e);
  await openTab(e, "Video");
  const alert = section(e).getByRole("alert");
  await expect(alert).toContainText("Perakitan video gagal. FFmpeg gagal menyusun video. Anda bisa mencoba lagi.");
  await expect(section(e).getByText("Merakit video")).toHaveCount(0);
  await expectNoAxeViolations(e);
  await expectNoHorizontalOverflow(e);
  await shot(e, "assembly-failed");
  await alert.getByRole("button", { name: "Rakit ulang" }).click();
  await expect.poll(() => retried).toBe(1);
});

test("a video that waits for speech names the Shot and links to its retry", async ({ browser }) => {
  // The API's answer while a voice job failed and another still runs (the Go tests run that flow).
  const e = await newPerson(browser, editorEmail);
  let shotId = 0;
  await e.route(/\/api\/v1\/brands\/\d+\/storyboard-versions\/\d+$/, async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    shotId = body.shots[1].id;
    body.video = {
      versions: [],
      assembling: false,
      pending: false,
      canRetry: true,
      canFinish: true,
      awaitingSpeech: [
        { shotId, position: 2, failed: true, unresolved: false },
        { shotId: body.shots[2].id, position: 3, failed: false, unresolved: false },
      ],
    };
    await route.fulfill({ response: res, json: body });
  });
  await openStoryboard(e);
  await openTab(e, "Video");
  await expect(section(e).getByText("Pembuatan suara Shot 2 gagal, jadi perakitan video ditahan.")).toBeVisible();
  await expect(section(e).getByText("Video menunggu suara Shot 3.")).toBeVisible();
  await expectNoAxeViolations(e);
  await expectNoHorizontalOverflow(e);
  await shot(e, "awaiting-speech");
  await section(e).getByRole("link", { name: "Ke Shot 2" }).click();
  await expect(e.locator(`#shot-${shotId}`)).toBeFocused();
});

test("a Take and a Video Version that Automated QC failed tell the Editor why", async ({ browser }) => {
  // The API's answer once Automated QC (Claude vision, under a waived Brand Mandate) failed a Take and the Video Version; the
  // Go tests run that flow with the adapter stubbed.
  const e = await newPerson(browser, editorEmail);
  await e.route(/\/api\/v1\/brands\/\d+\/storyboard-versions\/\d+$/, async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    const take = body.production.takes.find((t: Take) => t.kind === "video" && !t.selected) ?? body.production.takes.find((t: Take) => t.kind === "video");
    Object.assign(take, { qc: "FAIL", qcFailed: ["contact"], qcReasons: { contact: "Jari menembus botol saat diangkat." } });
    body.video.versions[0].packageable = false;
    body.video.versions[0].qc = {
      id: 1,
      kind: "automated",
      result: "FAIL",
      mandateVersion: 1,
      createdAt: new Date().toISOString(),
      aspects: { continuity: "PASS", cta: "FAIL" },
      reasons: { continuity: "Shot tersambung rapi.", cta: "CTA tidak terlihat di Shot penutup." },
    };
    await route.fulfill({ response: res, json: body });
  });
  await openStoryboard(e);
  await openTab(e, "Take");
  await expect(takeSection(e).getByText("Kontak fisik: Jari menembus botol saat diangkat.")).toBeVisible();
  await expectNoAxeViolations(e);
  await openTab(e, "Video");
  await section(e).getByRole("button", { name: /^Gagal: / }).click();
  await expect(section(e).getByText("CTA tidak terlihat di Shot penutup.")).toBeVisible();
  await expect(section(e).getByText("Shot tersambung rapi.")).toBeVisible();
  await expectNoAxeViolations(e);
  await expectNoHorizontalOverflow(e);
  await shot(e, "automated-qc-reasons");
});

test("the next step tells keyframes that wait for QC from one that failed it, and an empty Take tab says what comes", async ({ browser }) => {
  // The API's answer before any keyframe passed: no video Take exists yet. `failed` turns Shot 1's keyframes into FAILs.
  let failed = false;
  const e = await newPerson(browser, editorEmail);
  await e.route(/\/api\/v1\/brands\/\d+\/storyboard-versions\/\d+$/, async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    const first = body.shots[0].id;
    body.production.pending = false;
    body.production.takes = body.production.takes.filter((t: Take) => t.kind === "image");
    for (const t of body.production.takes) {
      delete t.qc;
      if (failed && t.shotId === first) Object.assign(t, { qc: "FAIL", qcFailed: ["anatomy"], qcNotes: "Enam jari di tangan kiri." });
    }
    for (const s of body.production.shots) Object.assign(s, { step: "keyframe", attempts: 2, limit: 4, awaitingExtension: false });
    delete body.video;
    await route.fulfill({ response: res, json: body });
  });
  await openStoryboard(e);
  const step = e.getByRole("region", { name: "Langkah berikutnya" });
  const produksi = e.getByRole("region", { name: "Produksi" });
  await openTab(e, "Produksi");
  await expect(step).toContainText(/\d+ gambar awal Shot menunggu QC/);
  await expect(step).toContainText("QC Reviewer");
  await expect(produksi.getByRole("button", { name: /^Buat ulang/ })).toHaveCount(0);
  await expect(e.getByText("Draf dari AI", { exact: true })).toHaveCount(0); // the version is locked
  await expectNoAxeViolations(e);
  await shot(e, "keyframes-waiting");
  await openTab(e, "Take");
  await expect(e.getByText("Belum ada Take", { exact: true })).toBeVisible();
  await expectNoAxeViolations(e);

  failed = true;
  await e.reload();
  await openTab(e, "Produksi");
  await expect(step).toContainText("Gambar awal Shot 1 gagal QC");
  await expect(step).toContainText("Aspek gagal: Anatomi. Catatan QC Reviewer: Enam jari di tangan kiri.");
  // The failed Shot is open: its keyframe says why, with the regeneration beside it, and only there.
  await expect(produksi.getByRole("listitem").filter({ hasText: "QC gagal" }).first()).toContainText("Enam jari di tangan kiri.");
  await expect(produksi.getByRole("button", { name: /^Buat ulang/ })).toHaveCount(1);
  await expectNoAxeViolations(e);
  await expectNoHorizontalOverflow(e);
  await shot(e, "keyframe-failed");
});

test("a Take and a Video Version that Automated QC could not verify say which aspects wait for a QC Reviewer", async ({ browser }) => {
  // The API's answer when Automated QC could not verify lip-sync of a Take, or audio and subtitles of the Video Version, and
  // nothing it saw failed: both stay unreviewed (the Go tests run that flow with the adapter stubbed).
  const e = await newPerson(browser, editorEmail);
  await e.route(/\/api\/v1\/brands\/\d+\/storyboard-versions\/\d+$/, async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    const take = body.production.takes.find((t: Take) => t.kind === "video" && !t.selected) ?? body.production.takes.find((t: Take) => t.kind === "video");
    delete take.qc;
    take.qcHeld = ["lip_sync"];
    body.video.versions[0].packageable = false;
    delete body.video.versions[0].qc;
    body.video.versions[0].qcHeld = ["audio", "subtitles"];
    await route.fulfill({ response: res, json: body });
  });
  await openStoryboard(e);
  await openTab(e, "Take");
  await expect(takeSection(e).getByText("Menunggu QC Reviewer: Automated QC tidak bisa memastikan Sinkronisasi bibir.")).toBeVisible();
  await openTab(e, "Video");
  await expect(section(e).getByText("Menunggu QC Reviewer: Automated QC tidak bisa memastikan Audio, Subtitel.")).toBeVisible();
  await expectNoAxeViolations(e);
  await expectNoHorizontalOverflow(e);
  await shot(e, "automated-qc-held");
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the Video Version section is accessible and fits the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const page = await newPerson(browser, editorEmail, screen, theme);
      await openStoryboard(page);
      await expect(section(page).locator("video")).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `video-${theme}-${screen.width}`);
    });
  }
}
