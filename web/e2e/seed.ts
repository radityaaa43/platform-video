import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { expect, type Browser, type Page } from "@playwright/test";

import type { serverEnv } from "../playwright.config";
import { passKeyframes } from "./keyframes";

// The shared setup of the groups (e2e/<seed>.setup.ts): it makes over the API what a group's specs expect earlier
// specs of the chain to have made, with the same names, so each group starts from an empty database.
type Env = typeof serverEnv;
export const password = "correct horse battery";
export const adminEmail = "admin@agency.test";

/** A person signed in through the API, with the browser context the cookie lives in. */
export type Person = { page: Page; csrf: string; env: Env };

/** Runs the bootstrap command as an operator would, then accepts the Invitation it prints. */
export async function bootstrapAdmin(browser: Browser, env: Env) {
  const out = execFileSync("go", ["run", "./cmd/api", "bootstrap-admin", "-email", adminEmail], { cwd: "..", env: { ...process.env, ...env }, encoding: "utf8" });
  const link = out.match(/^http\S+\/invitation#[\w-]+$/m)?.[0];
  if (!link) throw new Error(`no Invitation link in bootstrap output:\n${out}`);
  await accept(browser, env, link);
}

async function accept(browser: Browser, env: Env, link: string) {
  const context = await browser.newContext({ baseURL: env.PUBLIC_URL });
  const res = await context.request.post("/api/v1/invitations/accept", { data: { token: link.split("#")[1], password }, headers: { Origin: env.PUBLIC_URL } });
  expect(res.status(), `accept ${link}`).toBe(204);
  await context.close();
}

export async function signIn(browser: Browser, env: Env, email: string): Promise<Person> {
  const context = await browser.newContext({ baseURL: env.PUBLIC_URL, locale: "id-ID" });
  const res = await context.request.post("/api/v1/session", { data: { email, password }, headers: { Origin: env.PUBLIC_URL } });
  expect(res.status(), `sign in ${email}`).toBe(200);
  return { page: await context.newPage(), csrf: ((await res.json()) as { csrfToken: string }).csrfToken, env };
}

type File = { name: string; mimeType: string; buffer: Buffer };

/** Brings every Publication Intent scheduled within ten minutes forward to now, so a spec sees the Publisher act without waiting out the clock. */
export const makeDue = (env: Env) => execFileSync("go", ["run", "./internal/testdb/e2edb", "make-due"], { cwd: "..", env: { ...process.env, ...env } });

/** Calls the JSON API as `p`; `multipart` sends its text fields before its file, as the API asks. */
export async function call<T = unknown>(p: Person, method: string, path: string, body?: { data?: unknown; multipart?: Record<string, string | number | File> }): Promise<T> {
  const res = await p.page.request.fetch(`/api/v1${path}`, {
    method,
    data: body?.data,
    multipart: body?.multipart as Record<string, string | number | File> | undefined,
    headers: { Origin: p.env.PUBLIC_URL, "X-CSRF-Token": p.csrf },
  });
  expect(res.status(), `${method} ${path}: ${await res.text()}`).toBeLessThan(300);
  return res.status() === 204 ? (undefined as T) : ((await res.json()) as T);
}

/** The Agency Admin invites `email` to the Brand in `role`; the person accepts with the shared password. */
export async function invite(browser: Browser, admin: Person, brandId: number, email: string, role: string) {
  const { link } = await call<{ link: string }>(admin, "POST", `/brands/${brandId}/invitations`, { data: { email, role } });
  await accept(browser, admin.env, link);
}

// Fixtures are rendered with FFmpeg (which CI installs) so no binary is committed.
const fixtures = mkdtempSync(join(tmpdir(), "platform-e2e-seed-"));
function ffmpeg(name: string, mimeType: string, ...args: string[]): File {
  const out = join(fixtures, name);
  execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", ...args, out]);
  return { name, mimeType, buffer: readFileSync(out) };
}
export const picture = (name: string, source: string) => ffmpeg(name, "image/png", "-i", source, "-frames:v", "1");
export const tone = (name: string) => ffmpeg(name, "audio/wav", "-i", "sine=frequency=440:duration=1", "-ar", "8000");
const clip = (name: string) =>
  ffmpeg(name, "video/mp4", "-i", "testsrc=size=320x256:rate=10:duration=2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart");

/** Client "Mitra Katalog" with Brand Katalog; answers the Brand's id. */
export async function katalogBrand(admin: Person) {
  const client = await call<{ id: number }>(admin, "POST", "/clients", { data: { name: "Mitra Katalog" } });
  return (await call<{ id: number }>(admin, "POST", `/clients/${client.id}/brands`, { data: { name: "Brand Katalog" } })).id;
}

export type Katalog = { brandId: number; admin: Person; manager: Person; skuId: number; characterVersionId: number };

/**
 * Brand Katalog as the library specs leave it (products-skus, rights, sku-references, voice-character-library): the
 * Agency Admin (Editor on it), Client "Mitra Katalog", the given people, the SKU "Rose Lipstick / Rose 02" with the
 * reference rose-02.png, the Voice "Nadia Indonesia" and the Character "Nadia" with version 1 locked.
 */
export async function seedKatalog(browser: Browser, env: Env, people: [email: string, role: string][]): Promise<Katalog> {
  await bootstrapAdmin(browser, env);
  const admin = await signIn(browser, env, adminEmail);
  const brandId = await katalogBrand(admin);
  for (const [email, role] of people) await invite(browser, admin, brandId, email, role);
  await call(admin, "POST", `/brands/${brandId}/assignments`, { data: { email: adminEmail, role: "editor" } });

  const manager = await signIn(browser, env, "manager@katalog.test");
  const skuId = await roseLipstick(manager, brandId);

  const scenes: number[] = [];
  for (const [name, source] of [["Studio uji A", "testsrc"], ["Studio uji B", "testsrc2"]] as const) {
    const scene = await call<{ id: number }>(manager, "POST", `/brands/${brandId}/scenes`, { multipart: { name, file: picture(`${source}.png`, `${source}=size=640x360`) } });
    scenes.push(scene.id);
  }
  const voice = await call<{ id: number }>(manager, "POST", `/brands/${brandId}/voices`, { data: { name: "Nadia Indonesia" } });
  const voiceVersion = await call<{ id: number }>(manager, "POST", `/brands/${brandId}/voices/${voice.id}/versions`, {
    multipart: { language: "id-ID", providerVoiceId: "21m00Tcm4TlvDq8ikWAM", file: tone("nadia.wav") },
  });

  const character = await call<{ id: number }>(manager, "POST", `/brands/${brandId}/characters`, {
    multipart: { name: "Nadia", persona: "Perempuan 28 tahun, ramah, bicara santai.", realPerson: "no", file: picture("nadia.png", "testsrc=size=512x640") },
  });
  const version = `/brands/${brandId}/characters/${character.id}/versions/1`;
  await call(manager, "PUT", version, { data: { subject: "woman", pronouns: "she_her", physicalDescription: "Late 20s, warm olive skin, shoulder-length dark brown hair." } });
  await call(manager, "POST", `${version}/images`, { multipart: { kind: "angle", file: picture("side.png", "testsrc2=size=400x500") } });
  const evidence = picture("evidence.png", "testsrc=size=640x360");
  for (const check of ["skin_texture", "reference_angles"]) await call(manager, "POST", `${version}/checks/${check}`, { multipart: { file: evidence } });
  for (const sceneId of scenes) await call(manager, "POST", `${version}/checks/scene_test`, { multipart: { sceneId, file: evidence } });
  await call(manager, "POST", `${version}/checks/voice_version`, { data: { voiceVersionId: voiceVersion.id } });
  await call(manager, "POST", `${version}/checks/lip_sync`, { multipart: { file: clip("lipsync.mp4") } });
  const locked = await call<{ id: number }>(manager, "POST", `${version}/lock`);
  return { brandId, admin, manager, skuId, characterVersionId: locked.id };
}

/** The Product "Rose Lipstick" with the SKU "Rose 02" and its reference rose-02.png, made by `p`; answers the SKU id. */
async function roseLipstick(p: Person, brandId: number) {
  const product = await call<{ id: number }>(p, "POST", `/brands/${brandId}/products`, { data: { name: "Rose Lipstick" } });
  const sku = await call<{ id: number }>(p, "POST", `/brands/${brandId}/products/${product.id}/skus`, { data: { name: "Rose 02" } });
  await call(p, "POST", `/brands/${brandId}/skus/${sku.id}/references`, { multipart: { file: picture("rose-02.png", "testsrc=size=400x300") } });
  return sku.id;
}

/**
 * For a group whose Agency Admin already exists: Client "Mitra Katalog" with Brand Katalog, its Editor
 * editor@katalog.test and Rose Lipstick / Rose 02 with rose-02.png.
 */
export async function seedKatalogEditor(browser: Browser, env: Env) {
  const admin = await signIn(browser, env, adminEmail);
  const brandId = await katalogBrand(admin);
  await invite(browser, admin, brandId, "editor@katalog.test", "editor");
  await roseLipstick(await signIn(browser, env, "editor@katalog.test"), brandId);
}

/** Records a Brand account by hand, as the Account Manager does on the Brand settings page. */
export const recordAccount = (k: Katalog, channel: "instagram" | "tiktok", handle: string) =>
  call(k.manager, "POST", `/brands/${k.brandId}/accounts`, { data: { channel, handle, mode: "manual" } });

/** The Approved Claim "Kulit terasa lembap 24 jam" for the whole Brand; answers its id. */
export const approvedClaim = async (k: Katalog) =>
  (
    await call<{ id: number }>(k.manager, "POST", `/brands/${k.brandId}/claims`, {
      data: { text: "Kulit terasa lembap 24 jam", sources: ["Dokumen uji BPOM 2026"], scope: { kind: "brand", productIds: [], skuIds: [] }, validFrom: "2026-01-01T00:00:00Z", validUntil: "2030-01-01T00:00:00Z" },
    })
  ).id;

/** The Campaign "Peluncuran Serum Rose" as workflow-campaign.spec.ts edits it; answers its id. */
export async function serumRose(k: Katalog) {
  const { id } = await call<{ id: number }>(k.manager, "POST", `/brands/${k.brandId}/campaigns`, {
    data: {
      name: "Peluncuran Serum Rose",
      goal: "Perkenalkan serum Rose ke pembeli baru",
      audience: "Perempuan 25-34 tahun di kota besar",
      channels: ["instagram", "tiktok"],
      targetDurationSeconds: 30,
      language: "id",
      tone: "Hangat dan jujur",
      cta: "Beli sekarang di toko resmi",
      deadline: "2027-01-31",
      deliverableTarget: 8,
      defaultCharacterVersionId: k.characterVersionId,
      skuIds: [k.skuId],
    },
  });
  return id;
}

type Shot = {
  id: number; version: number; role: string; framing: string; audioMode: string; productionRoute: string; routeChosen: boolean; productState: string | null;
  sku: { id: number } | null; scene: { versionId: number } | null; sourceAssets: { id: number }[]; claims: { id: number }[];
};
type Version = { shots: Shot[]; options: { skus: { id: number; assets: { id: number }[] }[] }; production?: { pending: boolean; takes: { shotId: number; kind: string }[] } };

/**
 * The Ad "Serum Rose lembap 14 hari" of the Campaign as workflow-storyboards-lock.spec.ts leaves it: `editor` writes every
 * Shot of Variant 1 (6 seconds each, the SKU's reference file) and locks it, gives Variant 2 its own hook and CTA and locks
 * it; Variant 3 stays a draft. Answers the Storyboard Version ids of Variants 1 and 2.
 */
export async function lockedAd(editor: Person, brandId: number, campaignId: number) {
  const { ad } = await call<{ ad: { variants: { storyboardVersionId: number }[] } }>(editor, "POST", `/brands/${brandId}/campaigns/${campaignId}/ads`, {
    data: { coreMessage: "Serum Rose lembap 14 hari", mode: "manual", variants: 3 },
  });
  const lock = async (versionId: number, write: Record<string, [action: string, dialogue: string]>) => {
    const path = `/brands/${brandId}/storyboard-versions/${versionId}`;
    const { shots, options } = await call<Version>(editor, "GET", path);
    const sku = options.skus[0]!;
    for (const s of shots.filter((s) => write[s.role])) {
      const [action, dialogue] = write[s.role]!;
      await call(editor, "PUT", `${path}/shots/${s.id}`, {
        data: {
          baseVersion: s.version, durationSeconds: 6, framing: s.framing, action, dialogue, audioMode: s.audioMode, productionRoute: s.routeChosen ? s.productionRoute : "",
          skuId: s.sku?.id ?? sku.id, skuAssetId: sku.assets[0]!.id, sceneVersionId: s.scene?.versionId ?? null,
          sourceAssetIds: s.sourceAssets.map((a) => a.id), claimIds: s.claims.map((c) => c.id), productState: s.productState,
        },
      });
    }
    await call(editor, "POST", `${path}/lock`);
    return versionId;
  };
  const [v1, v2] = ad.variants.map((v) => v.storyboardVersionId) as [number, number];
  return [
    await lock(v1, {
      hook: ["Presenter menyapa", "Kulit kering lagi?"],
      product_reveal: ["Produk muncul di meja", "Kenalkan serum Rose."], // the three middle Shots are shared by every Variant
      demonstration: ["Serum diteteskan ke telapak", "Teteskan dua kali."],
      result_detail: ["Pipi tampak lembap", "Lembap sampai malam."],
      cta: ["Presenter menunjuk tautan", "Coba sekarang."],
    }),
    await lock(v2, { hook: ["Presenter menyapa", "Pori-pori terlihat besar?"], cta: ["Presenter menunjuk tautan", "Pesan hari ini."] }),
  ];
}

/** The QC Reviewer `qc` passes the 14 keyframe stills of the locked Ad, then every Shot of both versions has a video Take and nothing is pending. */
export async function produce(editor: Person, qc: Person, brandId: number, versionIds: number[]) {
  await qc.page.goto("/"); // passKeyframes takes the Origin from the page
  await passKeyframes(qc.page, 14);
  await expect
    .poll(
      async () => {
        for (const id of versionIds) {
          const { shots, production } = await call<Version>(editor, "GET", `/brands/${brandId}/storyboard-versions/${id}`);
          if (production?.pending !== false || !shots.every((s) => production.takes.some((t) => t.shotId === s.id && t.kind === "video"))) return false;
        }
        return true;
      },
      { timeout: 120_000 },
    )
    .toBe(true);
}

/** `editor` finishes a Video Version of `versionId` outside the platform and `qc` passes it in Final Video QC, so it gets a draft package per account. */
export async function finishedVideo(editor: Person, qc: Person, brandId: number, versionId: number, claimIds: number[] = []) {
  const { id } = await call<{ id: number }>(editor, "POST", `/brands/${brandId}/storyboard-versions/${versionId}/external-finishes`, {
    multipart: { assets: "[]", claimIds: JSON.stringify(claimIds), file: clip("finishing.mp4") },
  });
  const aspects = Object.fromEntries(["continuity", "audio", "subtitles", "cta", "ai_disclosure", "claims", "export_spec"].map((a) => [a, "PASS"]));
  await call(qc, "POST", `/brands/${brandId}/video-versions/${id}/review`, { data: { aspects, notes: "Sesuai deklarasi" } });
}

/**
 * Opens a Takedown Task for every live Post of Brand Katalog that has none, as the live-post sweep does when an Approved
 * Claim is revoked (workflow-zzz-acceptance.spec.ts revokes one; it runs in another group).
 */
export async function openTakedownTasks(browser: Browser, env: Env) {
  const admin = await signIn(browser, env, adminEmail);
  const { brands } = await call<{ brands: { id: number; name: string }[] }>(admin, "GET", "/brands");
  const brandId = brands.find((b) => b.name === "Brand Katalog")!.id;
  const { intents } = await call<{ intents: { id: number; status: string; takedownTasks: unknown[] }[] }>(admin, "GET", `/brands/${brandId}/publication-intents`);
  for (const intent of intents.filter((i) => i.status === "published" && i.takedownTasks.length === 0)) {
    await call(admin, "POST", `/brands/${brandId}/publication-intents/${intent.id}/takedown-tasks`);
  }
}
