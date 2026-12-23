import { execFileSync } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { acceptanceEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Pilot isolation acceptance for M2 step 1 (ticket #12). It runs in its own project, against its own database and
// server, so the whole story starts at the operator's bootstrap command and does not depend on the other specs.
// The API matrix (internal/api/pilot_isolation_test.go) proves every status; this proves the people's view of it.
test.describe.configure({ mode: "serial" });

const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const editorEmail = "editor@kopi.test";
const viewerEmail = "viewer@kopi.test";
const glowEditorEmail = "editor@glow.test";
const lateEmail = "terlambat@kopi.test";

// Fixtures are rendered with FFmpeg (which CI installs) so no binary is committed.
const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-pilot-"));
function ffmpeg(name: string, ...args: string[]) {
  const out = join(fixtures, name);
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", ...args, out]);
  return out;
}

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves t12-<name>-<desktop|mobile>.png there. */
async function shot(page: Page, name: string) {
  if (!process.env.SHOTS_DIR) return;
  await page.waitForTimeout(400); // let transitions finish before the picture
  const kind = (page.viewportSize()?.width ?? 1440) < 600 ? "mobile" : "desktop";
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t12-${name}-${kind}.png`), fullPage: true });
}

/** Runs the bootstrap command as an operator would and returns the link it prints once. */
function bootstrapAdmin(): string {
  const out = execFileSync("go", ["run", "./cmd/api", "bootstrap-admin", "-email", adminEmail], {
    cwd: "..",
    env: { ...process.env, ...acceptanceEnv },
    encoding: "utf8",
  });
  const link = out.match(/^http\S+\/invitation#[\w-]+$/m)?.[0];
  if (!link) throw new Error(`no Invitation link in bootstrap output:\n${out}`);
  return link;
}

async function signIn(page: Page, email: string, pass = password, at = "/login") {
  await page.goto(at);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(pass);
  await page.getByRole("button", { name: "Masuk" }).click();
}

async function newPerson(browser: Browser, viewport = { width: 1440, height: 900 }) {
  const context = await browser.newContext({ baseURL: acceptanceEnv.PUBLIC_URL, locale: "id-ID", viewport });
  return { context, page: await context.newPage() };
}

/** Accepts an Invitation by choosing a password. */
async function accept(page: Page, link: string) {
  await page.goto(link);
  await page.getByLabel("Kata sandi baru").fill(password);
  await page.getByLabel("Ulangi kata sandi").fill(password);
  await page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(page).toHaveURL(/\/login\?accepted=1$/);
}

async function acceptAndSignIn(browser: Browser, link: string, email: string) {
  const person = await newPerson(browser);
  await accept(person.page, link);
  await signIn(person.page, email);
  await expect(person.page.getByText(email)).toBeVisible(); // the signed-in sidebar names the account
  return person;
}

async function submitName(page: Page, button: string, label: string, name: string) {
  await page.getByRole("button", { name: button }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel(label).fill(name);
  await dialog.getByRole("button", { name: /^Simpan/ }).click();
  await expect(dialog).toBeHidden();
}

/** Opens the Brand from its Client page and returns its ID and the administration page's path. */
async function openBrand(page: Page, brand: string): Promise<{ id: number; path: string }> {
  await page.getByRole("link", { name: new RegExp(brand) }).click();
  await expect(page.getByRole("heading", { name: brand, level: 1 })).toBeVisible();
  const path = new URL(page.url()).pathname;
  return { id: Number(path.match(/\/brands\/(\d+)/)![1]), path };
}

/** On a Brand page: invites the person and returns the link shown once. */
async function invite(page: Page, email: string, role: string): Promise<string> {
  await page.getByRole("button", { name: "Undang orang" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Email").fill(email);
  await dialog.getByRole("radio", { name: role }).click();
  await dialog.getByRole("button", { name: "Buat undangan" }).click();
  const link = await dialog.getByLabel("Tautan undangan").inputValue();
  await dialog.getByRole("button", { name: "Selesai" }).click();
  await expect(dialog).toBeHidden();
  return link;
}

const csrfTokens = new WeakMap<Page, string>();

/** Calls the JSON API as the person signed in on `page`, the way the app does. */
async function call<T = unknown>(page: Page, method: string, path: string, data?: unknown): Promise<T> {
  let csrfToken = csrfTokens.get(page);
  if (!csrfToken) {
    csrfToken = ((await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string }).csrfToken;
    csrfTokens.set(page, csrfToken);
  }
  const res = await page.request.fetch(`/api/v1${path}`, { method, data, headers: { Origin: acceptanceEnv.PUBLIC_URL, "X-CSRF-Token": csrfToken } });
  expect(res.status(), `${method} ${path}`).toBeLessThan(300);
  return res.status() === 204 ? (undefined as T) : ((await res.json()) as T);
}

/** What the pilot flow leaves behind for the failure-state and phone tests. */
const pilot = { a1: 0, a2: 0, b1: 0, a1Page: "", b1Page: "", skuUrl: "", foreignSkuUrl: "", expiredLink: "" };

test("bootstrap to revocation: the Client Viewer sees one Brand, other Brands do not exist for them, revoking ends access", async ({ browser }) => {
  test.setTimeout(240_000);
  const png = ffmpeg("rose-02.png", "-i", "testsrc=size=400x300", "-frames:v", "1");
  const mp4 = ffmpeg("rose-02.mp4", "-i", "testsrc=size=320x256:rate=10:duration=2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart");

  const admin = await newPerson(browser);
  const a = admin.page;

  await test.step("bootstrap: the operator's one-time link makes the first Agency Admin", async () => {
    const link = bootstrapAdmin();
    await accept(a, link);
    await expectNoAxeViolations(a);
    await signIn(a, adminEmail, password, "/clients");
    await expect(a.getByText("Belum ada Client")).toBeVisible();
    await expectNoAxeViolations(a);
    await shot(a, "clients-empty");
  });

  await test.step("pilot shape: Client A with Brands A1 and A2, Client B with Brand B1", async () => {
    // A saved Client or Brand opens on its own page; going back returns to the list it was added from.
    await submitName(a, "Tambah Client", "Nama Client", "Kopi Lereng");
    await a.goBack();
    await submitName(a, "Tambah Client", "Nama Client", "Glow Lab");
    await a.goto("/clients");
    await a.getByRole("link", { name: /^Kopi Lereng/ }).click();
    await submitName(a, "Tambah Brand", "Nama Brand", "Kopi Pagi");
    await a.goBack();
    await submitName(a, "Tambah Brand", "Nama Brand", "Kopi Senja");
    await a.goBack();
    pilot.a2 = (await openBrand(a, "Kopi Senja")).id;
    await a.goBack();
    ({ id: pilot.a1, path: pilot.a1Page } = await openBrand(a, "Kopi Pagi"));
    await a.goto("/clients");
    await a.getByRole("link", { name: /^Glow Lab/ }).click();
    await submitName(a, "Tambah Brand", "Nama Brand", "Glow Skin");
    await a.goBack();
    ({ id: pilot.b1, path: pilot.b1Page } = await openBrand(a, "Glow Skin"));
    await a.goto("/clients");
    await expect(a.getByRole("link", { name: /^Kopi Lereng\s*2 Brand/ })).toBeVisible();
    await expect(a.getByRole("link", { name: /^Glow Lab\s*1 Brand/ })).toBeVisible();
    await expectNoAxeViolations(a);
    await shot(a, "clients-pilot-shape");
  });

  let editorLink = "";
  let viewerLink = "";
  let glowLink = "";
  await test.step("invite an Editor and a Client Viewer to A1, and an Editor to B1", async () => {
    await a.goto(pilot.a1Page);
    await expect(a.getByRole("heading", { name: "Kopi Pagi", level: 1 })).toBeVisible();
    await expectNoAxeViolations(a);
    editorLink = await invite(a, editorEmail, "Editor");
    viewerLink = await invite(a, viewerEmail, "Client Viewer");
    await expect(a.getByText(viewerEmail)).toBeVisible();
    await expectNoAxeViolations(a);
    await shot(a, "brand-members");
    await a.goto(pilot.b1Page);
    glowLink = await invite(a, glowEditorEmail, "Editor");
  });

  const editor = await acceptAndSignIn(browser, editorLink, editorEmail);
  const viewer = await acceptAndSignIn(browser, viewerLink, viewerEmail);
  const glow = await acceptAndSignIn(browser, glowLink, glowEditorEmail);
  const e = editor.page;
  const v = viewer.page;

  await test.step("Brand B1 holds material of its own, with the same word in its names", async () => {
    const product = await call<{ id: number }>(glow.page, "POST", `/brands/${pilot.b1}/products`, { name: "Rose Serum" });
    const sku = await call<{ id: number }>(glow.page, "POST", `/brands/${pilot.b1}/products/${product.id}/skus`, { name: "Rose Glow" });
    pilot.foreignSkuUrl = `/brands/${pilot.b1}/skus/${sku.id}`;
  });

  await test.step("the Editor builds A1's catalog and imports a SKU reference", async () => {
    await e.goto("/brands");
    await e.getByRole("link", { name: /Kopi Pagi/ }).click();
    await expect(e).toHaveURL(/\/brands\/\d+$/);
    await e.goto(`${e.url()}/products`);
    await e.getByRole("button", { name: "Tambah Product" }).click();
    await e.getByRole("dialog").getByLabel("Nama Product").fill("Rose Lipstick");
    await e.getByRole("dialog").getByRole("button", { name: "Simpan Product" }).click();
    await expect(e.getByRole("dialog")).toBeHidden();
    await e.getByRole("button", { name: "Tambah SKU untuk Rose Lipstick" }).click();
    await e.getByRole("dialog").getByLabel("Nama SKU").fill("Rose 02");
    await e.getByRole("dialog").getByRole("button", { name: "Simpan SKU" }).click();
    await expect(e.getByRole("dialog")).toBeHidden();
    await e.getByRole("link", { name: "Rose 02", exact: true }).click();
    await expect(e.getByRole("heading", { name: "Rose 02", level: 1 })).toBeVisible();
    pilot.skuUrl = new URL(e.url()).pathname;
    await expect(e.getByText("Belum ada referensi")).toBeVisible();
    await expectNoAxeViolations(e);
    await shot(e, "sku-empty");

    for (const file of [png, mp4]) {
      await e.getByRole("button", { name: "Impor referensi" }).click();
      await e.getByRole("dialog").getByLabel("Berkas referensi").setInputFiles(file);
      await e.getByRole("dialog").getByRole("button", { name: "Impor", exact: true }).click();
      await expect(e.getByRole("dialog")).toBeHidden();
    }
    await expect(e.getByText("Versi 2")).toBeVisible();
    const image = e.getByRole("img", { name: /rose-02\.png, versi 1/ });
    await expect.poll(() => image.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(400); // the preview streams through the API
    await expectNoAxeViolations(e);
    await shot(e, "sku-references");
  });

  await test.step("the Client Viewer is limited to the assigned Brand: not the sibling A2, not B1", async () => {
    await expect(v).toHaveURL(/\/dashboard$/);
    await v.getByRole("link", { name: "Brand saya", exact: true }).click();
    await expect(v).toHaveURL(/\/brands$/);
    await expect(v.getByRole("link", { name: /Kopi Pagi/ })).toBeVisible();
    await expect(v.getByRole("link", { name: /Kopi Senja|Glow Skin/ })).toHaveCount(0);
    await expectNoAxeViolations(v);
    await shot(v, "brands-viewer");

    await v.getByRole("link", { name: "Cari", exact: true }).click();
    await v.getByLabel("Nama yang dicari").fill("rose");
    await v.getByRole("button", { name: "Cari", exact: true }).click();
    const results = v.getByRole("link", { name: /Rose/ });
    await expect(results.first()).toBeVisible();
    await expect(results.filter({ hasText: "Glow Skin" })).toHaveCount(0); // B1 has "Rose" material too
    await expect(results.filter({ hasText: "Kopi Pagi" })).not.toHaveCount(0);
    await expectNoAxeViolations(v);
    await shot(v, "search-viewer");
  });

  await test.step("the Client Viewer previews the reference read-only, in a Range request too", async () => {
    await v.goto(pilot.skuUrl);
    await expect(v.getByRole("heading", { name: "Rose 02", level: 1 })).toBeVisible();
    await expect(v.getByText("Versi 2")).toBeVisible();
    await expect(v.getByRole("button", { name: "Impor referensi" })).toHaveCount(0);
    await expect(v.getByText("Anda hanya bisa melihat dan mengunduh referensi SKU ini.")).toBeVisible();
    await expectNoAxeViolations(v);
    await shot(v, "sku-viewer");
    const range = await v.request.get(`/api/v1${pilot.skuUrl}/references/2/preview`, { headers: { Range: "bytes=0-99" } });
    expect(range.status()).toBe(206);
  });

  await test.step("a direct link to B1's SKU shows the same not-found page as a SKU that does not exist", async () => {
    await v.goto(pilot.foreignSkuUrl);
    await expect(v.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
    await expectNoAxeViolations(v);
    await shot(v, "not-found");
    await v.goto(`/brands/${pilot.b1}/skus/999999`);
    await expect(v.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
    const foreign = await v.request.get(`/api/v1${pilot.foreignSkuUrl}`);
    const missing = await v.request.get(`/api/v1/brands/${pilot.b1}/skus/999999`);
    expect([foreign.status(), await foreign.text()]).toEqual([missing.status(), await missing.text()]);
    expect(foreign.status()).toBe(404);
  });

  await test.step("revoke: the Agency Admin takes the role away and the viewer's next request is refused", async () => {
    await a.goto(pilot.a1Page);
    await a.getByRole("button", { name: `Cabut peran Client Viewer dari ${viewerEmail}` }).click();
    await a.getByRole("dialog").getByRole("button", { name: "Cabut peran" }).click();
    await expect(a.getByRole("button", { name: `Cabut peran Client Viewer dari ${viewerEmail}` })).toHaveCount(0);
    await expectNoAxeViolations(a);

    await v.reload();
    await expect(v.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
    await expectNoAxeViolations(v);
    await shot(v, "revoked");
    const range = await v.request.get(`/api/v1${pilot.skuUrl}/references/2/preview`, { headers: { Range: "bytes=100-199" } });
    expect(range.status()).toBe(404);
    await v.goto("/brands");
    await expect(v.getByText("Belum ada Brand")).toBeVisible();
  });

  await admin.context.close();
  await editor.context.close();
  await viewer.context.close();
  await glow.context.close();
});

test("failure states speak Indonesian: expired Invitation, wrong password, rejected upload, forbidden action", async ({ browser }) => {
  test.setTimeout(180_000);
  const admin = await newPerson(browser);
  await signIn(admin.page, adminEmail, password, "/clients");
  await expect(admin.page.getByRole("heading", { name: "Client", exact: true })).toBeVisible();

  await test.step("an expired Invitation says so and offers the way back", async () => {
    await admin.page.goto(pilot.a1Page);
    pilot.expiredLink = await invite(admin.page, lateEmail, "Editor");
    execFileSync("go", ["run", "./internal/testdb/e2edb", "expire-invitations"], { cwd: "..", env: { ...process.env, ...acceptanceEnv } });

    const guest = await newPerson(browser);
    await guest.page.goto(pilot.expiredLink);
    await expect(guest.page.getByRole("heading", { name: "Undangan tidak bisa dipakai" })).toBeVisible();
    await expect(guest.page.getByText("Undangan ini sudah kedaluwarsa. Minta undangan baru kepada pengundang Anda.")).toBeVisible();
    await expectNoAxeViolations(guest.page);
    await shot(guest.page, "invitation-expired");
    await guest.context.close();
  });

  await test.step("a wrong password is refused without saying whether the email exists", async () => {
    const guest = await newPerson(browser);
    await signIn(guest.page, editorEmail, "wrong password!");
    await expect(guest.page.getByRole("alert")).toHaveText("Email atau kata sandi salah. Periksa lagi, lalu masuk kembali.");
    await expectNoAxeViolations(guest.page);
    await shot(guest.page, "login-wrong-password");
    await signIn(guest.page, "tidak-ada@kopi.test", "wrong password!"); // an unknown email gets the very same answer
    await expect(guest.page.getByRole("alert")).toHaveText("Email atau kata sandi salah. Periksa lagi, lalu masuk kembali.");
    await guest.context.close();
  });

  const editor = await newPerson(browser);
  const e = editor.page;
  await signIn(e, editorEmail);
  await expect(e.getByText(editorEmail)).toBeVisible();
  await e.goto(pilot.skuUrl);
  await expect(e.getByRole("heading", { name: "Rose 02", level: 1 })).toBeVisible();

  await test.step("a file that is not a picture is rejected with the reason", async () => {
    await e.getByRole("button", { name: "Impor referensi" }).click();
    const dialog = e.getByRole("dialog");
    await dialog.getByLabel("Berkas referensi").setInputFiles({ name: "catatan.png", mimeType: "image/png", buffer: Buffer.from("this is not a picture") });
    await dialog.getByRole("button", { name: "Impor", exact: true }).click();
    await expect(dialog.getByLabel("Berkas referensi")).toHaveAccessibleDescription(/Jenis berkas tidak didukung/);
    await expectNoAxeViolations(e);
    await shot(e, "import-rejected");
    await e.setViewportSize({ width: 390, height: 844 });
    await expectNoHorizontalOverflow(e);
    await expectNoAxeViolations(e);
    await shot(e, "import-rejected");
    await e.setViewportSize({ width: 1440, height: 900 });
  });

  await test.step("an import the role no longer permits is refused, and the page falls back to the read-only view", async () => {
    // The dialog is still open on the Editor's screen when the Agency Admin changes the Editor into a Client Viewer.
    const dialog = e.getByRole("dialog");
    await dialog.getByLabel("Berkas referensi").setInputFiles(join(fixtures, "rose-02.png"));
    const userId = (await call<{ users: { id: number; email: string }[] }>(admin.page, "GET", "/users")).users.find((u) => u.email === editorEmail)!.id;
    await call(admin.page, "POST", `/brands/${pilot.a1}/assignments`, { email: editorEmail, role: "client_viewer" });
    await call(admin.page, "DELETE", `/brands/${pilot.a1}/assignments/${userId}/editor`);

    await dialog.getByRole("button", { name: "Impor", exact: true }).click();
    await expect(e.getByText("Anda hanya bisa melihat dan mengunduh referensi SKU ini.")).toBeVisible();
    await expect(e.getByRole("button", { name: "Impor referensi" })).toHaveCount(0);
    const list = await e.request.get(`/api/v1${pilot.skuUrl}/references`);
    expect(((await list.json()) as { references: unknown[] }).references).toHaveLength(2); // the refused file was not stored
  });

  await test.step("pages the role may not open show the not-allowed copy, not a blank screen", async () => {
    for (const path of ["/users", "/audit"]) {
      await e.goto(path);
      await expect(e.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
      await expect(e.getByText("Alamat ini tidak ada atau Anda tidak punya akses.")).toBeVisible();
      await expectNoAxeViolations(e);
    }
    await shot(e, "forbidden");
  });

  await admin.context.close();
  await editor.context.close();
});

test("the normal and failure pages fit a 390 px phone", async ({ browser }) => {
  test.setTimeout(120_000);
  const phone = { width: 390, height: 844 };
  const check = async (page: Page, name: string) => {
    await expectNoHorizontalOverflow(page);
    await expectNoAxeViolations(page);
    await shot(page, name);
  };

  const guest = await newPerson(browser, phone);
  await guest.page.goto(pilot.expiredLink);
  await expect(guest.page.getByRole("heading", { name: "Undangan tidak bisa dipakai" })).toBeVisible();
  await check(guest.page, "invitation-expired");
  await signIn(guest.page, editorEmail, "wrong password!");
  await expect(guest.page.getByRole("alert")).toBeVisible();
  await check(guest.page, "login-wrong-password");
  await guest.context.close();

  // The former Editor now holds only Client Viewer on A1, the read-only view a phone user would have.
  const reader = await newPerson(browser, phone);
  await signIn(reader.page, editorEmail, password, "/brands");
  await expect(reader.page.getByRole("link", { name: /Kopi Pagi/ })).toBeVisible();
  await check(reader.page, "brands-viewer");
  await reader.page.goto(pilot.skuUrl);
  await expect(reader.page.getByText("Versi 2")).toBeVisible();
  await check(reader.page, "sku-viewer");
  await reader.page.goto(pilot.foreignSkuUrl);
  await expect(reader.page.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
  await check(reader.page, "not-found");
  await reader.page.goto("/users");
  await expect(reader.page.getByText("Alamat ini tidak ada atau Anda tidak punya akses.")).toBeVisible();
  await check(reader.page, "forbidden");
  await reader.context.close();

  const admin = await newPerson(browser, phone);
  await signIn(admin.page, adminEmail, password, "/clients");
  await expect(admin.page.getByRole("heading", { name: "Client", exact: true })).toBeVisible();
  await check(admin.page, "clients-pilot-shape");
  await admin.page.goto(pilot.a1Page);
  await expect(admin.page.getByRole("heading", { name: "Kopi Pagi", level: 1 })).toBeVisible();
  await check(admin.page, "brand-members");
  await admin.context.close();
});
