import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs first in the publication group (publication.setup.ts seeds what workflow-z-approval-portal.spec.ts leaves): Brand Katalog has an approved
// package on the manual @lumbung.oat account; @brand.instagram is not connected yet.
// The setup connects @brand.instagram again, finishes a new Video Version outside the platform, passes it in Final Video QC and
// approves its package, so one approved package sits on an account connected through the API. The Account Manager schedules it.
// The date is far ahead on purpose: what happens at send time (revalidation, Publication Hold, uncertain sends, Takedown Tasks)
// is proved at the API seam in internal/api/publish_test.go against a fake Instagram.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const reviewerEmail = "qc@katalog.test";
const approverEmail = "approver@katalog.test";
const password = "correct horse battery";
const message = "Serum Rose lembap 14 hari";
const handle = "@brand.instagram";

const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t33-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t33-${name}.png`), fullPage: true });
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

/** A one-second MP4 the upload check accepts (H.264, 320x256), made with FFmpeg, which the Go tests need as well. */
function tinyMp4() {
  const path = join(mkdtempSync(join(tmpdir(), "t33-")), "finishing.mp4");
  execFileSync("ffmpeg", ["-v", "error", "-f", "lavfi", "-i", "testsrc=size=320x256:rate=10:duration=1", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", path]);
  return path;
}

type Package = { id: number; status: string; storyboardVersionId: number; account: { handle: string; mode: string }; approval?: { state: string } };

const schedule = (page: Page) => page.getByRole("region", { name: "Jadwal publikasi" });

test("an approved package sits on an Instagram account connected through the API", async ({ browser }) => {
  test.setTimeout(120_000);
  const manager = await newPerson(browser, managerEmail);
  await manager.goto(`/brands/${await katalogId(manager)}/settings`);
  await manager.getByRole("button", { name: "Hubungkan Instagram" }).click();
  await expect(manager.getByText("Akun Instagram tersambung lewat API.")).toBeVisible();
  const brandId = await katalogId(manager);

  // The Editor finishes a Video Version outside the platform; it needs its own Final Video QC, then it gets a package per account.
  const editor = await newPerson(browser, editorEmail);
  const before = await call<{ packages: Package[] }>(editor, "GET", `/brands/${brandId}/publication-packages`);
  const upload = await editor.request.post(`/api/v1/brands/${brandId}/storyboard-versions/${before.packages[0]!.storyboardVersionId}/external-finishes`, {
    headers: { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": await csrf(editor) },
    multipart: { assets: "[]", claimIds: "[]", file: { name: "finishing.mp4", mimeType: "video/mp4", buffer: readFileSync(tinyMp4()) } },
  });
  expect(upload.status()).toBe(201);
  const { id: videoVersionId } = (await upload.json()) as { id: number };

  const reviewer = await newPerson(browser, reviewerEmail);
  const aspects = Object.fromEntries(["continuity", "audio", "subtitles", "cta", "ai_disclosure", "claims", "export_spec"].map((a) => [a, "PASS"]));
  await call(reviewer, "POST", `/brands/${brandId}/video-versions/${videoVersionId}/review`, { aspects, notes: "Sesuai deklarasi" });

  const { packages } = await call<{ packages: Package[] }>(editor, "GET", `/brands/${brandId}/publication-packages`);
  const connected = packages.find((p) => p.account.handle === "brand.instagram" && p.account.mode === "api")!;
  expect(connected.status).toBe("draft");
  await call(editor, "POST", `/brands/${brandId}/publication-packages/${connected.id}/submissions`);
  const approver = await newPerson(browser, approverEmail);
  await call(approver, "POST", `/brands/${brandId}/publication-packages/${connected.id}/approvals`, { decision: "approved", comment: "" });
});

test("the Account Manager is refused a time that has passed, then schedules the approved package in local time", async ({ browser }) => {
  const p = await newPerson(browser, managerEmail);
  await openPublication(p);
  await expect(schedule(p).getByText("Belum ada jadwal")).toBeVisible();
  await p.getByRole("button", { name: "Jadwalkan", exact: true }).click();
  const dialog = p.getByRole("dialog", { name: "Jadwalkan publikasi" });
  await expect(dialog.getByRole("combobox", { name: "Paket posting" })).toContainText(`Instagram ${handle}, ${message}`);
  await expect(dialog.getByRole("combobox", { name: "Zona waktu" })).toContainText("WIB");

  await dialog.getByRole("button", { name: "Jadwalkan" }).click();
  const when = dialog.getByLabel("Tanggal dan jam");
  await expect(when).toHaveAccessibleDescription(/Pilih paket posting, tanggal dan jam yang belum lewat\./);
  await expect(when).toHaveAttribute("aria-invalid", "true");
  await expectNoAxeViolations(p);
  await shot(p, "schedule-error-1440");

  await when.fill("2027-03-01T10:00");
  await dialog.getByRole("button", { name: "Jadwalkan" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(p.getByText("Publikasi dijadwalkan.")).toBeVisible();
  const row = schedule(p).getByRole("listitem");
  await expect(row).toHaveCount(1);
  await expect(row).toContainText(`Instagram ${handle}`);
  await expect(row).toContainText(/1 Mar 2027/);
  await expect(row).toContainText("10.00 WIB");
  await expect(row.getByText("Terjadwal")).toBeVisible();
  await expect(p.getByRole("button", { name: "Jadwalkan" })).toHaveCount(0); // the package has its live intent now
  await expectNoAxeViolations(p);
  await shot(p, "scheduled-1440");
});

test("an Editor reads the schedule but has no way to change it", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openPublication(p);
  await expect(schedule(p).getByRole("listitem")).toHaveCount(1);
  await expect(schedule(p).getByText("Terjadwal")).toBeVisible();
  await expect(p.getByRole("button", { name: "Jadwalkan" })).toHaveCount(0);
  await expect(schedule(p).getByRole("button")).toHaveCount(0);
  await expectNoAxeViolations(p);
});

for (const screen of screens) {
  test(`the Jadwal publikasi section fits the screen, ${screen.width} px`, async ({ browser }) => {
    const p = await newPerson(browser, managerEmail, screen);
    await openPublication(p);
    await expect(schedule(p).getByText("Terjadwal")).toBeVisible();
    await expectNoHorizontalOverflow(p);
    await expectNoAxeViolations(p);
    await shot(p, `schedule-${screen.width}`);
  });
}

// Leaves the package scheduled at the time later specs find it at.
test("the Account Manager moves the schedule, cancels it, then schedules the package again from its own row", async ({ browser }) => {
  const p = await newPerson(browser, managerEmail);
  await openPublication(p);
  const row = schedule(p).getByRole("listitem");
  await row.getByRole("button", { name: `Ubah jadwal Instagram ${handle}, ${message}` }).click();
  const move = p.getByRole("dialog", { name: "Ubah jadwal" });
  const when = move.getByLabel("Tanggal dan jam");
  await expect(when).toHaveValue("2027-03-01T10:00");
  await when.fill("2026-01-01T10:00");
  await move.getByRole("button", { name: "Simpan jadwal" }).click();
  await expect(when).toHaveAccessibleDescription("Pilih tanggal dan jam yang belum lewat.");
  await expectNoAxeViolations(p);
  await shot(p, "move-1440");
  await when.fill("2027-03-02T11:30");
  await move.getByRole("button", { name: "Simpan jadwal" }).click();
  await expect(move).toHaveCount(0);
  await expect(p.getByText("Jadwal diubah.")).toBeVisible();
  await expect(row).toContainText(/2 Mar 2027.*11[.:]30 WIB/);

  await row.getByRole("button", { name: `Batalkan jadwal Instagram ${handle}, ${message}` }).click();
  const cancel = p.getByRole("dialog", { name: "Batalkan jadwal?" });
  await expectNoAxeViolations(p);
  await shot(p, "cancel-1440");
  await cancel.getByRole("button", { name: "Batalkan jadwal" }).click();
  await expect(cancel).toHaveCount(0);
  await expect(row.getByText("Dibatalkan")).toBeVisible();
  await expect(row.getByRole("button")).toHaveCount(0);

  await p.getByRole("region", { name: "Paket posting", exact: true }).getByRole("button", { name: `Jadwalkan Instagram ${handle}, ${message}` }).click();
  const again = p.getByRole("dialog", { name: "Jadwalkan publikasi" });
  await expect(again.getByRole("combobox", { name: "Paket posting" })).toContainText(`Instagram ${handle}, ${message}`);
  await again.getByLabel("Tanggal dan jam").fill("2027-03-01T10:00");
  await again.getByRole("button", { name: "Jadwalkan" }).click();
  await expect(again).toHaveCount(0);
  await expect(row).toHaveCount(2);
  await expect(row.first().getByText("Terjadwal")).toBeVisible(); // newest first
  await expectNoAxeViolations(p);
  await shot(p, "rescheduled-1440");
});
