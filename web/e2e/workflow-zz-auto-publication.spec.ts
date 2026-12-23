import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-z-tiktok-manual-upload.spec.ts (files run alphabetically, one worker). The Account Manager turns Auto Publication
// on in the Brand Mandate; the Editor then finishes a new Video Version, it passes Final Video QC, and the Editor submits both its
// packages. Approval is still required, so nothing is scheduled until the Brand Approver approves; after that no Publisher acts: the
// publish worker (cmd/publisher, with the fake Instagram channel) sends the Instagram package and makes the TikTok one upload-ready.
// The send-time rules (revalidation, holds, idempotency, Approval waived) are proved at the API seam in internal/api/autopublish_test.go.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const reviewerEmail = "qc@katalog.test";
const approverEmail = "approver@katalog.test";
const password = "correct horse battery";

const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(
    () =>
      document.documentElement.scrollWidth -
      document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t35-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR)
    await page.screenshot({
      path: join(process.env.SHOTS_DIR, `t35-${name}.png`),
      fullPage: true,
    });
}

const csrfTokens = new WeakMap<Page, string>();

async function csrf(page: Page) {
  let token = csrfTokens.get(page);
  if (!token) {
    token = (
      (await (await page.request.get("/api/v1/session")).json()) as {
        csrfToken: string;
      }
    ).csrfToken;
    csrfTokens.set(page, token);
  }
  return token;
}

