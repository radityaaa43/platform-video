import { execFileSync } from "node:child_process";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";

import { videoEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-video-version.spec.ts (files run alphabetically, one worker): Brand Katalog has Variant 1 with two
// assembled Video Versions, nobody has reviewed them. The QC Reviewer fails the newest one in Final Video QC, the Editor
// uploads an External Finish that declares an extra asset and an Approved Claim, and the QC Reviewer passes it.
const editorEmail = "editor@katalog.test";
const managerEmail = "manager@katalog.test";
const reviewerEmail = "qc@katalog.test";
const password = "correct horse battery";
const message = "Serum Rose lembap 14 hari";
const claimText = "Kulit terasa lembap 24 jam";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t28-<name>.png there: of `target` when given, else of the page. The app scrolls inside its own panel, so the window is made tall for the shot. */
async function shot(page: Page, name: string, target?: Locator, height = 2400) {
  if (!process.env.SHOTS_DIR) return;
  if (target) {
    await target.screenshot({ path: join(process.env.SHOTS_DIR, `t28-${name}.png`) });
    return;
  }
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t28-${name}.png`) });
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
  await page.getByRole("tab", { name: "Video", exact: true }).click(); // the Video Version section lives in the Video tab
}

const section = (page: Page) => page.getByRole("region", { name: "Video Version" });
const review = (page: Page) => page.getByRole("region", { name: "Tinjauan Final Video QC" });
const queue = (page: Page) => page.getByRole("listbox", { name: "Antrean Final Video QC" });

const play = (page: Page) => review(page).locator("video").evaluate((v: HTMLVideoElement) => v.play().catch(() => undefined));

/** A one-second MP4 the upload check accepts (H.264, 320x256), made with FFmpeg, which the Go tests need as well. */
function tinyMp4() {
  const path = join(mkdtempSync(join(tmpdir(), "t28-")), "finishing.mp4");
  execFileSync("ffmpeg", ["-v", "error", "-f", "lavfi", "-i", "testsrc=size=320x256:rate=10:duration=1", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", path]);
  return path;
}

test("the QC Reviewer watches the newest assembled Video Version in the QC queue and fails one aspect", async ({ browser }) => {
  const p = await newPerson(browser, reviewerEmail);
  await p.goto("/qc");
  await expect(p.getByRole("heading", { name: "Antrean QC", level: 1 })).toBeVisible();
  // The older assembled version was superseded by a changed Selected Take, so only the newest waits.
  await expect(queue(p).getByRole("option")).toHaveCount(1);
  await expect(queue(p).getByRole("option")).toContainText(/Variant 1, Video Version \d+/);
  await expect(queue(p).getByRole("option")).toContainText("Dirakit otomatis");
  await expect(review(p).locator("video")).toBeVisible();
  await expect(review(p).getByRole("button", { name: "Simpan keputusan" })).toBeDisabled();
  await expect(review(p).getByText("7 aspek belum dinilai.")).toBeVisible();
  // As in Take QC, "Semua lulus" stays off, with its reason in view, until the video has been played.
  await expect(review(p).getByRole("list", { name: "Referensi pembanding" }).getByRole("img", { name: /Character versi \d+$/ })).toBeVisible();
  await expect(review(p).getByRole("button", { name: "Semua lulus" })).toBeDisabled();
  await expect(review(p).getByText("Putar video ini dulu sebelum menandai semua aspek lulus.")).toBeVisible();
  await play(p);
  await review(p).getByRole("button", { name: "Semua lulus" }).click();
  await expect(review(p).getByText("Hasil: Lulus.")).toBeVisible();
  await review(p).getByRole("button", { name: "Ajakan bertindak: gagal" }).click();
  await expect(review(p).getByText("Hasil: Gagal.")).toBeVisible();
  // A failing decision needs a reason, which the Editor reads.
  await review(p).getByRole("button", { name: "Simpan keputusan" }).click();
  const reason = review(p).getByLabel("Alasan gagal");
  await expect(reason).toBeFocused();
  await expect(reason).toHaveAccessibleDescription("Isi alasan agar Editor tahu apa yang perlu diperbaiki.");
  await expect(queue(p).getByRole("option")).toHaveCount(1); // nothing was saved
  await expectNoAxeViolations(p);
  await expectNoHorizontalOverflow(p);
  await shot(p, "final-qc-queue", review(p));
  await reason.fill("Ajakan terpotong di akhir video.");
  await review(p).getByRole("button", { name: "Simpan keputusan" }).click();
  await expect(p.getByText("Keputusan Final QC tersimpan")).toBeVisible();
  await expect(queue(p)).toHaveCount(0);
});

test("the Variant page shows the failed Final Video QC and that the Video Version cannot be packaged", async ({ browser }) => {
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  const s = section(e);
  await expect(s.getByRole("heading", { name: "Final Video QC" })).toBeVisible();
  await expect(s.getByText("Gagal", { exact: true }).first()).toBeVisible();
  await expect(s.getByText("Belum bisa dikemas", { exact: true })).toBeVisible();
  await expect(s.getByText("Ajakan terpotong di akhir video.", { exact: true })).toBeVisible();
  await expect(e.getByText("Final Video QC gagal", { exact: true })).toBeVisible();
  // The summary line names what failed; every aspect result is one click away.
  await s.getByRole("button", { name: "Gagal: Ajakan bertindak. 6 dari 7 aspek lulus, oleh qc@katalog.test" }).click();
  await expect(s.getByRole("listitem").filter({ hasText: /^Ajakan bertindak\s*Gagal$/ })).toHaveCount(1);
  await expectNoAxeViolations(e);
  await expectNoHorizontalOverflow(e);
  await shot(e, "variant-failed", s);
});

test("an Editor uploads an External Finish with an extra asset and an Approved Claim; it is a new Video Version nobody has reviewed", async ({ browser }) => {
  test.setTimeout(120_000);
  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  const [, brandId] = e.url().match(/\/brands\/(\d+)\//)!.map(Number) as [number, number];

  // The Account Manager records the Approved Claim the finishing speaks.
  const manager = await newPerson(browser, managerEmail);
  const { csrfToken } = (await (await manager.request.get("/api/v1/session")).json()) as { csrfToken: string };
  const claim = await manager.request.post(`/api/v1/brands/${brandId}/claims`, {
    headers: { "X-CSRF-Token": csrfToken, Origin: serverEnv.PUBLIC_URL },
    data: { text: claimText, sources: ["Dokumen uji BPOM 2026"], scope: { kind: "brand", productIds: [], skuIds: [] }, validFrom: "2026-01-01T00:00:00Z", validUntil: "2030-01-01T00:00:00Z" },
  });
  expect(claim.status()).toBe(201);

  await e.reload();
  await e.getByRole("button", { name: "Unggah External Finish" }).click();
  const dialog = e.getByRole("dialog", { name: "Unggah External Finish" });
  await expect(dialog.getByRole("checkbox", { name: claimText })).toBeVisible();
  await expectNoAxeViolations(e);

  // A file that is not a video is refused, with the reason on the field.
  const notVideo = join(mkdtempSync(join(tmpdir(), "t28-")), "catatan.mp4");
  writeFileSync(notVideo, "bukan video");
  await dialog.getByLabel("Video hasil finishing").setInputFiles(notVideo);
  await dialog.getByRole("button", { name: "Unggah", exact: true }).click();
  // has: is matched inside each field, so it must not start from the dialog again.
  const fieldOf = (label: string) => dialog.locator('[data-slot="field"]').filter({ has: e.getByLabel(label) });
  const videoField = fieldOf("Video hasil finishing");
  const assetsField = fieldOf("Aset tambahan (opsional)");
  await expect(videoField.getByText(/Jenis berkas tidak didukung|Video ditolak/)).toBeVisible();
  await expect(videoField).toHaveAttribute("data-invalid", "true");
  await expect(assetsField).not.toHaveAttribute("data-invalid", "true");

  // An asset line without a license is refused before anything is sent.
  await dialog.getByLabel("Video hasil finishing").setInputFiles(tinyMp4());
  await dialog.getByLabel("Aset tambahan (opsional)").fill("Musik latar");
  await dialog.getByRole("button", { name: "Unggah", exact: true }).click();
  // The error belongs to the assets field: it sits inside it and describes its textarea, and the video field is not invalid.
  await expect(assetsField.getByText("Tulis setiap aset tambahan di satu baris dengan format: nama | lisensi.")).toBeVisible();
  await expect(assetsField).toHaveAttribute("data-invalid", "true");
  await expect(dialog.getByLabel("Aset tambahan (opsional)")).toHaveAttribute("aria-invalid", "true");
  await expect(dialog.getByLabel("Aset tambahan (opsional)")).toHaveAccessibleDescription(/Tulis setiap aset tambahan/);
  await expect(videoField).not.toHaveAttribute("data-invalid", "true");
  await expect(dialog.getByLabel("Video hasil finishing")).not.toHaveAttribute("aria-invalid", "true");
  await expect(videoField.getByRole("alert")).toHaveCount(0);
  await expectNoAxeViolations(e);

  await dialog.getByLabel("Aset tambahan (opsional)").fill("Musik latar | Lisensi stok #7");
  await dialog.getByRole("checkbox", { name: claimText }).click();
  await dialog.getByLabel("Video hasil finishing").setInputFiles(tinyMp4());
  await shot(e, "external-finish-dialog");
  await dialog.getByRole("button", { name: "Unggah", exact: true }).click();
  await expect(dialog).toHaveCount(0);

  const s = section(e);
  await expect(s.getByText("Versi 3, terbaru")).toBeVisible();
  await expect(s.getByRole("button", { name: "Versi 3, External Finish" })).toBeVisible();
  await expect(s.getByText("Belum ditinjau")).toBeVisible();
  await expect(s.getByText("Belum bisa dikemas", { exact: true })).toBeVisible();
  await expect(s.getByText("320×256")).toBeVisible();
  await expect(s.getByText("Musik latar (Lisensi stok #7)")).toBeVisible();
  await expect(s.getByText(claimText)).toBeVisible();
  await expect(s.getByText("External Finish dinilai dari berkasnya")).toBeVisible();
  await expect(s.locator("video track")).toHaveCount(0); // no sidecar subtitles for a file finished elsewhere
  await expectNoAxeViolations(e);
  await expectNoHorizontalOverflow(e);
  await shot(e, "variant-external-finish", s);
});

for (const screen of screens) {
  test(`the QC queue shows the External Finish with what it declares and fits the screen, ${screen.width} px`, async ({ browser }) => {
    const p = await newPerson(browser, reviewerEmail, screen);
    await p.goto("/qc");
    await expect(queue(p).getByRole("option")).toHaveCount(1);
    await expect(queue(p).getByRole("option")).toContainText("External Finish");
    await expect(review(p).getByText("Musik latar (Lisensi stok #7)")).toBeVisible();
    await expect(review(p).getByText(claimText)).toBeVisible();
    await expect(review(p).getByText("320×256")).toBeVisible();
    await expect(review(p).getByText("Periksa berkasnya, bukan manifes dasarnya")).toBeVisible();
    await expectNoHorizontalOverflow(p);
    await expectNoAxeViolations(p);
    await shot(p, `final-qc-external-${screen.width}`, review(p));
  });
}

test("the QC Reviewer passes the External Finish by keyboard and it becomes packageable", async ({ browser }) => {
  const p = await newPerson(browser, reviewerEmail);
  await p.goto("/qc");
  const options = queue(p).getByRole("option");
  await options.first().focus();
  await p.keyboard.press("Enter");
  await expect(review(p).getByRole("button", { name: "Kontinuitas: lulus" })).toBeFocused();
  await play(p);
  await review(p).getByRole("button", { name: "Semua lulus" }).click();
  await expect(review(p).getByText("Hasil: Lulus.")).toBeVisible();
  await review(p).getByLabel("Catatan (opsional)").fill("Klaim sesuai deklarasi");
  await review(p).getByRole("button", { name: "Simpan keputusan" }).click();
  await expect(p.getByText("Keputusan Final QC tersimpan")).toBeVisible();
  await expect(queue(p)).toHaveCount(0);

  const e = await newPerson(browser, editorEmail);
  await openStoryboard(e);
  const s = section(e);
  await expect(s.getByText("Bisa dikemas")).toBeVisible();
  await expect(s.getByText("Klaim sesuai deklarasi")).toBeVisible();
  // A pass is one summary line; every aspect stays one click away.
  const aspect = s.getByRole("listitem").filter({ hasText: /^Ajakan bertindak\s*Lulus$/ });
  await expect(aspect).toHaveCount(0);
  await s.getByRole("button", { name: "7 aspek lulus oleh qc@katalog.test" }).click();
  await expect(aspect).toHaveCount(1);
  await expect(s.getByText("Belum bisa dikemas", { exact: true })).toHaveCount(0);
  await expectNoAxeViolations(e);
  await shot(e, "variant-external-passed", s);
  // The earlier version still carries its FAIL.
  await s.getByRole("group", { name: "Versi video" }).getByRole("button", { name: "Versi 2" }).click();
  await expect(s.getByText("Belum bisa dikemas", { exact: true })).toBeVisible();
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the Final Video QC panel is accessible and fits the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const page = await newPerson(browser, editorEmail, screen, theme);
      await openStoryboard(page);
      await expect(section(page).getByRole("heading", { name: "Final Video QC" })).toBeVisible();
      if (screen.width === 1440) {
        // The first screen, before any scroll, holds the whole player with its controls bar, the status and the primary action.
        const fits = async (part: Locator) => {
          const box = (await part.boundingBox())!;
          expect(box.y).toBeGreaterThanOrEqual(0);
          expect(box.y + box.height).toBeLessThanOrEqual(screen.height);
        };
        await fits(section(page).locator("video"));
        await fits(section(page).getByText("Bisa dikemas"));
        await fits(section(page).getByRole("link", { name: "Unduh MP4" }));
      }
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await section(page).getByRole("button", { name: "7 aspek lulus oleh qc@katalog.test" }).click();
      await section(page).getByRole("button", { name: "Detail teknis" }).click();
      await expect(section(page).getByText("Checksum SHA-256")).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `final-qc-panel-${theme}-${screen.width}`, section(page));
    });
  }
}
