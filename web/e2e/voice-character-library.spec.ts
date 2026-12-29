import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { execFileSync } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { characterEnv as serverEnv } from "../playwright.config";

// Runs first in the character group, after character.setup.ts: Brand Katalog exists with its Account Manager and Client Viewer.
const password = "correct horse battery";
const managerEmail = "manager@katalog.test";
const viewerEmail = "viewer@katalog.test";

// Fixtures are rendered with FFmpeg (which CI installs) so no binary is committed.
const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-characters-"));
function ffmpeg(name: string, ...args: string[]) {
  const out = join(fixtures, name);
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", ...args, out]);
  return out;
}
const picture = (name: string, source: string) => ffmpeg(name, "-i", source, "-frames:v", "1");

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t17-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t17-${name}.png`), fullPage: true });
}

async function newPerson(browser: Browser, email: string, viewport = { width: 1440, height: 900 }) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return { context, page };
}

/** From the Brands list to a Library page, through the sidebar's Library group. */
async function openLibrary(page: Page, entry: "Scene" | "Character" | "Voice") {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.getByRole("navigation", { name: "Library" }).getByRole("link", { name: entry, exact: true }).click();
  await expect(page.getByRole("heading", { name: entry, level: 1 })).toBeVisible();
}

async function choose(page: Page, label: string, option: string | RegExp) {
  await page.getByRole("dialog").getByRole("combobox", { name: label }).click();
  await page.getByRole("option", { name: option }).click();
  await expect(page.getByRole("listbox")).toBeHidden();
}

async function lockCharacter(page: Page) {
  await page.getByRole("button", { name: "Kunci Character Version" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Kunci versi" }).click();
}

test("an Account Manager builds a Voice and a Character, passes the five checks and locks the version", async ({ browser }) => {
  test.slow(); // one long journey: two people, a dozen uploads and several axe scans
  const portrait = picture("nadia.png", "testsrc=size=512x640");
  const portraitNew = picture("nadia-new.png", "testsrc2=size=512x640");
  const sideAngle = picture("side.png", "testsrc2=size=400x500");
  const evidence = picture("evidence.png", "testsrc=size=640x360");
  const sceneA = picture("scene-a.png", "testsrc=size=640x360");
  const sceneB = picture("scene-b.png", "testsrc2=size=640x360");
  const wav = ffmpeg("nadia.wav", "-i", "sine=frequency=440:duration=1", "-ar", "8000");
  const mp4 = ffmpeg("lipsync.mp4", "-i", "testsrc=size=320x256:rate=10:duration=2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart");
  const notAPicture = { name: "notes.png", mimeType: "image/png", buffer: Buffer.from("this is not a picture") };
  const manager = await newPerson(browser, managerEmail);
  const m = manager.page;
  let characterUrl = "";

  await test.step("the Library menu lists Character and Voice, and both pages start empty", async () => {
    await openLibrary(m, "Character");
    await expect(m.getByRole("navigation", { name: "Breadcrumb" })).toContainText("Character");
    await expect(m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Character", exact: true })).toHaveAttribute("aria-current", "page");
    await expect(m.getByText("Belum ada Character")).toBeVisible();
    await expectNoAxeViolations(m);
    await shot(m, "character-empty");
    await m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Voice", exact: true }).click();
    await expect(m.getByText("Belum ada Voice")).toBeVisible();
    // Designing a voice comes before adding one by hand.
    await expect(m.getByRole("link", { name: "Desain suara di Character" })).toHaveAttribute("href", /\/brands\/\d+\/characters$/);
    await expectNoAxeViolations(m);
  });

  await test.step("a Voice is created and its Voice Version is saved with preview audio; a wrong file is refused", async () => {
    await m.getByRole("button", { name: "Tambah Voice" }).click();
    await m.getByRole("dialog").getByLabel("Nama Voice").fill("Nadia Indonesia");
    await m.getByRole("dialog").getByRole("button", { name: "Simpan Voice" }).click();
    await expect(m.getByRole("heading", { name: "Nadia Indonesia", level: 2 })).toBeVisible();
    await expect(m.getByText("Belum ada Voice Version.")).toBeVisible();

    await m.getByRole("button", { name: "Simpan Voice Version untuk Nadia Indonesia" }).click();
    const dialog = m.getByRole("dialog");
    await expect(dialog.getByRole("link", { name: "Desain suara di Character" })).toBeVisible();
    await expect(dialog.getByLabel("ElevenLabs voice ID")).toHaveAccessibleDescription(/My Voices.*Copy voice ID/);
    await dialog.getByLabel("ElevenLabs voice ID").fill("Suara Sekar");
    await dialog.getByLabel("Audio pratinjau").setInputFiles(portrait);
    await dialog.getByRole("button", { name: "Simpan Voice Version" }).click();
    await expect(dialog.getByLabel("ElevenLabs voice ID")).toHaveAccessibleDescription(/Isi ElevenLabs voice ID dengan minimal 16 huruf, angka, - atau _/);
    await dialog.getByLabel("ElevenLabs voice ID").fill("21m00Tcm4TlvDq8ikWAM");
    await dialog.getByLabel("Audio pratinjau").setInputFiles(portrait);
    await dialog.getByRole("button", { name: "Simpan Voice Version" }).click();
    await expect(dialog.getByLabel("Audio pratinjau")).toHaveAccessibleDescription(/Jenis berkas tidak didukung. Gunakan audio WAV atau MP3/);
    await dialog.getByLabel("Bahasa").fill("Bahasa Indonesia");
    await dialog.getByLabel("Audio pratinjau").setInputFiles(wav);
    await dialog.getByRole("button", { name: "Simpan Voice Version" }).click();
    await expect(dialog.getByLabel("Bahasa")).toHaveAccessibleDescription(/Isi bahasa dengan kode/);
    await dialog.getByLabel("Bahasa").fill("id-ID");
    await dialog.getByRole("button", { name: "Simpan Voice Version" }).click();
    await expect(dialog).toBeHidden();
    await expect(m.getByText("Versi 1")).toBeVisible();
    await expect(m.getByText("ElevenLabs voice ID 21m00Tcm4TlvDq8ikWAM")).toBeVisible();
    await expect(m.getByText("Terkunci", { exact: true })).toBeVisible();
    await expect(m.getByLabel("Pratinjau Nadia Indonesia, versi 1")).toBeVisible();
    await expectNoAxeViolations(m);
    await shot(m, "voice-versions");
  });

  await test.step("two Scenes exist for the Scene test", async () => {
    await m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Scene", exact: true }).click();
    for (const [name, file] of [["Studio uji A", sceneA], ["Studio uji B", sceneB]] as const) {
      await m.getByRole("button", { name: "Tambah Scene" }).click();
      await m.getByRole("dialog").getByLabel("Nama Scene").fill(name);
      await m.getByRole("dialog").getByLabel("Gambar Scene").setInputFiles(file);
      await m.getByRole("dialog").getByRole("button", { name: "Simpan Scene" }).click();
      await expect(m.getByRole("dialog")).toBeHidden();
      await expect(m.getByRole("listitem").filter({ hasText: name })).toBeVisible();
    }
  });

  await test.step("a Character is created with its persona and master portrait; a bad file or name is refused", async () => {
    await m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Character", exact: true }).click();
    await m.getByRole("button", { name: "Tambah Character" }).click();
    const dialog = m.getByRole("dialog");
    await dialog.getByLabel("Potret master").setInputFiles(portrait);
    await dialog.getByRole("button", { name: "Simpan Character" }).click();
    await expect(dialog.getByLabel("Nama Character")).toHaveAccessibleDescription(/Isi nama Character/);

    await dialog.getByLabel("Nama Character").fill("Nadia");
    await dialog.getByLabel("Persona").fill("Perempuan 28 tahun, ramah, bicara santai.");
    await dialog.getByLabel("Potret master").setInputFiles(notAPicture);
    // The question has no preselected answer, and a real person needs a note.
    await dialog.getByRole("button", { name: "Simpan Character" }).click();
    await expect(dialog.getByRole("radiogroup", { name: "Apakah potret ini menampilkan orang asli?" })).toHaveAccessibleDescription(/Pilih Ya atau Tidak/);
    await dialog.getByRole("radio", { name: "Ya" }).check();
    await dialog.getByRole("button", { name: "Simpan Character" }).click();
    await expect(dialog.getByLabel("Catatan lisensi atau persetujuan")).toHaveAccessibleDescription(/Isi catatan lisensi atau persetujuan/);
    await dialog.getByLabel("Catatan lisensi atau persetujuan").fill("Model release #7, fictitious sample");
    await dialog.getByRole("button", { name: "Simpan Character" }).click();
    await expect(dialog.getByLabel("Potret master")).toHaveAccessibleDescription(/Jenis berkas tidak didukung/);
    await dialog.getByLabel("Potret master").setInputFiles(portrait);
    await dialog.getByRole("button", { name: "Simpan Character" }).click();
    await expect(dialog).toBeHidden();
    const card = m.getByRole("listitem").filter({ hasText: "Nadia" });
    await expect(card.getByText("Draf")).toBeVisible();
    await expect(card.getByText("0 dari 5 pemeriksaan tercatat")).toBeVisible();
    const image = m.getByRole("img", { name: "Potret master Nadia" });
    await expect.poll(() => image.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(512);

    // The portrait is optional: a draft without one shows a placeholder and says how to get one.
    await m.getByRole("button", { name: "Tambah Character" }).click();
    await dialog.getByLabel("Nama Character").fill("Laras");
    await dialog.getByRole("button", { name: "Simpan Character" }).click();
    await expect(dialog).toBeHidden();
    const bare = m.getByRole("listitem").filter({ hasText: "Laras" });
    await expect(bare.getByText("Belum ada potret master")).toBeVisible();
    await expectNoAxeViolations(m);
    await shot(m, "character-gallery");
    await bare.getByRole("link", { name: "Buka Laras" }).click();
    await expect(m.getByRole("button", { name: "Unggah potret master" })).toBeVisible();
    await expectNoAxeViolations(m);
    await m.getByRole("link", { name: "Character", exact: true }).first().click();
    await card.getByRole("link", { name: "Buka Nadia" }).click();
    await expect(m.getByRole("heading", { name: "Nadia", level: 1 })).toBeVisible();
    characterUrl = m.url();
    await expect(m.getByRole("navigation", { name: "Breadcrumb" })).toContainText("Character");
  });

  await test.step("locking early is refused with each missing check in Indonesian", async () => {
    await lockCharacter(m);
    const alert = m.getByRole("alert").filter({ hasText: "Belum bisa dikunci" });
    for (const line of [
      "Subjek belum diisi.",
      "Kata ganti belum dipilih.",
      "Tekstur kulit realistis belum dicatat.",
      "Sudut referensi belum dicatat.",
      "Uji di sedikitnya dua Scene berbeda belum dicatat.",
      "Voice Version yang tersimpan belum dicatat.",
      "Uji lip-sync belum dicatat.",
    ]) {
      await expect(alert.getByText(line)).toBeVisible();
    }
    await expectNoAxeViolations(m);
    await shot(m, "character-gate-refused");
  });

  await test.step("the subject, pronouns and physical description are set on the draft", async () => {
    const identity = m.getByRole("region", { name: "Identitas untuk prompt" });
    await expect(identity.getByText("Belum diisi").first()).toBeVisible();
    await m.getByRole("button", { name: "Ubah identitas" }).click();
    const dialog = m.getByRole("dialog");
    await dialog.getByLabel("Subjek").fill("woman");
    await choose(m, "Kata ganti", "she/her");
    await expect(m.getByRole("listbox")).toBeHidden();
    await dialog.getByLabel("Deskripsi fisik").fill("Late 20s, warm olive skin, shoulder-length dark brown hair.");
    await expectNoAxeViolations(m);
    await dialog.getByRole("button", { name: "Simpan identitas" }).click();
    await expect(dialog).toBeHidden();
    for (const value of ["woman", "she/her", "Late 20s, warm olive skin, shoulder-length dark brown hair."]) {
      await expect(identity.getByText(value, { exact: true })).toBeVisible();
    }
    // The filled prompts stay folded until someone needs one.
    const prompts = m.getByRole("region", { name: "Prompt Template SOP" });
    const fold = prompts.getByRole("button", { name: /^Prompt siap disalin \(\d+\)$/ });
    await expect(prompts.getByRole("button", { name: /^Salin prompt/ })).toHaveCount(0);
    await fold.click();
    await expect(prompts.getByRole("button", { name: /^Salin prompt/ }).first()).toBeVisible();
    await expectNoAxeViolations(m);
    await fold.click();
    await shot(m, "character-identity");
  });

  await test.step("the master portrait is replaced and an angle is added to the draft", async () => {
    await expect(m.getByText("Model release #7, fictitious sample")).toBeVisible();
    await m.getByRole("button", { name: "Ganti potret master" }).click();
    await m.getByRole("dialog").getByLabel("Potret master").setInputFiles(portraitNew);
    await m.getByRole("dialog").getByRole("radio", { name: "Tidak" }).check();
    await m.getByRole("dialog").getByRole("button", { name: "Simpan potret" }).click();
    await expect(m.getByRole("dialog")).toBeHidden();
    await m.getByRole("button", { name: "Tambah sudut" }).click();
    await m.getByRole("dialog").getByLabel("Sudut referensi").setInputFiles(sideAngle);
    await m.getByRole("dialog").getByRole("button", { name: "Simpan sudut" }).click();
    await expect(m.getByRole("dialog")).toBeHidden();
    await expect(m.getByRole("img", { name: /Sudut referensi Nadia: side\.png/ })).toBeVisible();
    await expect(m.getByRole("img", { name: "Potret master Nadia" })).toHaveCount(1);
    await expect(m.getByText("Model release #7, fictitious sample")).toBeHidden(); // the new photo has its own answer
  });

  await test.step("each check is recorded with its evidence and the person who recorded it", async () => {
    for (const [title, file] of [["Tekstur kulit realistis", evidence], ["Sudut referensi", evidence]] as const) {
      await m.getByRole("button", { name: `Catat ${title}`, exact: true }).click();
      await m.getByRole("dialog").getByLabel("Berkas bukti").setInputFiles(file);
      await m.getByRole("dialog").getByRole("button", { name: "Catat pemeriksaan" }).click();
      await expect(m.getByRole("dialog")).toBeHidden();
      await expect(m.getByRole("button", { name: `Catat ulang ${title}` })).toBeVisible();
    }
    await expect(m.getByText("dicatat oleh manager@katalog.test").first()).toBeVisible();

    for (const [i, scene] of ["Studio uji A", "Studio uji B"].entries()) {
      await m.getByRole("button", { name: /(Catat|Catat ulang) Uji di dua Scene berbeda/ }).click();
      const picker = m.getByRole("dialog").getByRole("combobox", { name: "Scene yang diuji" });
      // The second test finds an untested Scene already chosen: which one depends on the Scenes other specs of this group added.
      if (i === 1) await expect(picker).toContainText(/Studio uji B|Dapur pagi/);
      await choose(m, "Scene yang diuji", scene);
      await expect(picker).toContainText(scene);
      await m.getByRole("dialog").getByLabel("Berkas bukti").setInputFiles(evidence);
      await m.getByRole("dialog").getByRole("button", { name: "Catat pemeriksaan" }).click();
      await expect(m.getByRole("dialog")).toBeHidden();
      await expect(m.getByText(`${i + 1} dari 2 Scene`)).toBeVisible();
    }

    await m.getByRole("button", { name: "Catat Voice Version tersimpan" }).click();
    await choose(m, "Voice Version", /Nadia Indonesia, versi 1 \(id-ID\)/);
    await m.getByRole("dialog").getByRole("button", { name: "Catat pemeriksaan" }).click();
    await expect(m.getByRole("dialog")).toBeHidden();

    await m.getByRole("button", { name: "Catat Uji lip-sync" }).click();
    await m.getByRole("dialog").getByLabel("Berkas bukti").setInputFiles(mp4);
    await m.getByRole("dialog").getByRole("button", { name: "Catat pemeriksaan" }).click();
    await expect(m.getByRole("dialog")).toBeHidden();
    await expect(m.getByText("Tercatat", { exact: true })).toHaveCount(4);
    await expectNoAxeViolations(m);
    await shot(m, "character-gate-complete");
  });

  await test.step("with all five checks the version locks and becomes read-only", async () => {
    // The lock asks first; stepping back changes nothing.
    await m.getByRole("button", { name: "Kunci Character Version" }).click();
    const confirm = m.getByRole("dialog", { name: "Kunci Character Version 1?" });
    await expect(confirm).toContainText("tidak bisa diubah lagi");
    await expectNoAxeViolations(m);
    await shot(m, "character-lock-confirm");
    await confirm.getByRole("button", { name: "Batal" }).click();
    await expect(confirm).toBeHidden();
    await expect(m.getByText("Versi 1, draf")).toBeVisible();
    await lockCharacter(m);
    await expect(m.getByText("Versi 1 terkunci").first()).toBeVisible();
    await expect(m.getByText("Versi yang terkunci tidak bisa diubah lagi.")).toBeVisible();
    for (const name of [/Kunci Character Version/, /Ubah identitas/, /Ganti potret master/, /Tambah sudut/, /^Catat/]) {
      await expect(m.getByRole("button", { name })).toHaveCount(0);
    }
    await expectNoAxeViolations(m);
    await shot(m, "character-locked");
    await expectNoHorizontalOverflow(m);
  });

  await test.step("a Usage Grant names its Voice, not its id", async () => {
    await m.getByRole("navigation", { name: "Klaim & izin" }).getByRole("link", { name: "Izin pakai" }).click();
    await m.getByRole("button", { name: "Catat izin pakai" }).click();
    const dialog = m.getByRole("dialog");
    await dialog.getByRole("radio", { name: "Voice (suara)" }).click();
    await dialog.getByLabel("Nama Voice").click();
    await expect(m.getByRole("option", { name: "Nadia Indonesia" })).toHaveCount(0); // the Brand's own Voice needs no grant
    await m.getByRole("option", { name: "Suara Agency" }).click(); // made by character.setup.ts
    await expect(m.getByRole("listbox")).toBeHidden();
    await dialog.getByLabel("Lingkup izin").fill("Iklan skincare");
    await dialog.getByLabel("Berlaku mulai").fill("2020-01-01T00:00");
    await dialog.getByLabel("Berlaku sampai").fill("2099-01-01T00:00");
    await dialog.getByRole("button", { name: "Simpan izin pakai" }).click();
    await expect(dialog).toBeHidden();
    const grant = m.getByRole("listitem").filter({ hasText: "Suara Agency" }).first();
    await expect(grant).toContainText("Voice (suara)");
    await expect(grant).toContainText("Berlaku 1 Jan 2020 sampai 1 Jan 2099");
    await expect(grant).not.toContainText(/#\d|\d{2}\.\d{2}/); // no id, no clock time
    await expect(grant.getByRole("button", { name: "Cabut izin Voice (suara) Suara Agency" })).toBeVisible();
    await expectNoAxeViolations(m);
    await shot(m, "grants-light");
  });

  await test.step("a Client Viewer reads the Library but has no change control", async () => {
    const viewer = await newPerson(browser, viewerEmail);
    const v = viewer.page;
    await openLibrary(v, "Character");
    await expect(v.getByText("Anda hanya bisa melihat Character milik Brand Katalog.")).toBeVisible();
    await expect(v.getByRole("button", { name: "Tambah Character" })).toHaveCount(0);
    await v.goto(characterUrl);
    await expect(v.getByText("Versi 1 terkunci").first()).toBeVisible();
    await expect(v.getByRole("button", { name: /Catat|Kunci|Ganti|Tambah|Ubah/ })).toHaveCount(0);
    // A Client role sees who the Character is, never the physical description.
    await expect(v.getByText("woman", { exact: true })).toBeVisible();
    await expect(v.getByText("Deskripsi fisik")).toHaveCount(0);
    await expect(v.getByText(/warm olive skin/)).toHaveCount(0);
    // Nor the gate evidence, nor who recorded and locked it.
    await expect(v.getByRole("region", { name: "Pemeriksaan sebelum dikunci" })).toHaveCount(0);
    await expect(v.getByRole("main")).not.toContainText(managerEmail);
    await expectNoAxeViolations(v);
    await v.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Voice", exact: true }).click();
    await expect(v.getByText("Anda hanya bisa melihat Voice milik Brand Katalog.")).toBeVisible();
    await expect(v.getByRole("button", { name: /Tambah Voice|Simpan Voice Version/ })).toHaveCount(0);
    await viewer.context.close();
  });

  await manager.context.close();
});

test("the Character and Voice pages fit a phone and stay accessible in the dark theme", async ({ browser }) => {
  const phone = await newPerson(browser, managerEmail, { width: 390, height: 844 });
  const p = phone.page;
  await p.emulateMedia({ colorScheme: "dark" });
  await p.goto("/brands");
  await p.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(p).toHaveURL(/\/brands\/\d+$/);
  const brandHome = p.url();
  for (const [path, heading] of [["characters", "Character"], ["voices", "Voice"]] as const) {
    await p.goto(`${brandHome}/${path}`);
    await expect(p.getByRole("heading", { name: heading, level: 1 })).toBeVisible();
    await expectNoHorizontalOverflow(p);
    await expectNoAxeViolations(p);
    await shot(p, `${path}-phone`);
  }
  await p.goto(`${brandHome}/characters`);
  await p.getByRole("link", { name: "Buka Nadia" }).click();
  await expect(p.getByRole("heading", { name: "Nadia", level: 1 })).toBeVisible();
  await expectNoHorizontalOverflow(p);
  await expectNoAxeViolations(p);
  await shot(p, "character-phone");
  await phone.context.close();
});