/** Calls the JSON API as the person signed in on `page`, the way the app does. */
async function call<T = unknown>(
  page: Page,
  method: string,
  path: string,
  data?: unknown,
): Promise<T> {
  const res = await page.request.fetch(`/api/v1${path}`, {
    method,
    data,
    headers: { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": await csrf(page) },
  });
  expect(res.status(), `${method} ${path}`).toBeLessThan(300);
  return res.status() === 204 ? (undefined as T) : ((await res.json()) as T);
}

async function newPerson(
  browser: Browser,
  email: string,
  viewport: { width: number; height: number } = screens[0],
) {
  const context = await browser.newContext({
    baseURL: serverEnv.PUBLIC_URL,
    locale: "id-ID",
    viewport,
  });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

async function katalogId(page: Page) {
  return (
    await call<{ brands: { id: number; name: string }[] }>(
      page,
      "GET",
      "/brands",
    )
  ).brands.find((b) => b.name === "Brand Katalog")!.id;
}

async function openPublication(page: Page) {
  await page.goto(`/brands/${await katalogId(page)}/publication`);
  await expect(
    page.getByRole("heading", { name: "Publikasi", level: 1 }),
  ).toBeVisible();
}

/** A one-second MP4 the upload check accepts (H.264, 320x256), made with FFmpeg, which the Go tests need as well. */
function tinyMp4() {
  const path = join(mkdtempSync(join(tmpdir(), "t33-")), "finishing.mp4");
  execFileSync("ffmpeg", [
    "-v",
    "error",
    "-f",
    "lavfi",
    "-i",
    "testsrc=size=320x256:rate=10:duration=1",
    "-c:v",
    "libx264",
    "-preset",
    "ultrafast",
    "-pix_fmt",
    "yuv420p",
    "-movflags",
    "+faststart",
    path,
  ]);
  return path;
}

type Package = {
  id: number;
  status: string;
  storyboardVersionId: number;
  account: { handle: string; mode: string; channel: string };
};
type Intent = {
  automatic: boolean;
  status: string;
  account: { channel: string };
  variant: { id: number; adId: number; campaignId: number };
};

const schedule = (page: Page) =>
  page.getByRole("region", { name: "Jadwal publikasi" });
const autoRow = (page: Page, channel: string) =>
  schedule(page)
    .getByRole("listitem")
    .filter({ hasText: "Dijadwalkan oleh fitur Terbitkan otomatis" })
    .filter({ hasText: channel });

test("with Auto Publication on, approving the packages of a new Video Version schedules them without a Publisher", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const manager = await newPerson(browser, managerEmail);
  const brandId = await katalogId(manager);
  const view = await call<{
    version: {
      version: number;
      approvalAndQcRequired: boolean;
      approvalPolicy: string;
      segregationOfDuties: boolean;
      generationLimit: unknown;
      brandApprovers: { id: number }[];
      publishers: { id: number }[];
    };
  }>(manager, "GET", `/brands/${brandId}/mandate`);
  const v = view.version;
  await call(manager, "PUT", `/brands/${brandId}/mandate`, {
    baseVersion: v.version,
    approvalAndQcRequired: v.approvalAndQcRequired,
    approvalPolicy: v.approvalPolicy,
    segregationOfDuties: v.segregationOfDuties,
    autoPublication: true,
    generationLimit: v.generationLimit,
    brandApproverIds: v.brandApprovers.map((p) => p.id),
    publisherIds: v.publishers.map((p) => p.id),
  });

  const editor = await newPerson(browser, editorEmail);
  const before = await call<{ packages: Package[] }>(
    editor,
    "GET",
    `/brands/${brandId}/publication-packages`,
  );
  const upload = await editor.request.post(
    `/api/v1/brands/${brandId}/storyboard-versions/${before.packages[0]!.storyboardVersionId}/external-finishes`,
    {
      headers: {
        Origin: serverEnv.PUBLIC_URL,
        "X-CSRF-Token": await csrf(editor),
      },
      multipart: {
        assets: "[]",
        claimIds: "[]",
        file: {
          name: "finishing.mp4",
          mimeType: "video/mp4",
          buffer: readFileSync(tinyMp4()),
        },
      },
    },
  );
  expect(upload.status()).toBe(201);
  const { id: videoVersionId } = (await upload.json()) as { id: number };
  const reviewer = await newPerson(browser, reviewerEmail);
  const aspects = Object.fromEntries(
    [
      "continuity",
      "audio",
      "subtitles",
      "cta",
      "ai_disclosure",
      "claims",
      "export_spec",
    ].map((a) => [a, "PASS"]),
  );
  await call(
    reviewer,
    "POST",
    `/brands/${brandId}/video-versions/${videoVersionId}/review`,
    { aspects, notes: "Sesuai deklarasi" },
  );

  const known = new Set(before.packages.map((p) => p.id));
  const { packages } = await call<{ packages: Package[] }>(
    editor,
    "GET",
    `/brands/${brandId}/publication-packages`,
  );
  const fresh = packages.filter(
    (p) =>
      !known.has(p.id) &&
      ((p.account.channel === "instagram" && p.account.mode === "api") ||
        (p.account.channel === "tiktok" && p.account.mode === "manual")),
  );
  expect(fresh.map((p) => p.account.channel).sort()).toEqual([
    "instagram",
    "tiktok",
  ]);
  const approver = await newPerson(browser, approverEmail);
  for (const p of fresh)
    await call(
      editor,
      "POST",
      `/brands/${brandId}/publication-packages/${p.id}/submissions`,
    );
  const waiting = await call<{ intents: Intent[] }>(
    manager,
    "GET",
    `/brands/${brandId}/publication-intents`,
  );
  expect(waiting.intents.filter((i) => i.automatic)).toHaveLength(0); // submitted, but Approval is still owed
  for (const p of fresh)
    await call(
      approver,
      "POST",
      `/brands/${brandId}/publication-packages/${p.id}/approvals`,
      { decision: "approved", comment: "" },
    );
  const after = await call<{ autoPublication: boolean; intents: Intent[] }>(
    manager,
    "GET",
    `/brands/${brandId}/publication-intents`,
  );
  expect(after.autoPublication).toBe(true);
  expect(after.intents.filter((i) => i.automatic)).toHaveLength(2);
});

test("the Publikasi page shows the Auto Publication flow: Instagram goes out by itself, TikTok waits as an upload-ready package", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  const p = await newPerson(browser, managerEmail);
  await openPublication(p);
  await expect(
    p.getByRole("status").filter({ hasText: "Terbitkan otomatis aktif" }),
  ).toBeVisible();
  await expect(autoRow(p, "TikTok")).toBeVisible();
  await expect(async () => {
    await p.reload();
    await expect(
      autoRow(p, "Instagram").getByText("Tayang", { exact: true }),
    ).toBeVisible({ timeout: 3000 });
    await expect(
      autoRow(p, "TikTok").getByText("Siap diunggah manual", { exact: true }),
    ).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 90_000, intervals: [3000] });
  await expect(autoRow(p, "Instagram")).toContainText(
    "Dijadwalkan oleh fitur Terbitkan otomatis, tanpa Publisher.",
  );
  await expect(autoRow(p, "TikTok")).toContainText("Belum ada yang tayang");
  await expect(p.getByRole("button", { name: "Jadwalkan" })).toHaveCount(0); // nothing is left for a Publisher to schedule
  // One zone for every time: the automatic rows, stored in UTC, read in WIB like the manual ones.
  for (const channel of ["Instagram", "TikTok"]) {
    await expect(autoRow(p, channel)).toContainText("WIB");
    await expect(autoRow(p, channel)).not.toContainText("UTC");
  }
  // "Percobaan kirim" only when it says something: one accepted send, and a manual TikTok upload, are quiet.
  await expect(schedule(p).getByText("Percobaan kirim")).toHaveCount(0);
  // The account Auto Publication could not send to is on the page, with what to do.
  const skipped = p.getByRole("region", { name: "Dilewati fitur Terbitkan otomatis" });
  await expect(skipped.getByRole("listitem").filter({ hasText: "Instagram @lumbung.oat" })).toContainText("Hubungkan akun ini, lalu jadwalkan paket postingnya.");
  await expectNoAxeViolations(p);
  await shot(p, "publikasi-1440");
  await p.setViewportSize(screens[1]);
  await expectNoHorizontalOverflow(p);
  await expectNoAxeViolations(p);
  // The accounts header keeps its title on one line; its buttons wrap below it instead of squeezing it.
  const header = await p.getByRole("heading", { name: "Akun media sosial" }).boundingBox();
  expect(header!.height).toBeLessThan(30);
  await shot(p, "publikasi-390");
});

test("the package step of the Variant shows the same note", async ({
  browser,
}) => {
  const p = await newPerson(browser, editorEmail);
  const brandId = await katalogId(p);
  const { intents } = await call<{ intents: Intent[] }>(
    p,
    "GET",
    `/brands/${brandId}/publication-intents`,
  );
  const { variant } = intents.find((i) => i.automatic)!;
  await p.goto(
    `/brands/${brandId}/campaigns/${variant.campaignId}/storyboards/${variant.adId}?variant=${variant.id}&tab=paket`,
  );
  await expect(
    p.getByRole("status").filter({ hasText: "Terbitkan otomatis aktif" }),
  ).toBeVisible();
  await expectNoAxeViolations(p);
  await shot(p, "paket-1440");
  await p.setViewportSize(screens[1]);
  await expectNoHorizontalOverflow(p);
  await shot(p, "paket-390");
});
