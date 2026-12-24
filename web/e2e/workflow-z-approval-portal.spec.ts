import { join } from "node:path";

import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";

import { approvalEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-video-versions-packages.spec.ts (files run alphabetically, one worker), with the people approval.setup.ts seeds:
// Brand Katalog has a Brand Approver (approver@katalog.test, not yet authorized by the mandate), a Client Viewer, and a draft
// Publication Package per account (Instagram at version 2, TikTok at version 1), both of "Serum Rose lembap 14 hari".
// This spec authorizes the approver, the Editor submits both packages in one action, and the approver decides on a phone, each time
// for part of the video: a revision request on TikTok, an approval on Instagram. The Variant then counts as one Deliverable.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const approverEmail = "approver@katalog.test";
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

/** When SHOTS_DIR is set, saves a screenshot named t30-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t30-${name}.png`), fullPage: true });
}

const csrfTokens = new WeakMap<Page, string>();

/** Calls the JSON API as the person signed in on `page`, the way the app does. */
async function call<T = unknown>(page: Page, method: string, path: string, data?: unknown): Promise<T> {
  let csrfToken = csrfTokens.get(page);
  if (!csrfToken) {
    csrfToken = ((await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string }).csrfToken;
    csrfTokens.set(page, csrfToken);
  }
  const res = await page.request.fetch(`/api/v1${path}`, { method, data, headers: { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": csrfToken } });
  expect(res.status(), `${method} ${path}`).toBeLessThan(300);
  return res.status() === 204 ? (undefined as T) : ((await res.json()) as T);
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

/** Brand Katalog's id, from the Brands the signed-in person is assigned to. */
async function katalogId(page: Page) {
  return (await call<{ brands: { id: number; name: string }[] }>(page, "GET", "/brands")).brands.find((b) => b.name === "Brand Katalog")!.id;
}

async function openApprovals(page: Page) {
  await page.goto(`/brands/${await katalogId(page)}/approvals`);
  await expect(page.getByRole("heading", { name: "Persetujuan", level: 1 })).toBeVisible();
}

/** The sidebar on a phone is a sheet behind the menu button; on a desktop it is always there. */
async function openSidebar(page: Page) {
  if ((page.viewportSize()?.width ?? 1440) < 768) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
  const sidebar = page.locator("[data-sidebar='sidebar']");
  await expect(sidebar).toBeVisible();
  return sidebar;
}

const approvalNavItem = (sidebar: Locator) => sidebar.getByRole("listitem").filter({ has: sidebar.page().getByRole("link", { name: "Persetujuan" }) });

const waiting = (page: Page) => page.getByRole("region", { name: "Menunggu keputusan Anda" });
const account = (page: Page, name: "Instagram @lumbung.oat" | "TikTok @lumbung.oat") => page.getByRole("region", { name });
const include = (page: Page, name: "Instagram @lumbung.oat" | "TikTok @lumbung.oat") => page.getByRole("checkbox", { name: `Ikutkan ${name}` });

/** The page as it is now, in both themes on both screens. */
async function inspect(page: Page, name: string) {
  const before = page.viewportSize()!;
  for (const theme of themes) {
    await page.emulateMedia({ colorScheme: theme });
    for (const screen of screens) {
      await page.setViewportSize(screen);
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `${name}-${theme}-${screen.width}`);
    }
  }
  await page.emulateMedia({ colorScheme: "light" });
  await page.setViewportSize(before);
}

test("the Account Manager authorizes the Brand Approver and the Editor submits both packages in one action", async ({ browser }) => {
  const manager = await newPerson(browser, managerEmail);
  const brandId = await katalogId(manager);
  const view = await call<{ version: { version: number; approvalAndQcRequired: boolean; approvalPolicy: string; segregationOfDuties: boolean; autoPublication: boolean; generationLimit: unknown }; candidates: { brandApprovers: { id: number; email: string }[] } }>(
    manager,
    "GET",
    `/brands/${brandId}/mandate`,
  );
  const approver = view.candidates.brandApprovers.find((p) => p.email === approverEmail)!;
  const { version: v } = view;
  await call(manager, "PUT", `/brands/${brandId}/mandate`, {
    baseVersion: v.version, approvalAndQcRequired: true, approvalPolicy: "any", segregationOfDuties: v.segregationOfDuties, autoPublication: v.autoPublication,
    generationLimit: v.generationLimit, brandApproverIds: [approver.id], publisherIds: [],
  });

  const editor = await newPerson(browser, editorEmail);
  const { packages } = await call<{ packages: { id: number; caption: string; coverMs: number; claims: { id: number }[]; account: { channel: string } }[] }>(editor, "GET", `/brands/${brandId}/publication-packages`);
  expect(packages).toHaveLength(2);
  await editor.goto(`/brands/${brandId}/publication`);
  await editor.getByRole("link", { name: new RegExp(message) }).first().click();
  const together = editor.getByRole("button", { name: "Tinjau dan ajukan sekaligus" });

  await test.step("a caption typed but not saved is not left behind", async () => {
    await account(editor, "TikTok @lumbung.oat").getByLabel("Caption", { exact: true }).fill("Belum disimpan");
    await together.click();
    await expect(editor.getByRole("alert")).toContainText("Simpan dulu perubahan di TikTok @lumbung.oat");
    await expectNoAxeViolations(editor);
    await editor.reload();
  });

  await test.step("one page shows the video once, with each account, its caption and its cover", async () => {
    await together.click();
    await expect(editor.getByRole("heading", { name: message, level: 1 })).toBeVisible();
    await expect(editor.locator("video")).toHaveCount(1);
    for (const name of ["Instagram @lumbung.oat", "TikTok @lumbung.oat"] as const) {
      await expect(account(editor, name)).toContainText(/Cover\s*Detik ke-/);
      await expect(include(editor, name)).toBeChecked();
    }
    await expect(account(editor, "TikTok @lumbung.oat")).toContainText(packages.find((p) => p.account.channel === "tiktok")!.caption);
    await inspect(editor, "submit");
    await include(editor, "TikTok @lumbung.oat").uncheck();
    await expect(editor.getByRole("region", { name: "Pengajuan" })).toContainText("Yang diajukan: Instagram @lumbung.oat.");
    await include(editor, "TikTok @lumbung.oat").check();
  });

  await test.step("a package a colleague changed meanwhile is refused and named; the other is submitted", async () => {
    const tiktok = packages.find((p) => p.account.channel === "tiktok")!;
    await call(manager, "PUT", `/brands/${brandId}/publication-packages/${tiktok.id}`, { caption: `${tiktok.caption} Cek toko resmi.`, claimIds: tiktok.claims.map((c) => c.id), coverMs: tiktok.coverMs });
    await editor.getByRole("button", { name: "Ajukan 2 akun" }).click();
    await expect(editor.getByText("Paket posting untuk Instagram @lumbung.oat diajukan.")).toBeVisible();
    await expect(editor.getByRole("alert")).toContainText("TikTok @lumbung.oat: Paket posting ini berubah setelah Anda membukanya");
    await expect(editor.getByRole("alert")).toBeFocused();
    await expect(account(editor, "TikTok @lumbung.oat")).toContainText("Cek toko resmi.");
    await expectNoAxeViolations(editor);
    await shot(editor, "submit-refused");
    await editor.getByRole("button", { name: "Ajukan", exact: true }).click();
    await expect(editor.getByText("Paket posting untuk TikTok @lumbung.oat diajukan.")).toBeVisible();
    await expect(editor.getByRole("alert")).toHaveCount(0);
  });

  const after = await call<{ packages: { approval: { state: string; policy: string; mandateVersion: number } }[] }>(editor, "GET", `/brands/${brandId}/publication-packages`);
  for (const p of after.packages) expect(p.approval).toMatchObject({ state: "pending", policy: "any" });
});

test("the Brand Approver reaches a pending package from the Dashboard in one click", async ({ browser }) => {
  const p = await newPerson(browser, approverEmail);
  await p.goto("/dashboard");
  const work = p.getByRole("region", { name: "Perlu tindakan Anda" });
  await expect(work.getByRole("listitem")).toHaveCount(2);
  await expectNoAxeViolations(p);
  await shot(p, "dashboard-approver-1440");
  await work.getByRole("link", { name: /Instagram @lumbung\.oat/ }).click();
  await expect(p).toHaveURL(/\/brands\/\d+\/approvals\/\d+$/);
  await expect(p.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(p.getByRole("button", { name: "Setujui" })).toBeVisible();
});

test("on a phone the Brand Approver reads the package, is refused a revision without a comment, then requests one", async ({ browser }) => {
  const p = await newPerson(browser, approverEmail, screens[1]);
  await openApprovals(p);
  await expect(waiting(p).getByRole("listitem")).toHaveCount(1); // one video, whatever its accounts
  await expect(waiting(p).getByRole("listitem")).toContainText(/Instagram @lumbung\.oat, versi 2\s*Menunggu persetujuan.*TikTok @lumbung\.oat, versi 1\s*Menunggu persetujuan/);
  await expectNoHorizontalOverflow(p);
  await expectNoAxeViolations(p);
  await shot(p, "approvals-390");

  await test.step("the sidebar counts the packages waiting for this Approver, and marks exactly one item current", async () => {
    const sidebar = await openSidebar(p);
    await expect(approvalNavItem(sidebar)).toContainText("2 paket posting menunggu keputusan Anda");
    await expect(sidebar.locator("[aria-current]")).toHaveCount(1);
    await expect(sidebar.locator("[aria-current]")).toHaveText(/Persetujuan/);
    await expectNoAxeViolations(p);
    await p.keyboard.press("Escape");
  });

  await waiting(p).getByRole("link", { name: /TikTok @lumbung\.oat/ }).click();
  await expect(p.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(p.getByLabel(`Video ${message}`)).toBeVisible();
  await expect(p.getByRole("button", { name: "Setujui" })).toBeInViewport(); // the sticky decision bar, before any scrolling
  await expect(p.getByRole("button", { name: "Minta revisi" })).toBeInViewport();
  const revise = (await p.getByRole("button", { name: "Minta revisi" }).boundingBox())!;
  const approve = (await p.getByRole("button", { name: "Setujui" }).boundingBox())!;
  expect(approve.x - (revise.x + revise.width)).toBeGreaterThanOrEqual(8);
  expect(Math.abs(approve.width - revise.width)).toBeLessThanOrEqual(1);
  for (const box of [revise, approve]) expect(box.height).toBeCloseTo(44, 0);
  await expect(p.getByRole("region", { name: "Script" }).getByRole("listitem").first()).toContainText("Shot 1");
  for (const name of ["Instagram @lumbung.oat", "TikTok @lumbung.oat"] as const) {
    await expect(account(p, name)).toContainText(/Cover\s*Detik ke-/);
    await expect(account(p, name)).toContainText("Klaim disetujui yang dikutip");
    await expect(account(p, name)).toContainText("Salah satu Brand Approver");
  }
  await expect(p.locator("body")).not.toContainText(/Biaya|Cost|US\$/);
  await expectNoHorizontalOverflow(p);
  await expectNoAxeViolations(p);
  await inspect(p, "approval");

  await include(p, "Instagram @lumbung.oat").uncheck();
  const keputusan = p.getByRole("region", { name: "Keputusan" });
  await expect(keputusan).toContainText("Keputusan Anda berlaku untuk TikTok @lumbung.oat."); // the Revision Request names its accounts
  await p.getByRole("button", { name: "Minta revisi" }).click();
  const comment = p.getByLabel("Komentar");
  await expect(comment).toHaveAccessibleDescription(/Isi komentar agar Editor tahu apa yang perlu diperbaiki\./);
  await expect(comment).toHaveAttribute("aria-invalid", "true");
  await expectNoAxeViolations(p);
  await shot(p, "approval-error-390");

  await comment.fill("Ganti klaim di caption dengan klaim yang sudah disetujui.");
  await p.getByRole("button", { name: "Minta revisi" }).click();
  await expect(p.getByText("Permintaan revisi untuk TikTok @lumbung.oat tercatat.")).toBeVisible();
  await expect(p.getByRole("button", { name: "Riwayat" })).toHaveAttribute("aria-expanded", "false"); // the history is folded on a phone
  await p.getByRole("button", { name: "Riwayat" }).click();
  await expect(account(p, "TikTok @lumbung.oat")).toContainText("Meminta revisi");
  await expect(account(p, "TikTok @lumbung.oat")).toContainText("Ganti klaim di caption");
  await expect(include(p, "Instagram @lumbung.oat")).not.toBeChecked(); // still undecided, and still left out until picked
  await expect(p.getByRole("button", { name: "Setujui" })).toBeDisabled();
  await expect(comment).toHaveValue(""); // the comment was for TikTok only
  await expect(approvalNavItem(await openSidebar(p))).toContainText("1 paket posting menunggu keputusan Anda"); // counts update after a decision
  await p.keyboard.press("Escape");
  await expectNoAxeViolations(p);
  await shot(p, "approval-revision-390");
});

test("the Brand Approver approves the Instagram package on a phone", async ({ browser }) => {
  const p = await newPerson(browser, approverEmail, screens[1]);
  await openApprovals(p);
  await expect(waiting(p).getByRole("listitem")).toHaveCount(1);
  await waiting(p).getByRole("link", { name: /Instagram @lumbung\.oat/ }).click();
  await expect(p.getByRole("heading", { name: message, level: 1 })).toBeVisible();

  const dialog = p.getByRole("dialog", { name: "Setujui paket posting ini?" });
  const notPlayed = dialog.getByText("Anda belum memutar video ini.");
  await test.step("approving asks first, names the account and version, and says the video was not played; cancelling records nothing", async () => {
    await p.getByRole("button", { name: "Setujui" }).click();
    await expect(dialog).toContainText("versi 2 untuk Instagram @lumbung.oat");
    await expect(notPlayed).toBeVisible();
    await expectNoHorizontalOverflow(p);
    for (const theme of themes) {
      await p.emulateMedia({ colorScheme: theme });
      await expectNoAxeViolations(p);
      await shot(p, `approval-confirm-390-${theme}`);
    }
    await p.emulateMedia({ colorScheme: "light" });
    await dialog.getByRole("button", { name: "Batal" }).click();
    await expect(dialog).toBeHidden();
    await p.reload();
    await expect(p.getByRole("button", { name: "Setujui" })).toBeVisible(); // still undecided
  });

  await test.step("after playing the video the warning is gone, and confirming records the approval", async () => {
    await p.getByLabel(`Video ${message}`).evaluate((v: HTMLVideoElement) => void v.play().catch(() => undefined)); // not awaited: play() never settles when the browser cannot load the file
    await p.getByRole("button", { name: "Setujui" }).click();
    await expect(dialog).toBeVisible();
    await expect(notPlayed).toHaveCount(0);
    await dialog.getByRole("button", { name: "Setujui paket posting" }).click();
  });
  await expect(p.getByText("Persetujuan Anda untuk Instagram @lumbung.oat tercatat.")).toBeVisible();
  await account(p, "Instagram @lumbung.oat").getByRole("button", { name: "Riwayat" }).click();
  await expect(account(p, "Instagram @lumbung.oat")).toContainText("Menyetujui");
  await expect(p.getByRole("button", { name: "Setujui" })).toHaveCount(0);
  const item = approvalNavItem(await openSidebar(p));
  await expect(item).toBeVisible();
  await expect(item).not.toContainText("menunggu keputusan Anda");
  await p.keyboard.press("Escape");

  await openApprovals(p);
  await expect(p.getByText("Tidak ada paket posting yang menunggu Anda")).toBeVisible();
  await expect(p.getByRole("region", { name: "Paket posting lainnya" }).getByRole("listitem")).toHaveCount(1);
  await expect(p.getByRole("region", { name: "Paket posting lainnya" })).toContainText("Perlu revisi");
  await expect(p.getByRole("region", { name: "Paket posting lainnya" })).toContainText("Disetujui");
});

test("the Variant counts as one Deliverable, and the Editor reads the Brand Approver's comment", async ({ browser }) => {
  const manager = await newPerson(browser, managerEmail);
  await manager.goto(`/brands/${await katalogId(manager)}/campaigns`);
  await expect(manager.getByText("1 dari 8 Deliverable")).toBeVisible();

  const editor = await newPerson(browser, editorEmail);
  await editor.goto(`/brands/${await katalogId(editor)}/publication`);
  await editor.getByRole("link", { name: new RegExp(message) }).first().click();
  await expect(editor.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  const tiktok = editor.getByRole("region", { name: "TikTok @lumbung.oat" });
  await expect(tiktok.getByText("Perlu revisi")).toBeVisible();
  await expect(tiktok.getByText(/Ganti klaim di caption/)).toBeVisible();
  await expect(editor.getByRole("region", { name: "Instagram @lumbung.oat" }).getByText(/^Disetujui/)).toBeVisible();
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the bell tells the Editor of the Revision Request and links to the package, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const e = await newPerson(browser, editorEmail, screen, theme);
      await e.getByRole("button", { name: /^Notifikasi/ }).click();
      const revision = e.getByRole("dialog").getByRole("link", { name: /Paket posting perlu direvisi/ });
      await expect(revision).toHaveCount(1);
      await expect(revision).toContainText("TikTok @lumbung.oat, Variant 1,");
      await expectNoHorizontalOverflow(e);
      await expectNoAxeViolations(e);
      await shot(e, `bell-editor-${theme}-${screen.width}`);
      await revision.click();
      await expect(e).toHaveURL(/\/storyboards\/\d+\?variant=\d+&tab=paket$/);
      await expect(e.getByRole("region", { name: "TikTok @lumbung.oat" }).getByText("Perlu revisi")).toBeVisible();
    });
  }
}

test("the bell tells the Brand Approver of each submitted package and the Account Manager of the approved one", async ({ browser }) => {
  const approver = await newPerson(browser, approverEmail);
  await approver.getByRole("button", { name: /^Notifikasi/ }).click();
  const submitted = approver.getByRole("dialog").getByRole("link", { name: /Paket posting menunggu keputusan Anda/ });
  await expect(submitted).toHaveCount(2);
  await submitted.filter({ hasText: "Instagram @lumbung.oat" }).click();
  await expect(approver).toHaveURL(/\/brands\/\d+\/approvals\/\d+$/);

  const manager = await newPerson(browser, managerEmail);
  await manager.getByRole("button", { name: /^Notifikasi/ }).click();
  const approved = manager.getByRole("dialog").getByRole("link", { name: /Paket posting disetujui, menunggu dijadwalkan/ });
  await expect(approved).toHaveCount(1);
  await approved.click();
  await expect(manager).toHaveURL(/\/brands\/\d+\/publication\?jadwalkan=\d+$/);
});

for (const [role, email, theme] of [
  ["Client Viewer", viewerEmail, "light"],
  ["Brand Approver", approverEmail, "dark"],
] as const) {
  test(`a ${role} reads a Variant status that agrees with the Deliverable count, and nothing of the staff's work`, async ({ browser }) => {
    const p = await newPerson(browser, email, screens[0], theme);
    await p.goto(`/brands/${await katalogId(p)}/campaigns`);
    await expect(p.getByText("1 dari 8 Deliverable")).toBeVisible();
    await p.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
    const board = p.getByRole("region", { name: "Storyboard", exact: true });
    await expect(board.getByText(/^1 terkirim/)).toBeVisible();
    const delivered = board.getByRole("link", { name: /^Variant \d/ }).filter({ hasText: "Disetujui" });
    await expect(delivered).toHaveCount(1);
    await expect(board.getByText(/menunggu Editor/)).toHaveCount(0);
    for (const screen of screens) {
      await p.setViewportSize(screen);
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `client-campaign-${theme}-${screen.width}`);
    }

    await delivered.click();
    await expect(p.getByRole("heading", { name: message, level: 1 })).toBeVisible();
    const main = p.getByRole("main");
    await expect(main.getByText("Disetujui", { exact: true })).toBeVisible();
    await expect(p.getByRole("region", { name: "Langkah berikutnya" })).toHaveCount(0);
    await expect(main).not.toContainText(/(?<!approver)@katalog\.test/); // the Client's own Brand Approver may show, staff may not
    for (const screen of screens) {
      await p.setViewportSize(screen);
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `client-variant-${theme}-${screen.width}`);
    }
  });
}

test("a Client Viewer sees the Deliverable count and no approval or publication pages in the menu", async ({ browser }) => {
  const v = await newPerson(browser, viewerEmail);
  const brandId = await katalogId(v);
  await v.goto(`/brands/${brandId}/campaigns`);
  await expect(v.getByText("1 dari 8 Deliverable")).toBeVisible();
  const brandMenu = v.getByRole("navigation", { name: "Produksi" });
  await expect(brandMenu.getByRole("link", { name: "Campaign" })).toBeVisible();
  await expect(brandMenu.getByRole("link", { name: "Persetujuan" })).toHaveCount(0);
  await expect(brandMenu.getByRole("link", { name: "Publikasi" })).toHaveCount(0);
  const sidebar = v.locator("[data-sidebar='sidebar']");
  for (const hidden of ["Pengaturan Brand", "Izin pakai", "Klaim yang disetujui", "Persetujuan"]) await expect(sidebar.getByRole("link", { name: hidden })).toHaveCount(0);
  await expect(sidebar.getByRole("link", { name: "Ringkasan" })).toBeVisible();
});

test("a Client Viewer's overview shows Deliverables and status only", async ({ browser }) => {
  const v = await newPerson(browser, viewerEmail);
  await v.goto(`/brands/${await katalogId(v)}`);
  await expect(v.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
  const campaigns = v.getByRole("region", { name: "Campaign", exact: true });
  await expect(campaigns).toContainText("1 dari 8 Deliverable");
  await expect(campaigns).toContainText("Berjalan");
  for (const name of ["Variant dalam produksi", "Siapkan Brand ini", "Character", "Product dan SKU"]) await expect(v.getByRole("region", { name, exact: true })).toHaveCount(0);
  await expect(v.getByText("Take menunggu QC")).toHaveCount(0);
  await expect(v.getByText("Draf")).toHaveCount(0);
  await expectNoHorizontalOverflow(v);
  await expectNoAxeViolations(v);
  await shot(v, "viewer-overview-1440");
  await v.setViewportSize({ width: 390, height: 844 });
  await expectNoHorizontalOverflow(v);
  await expectNoAxeViolations(v);
  await shot(v, "viewer-overview-390");
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the approval portal is accessible and fits the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const p = await newPerson(browser, approverEmail, screen, theme);
      await openApprovals(p);
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `list-${theme}-${screen.width}`);
      await p.getByRole("link", { name: /Instagram @lumbung\.oat/ }).click();
      await expect(p.getByRole("heading", { name: message, level: 1 })).toBeVisible();
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `detail-${theme}-${screen.width}`);
    });
  }
}
