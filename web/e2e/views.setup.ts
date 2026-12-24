import { expect, test as setup } from "@playwright/test";

import { seedEnv } from "../playwright.config";
import { call, finishedVideo, lockedAd, produce, recordAccount, seedKatalog, serumRose, signIn } from "./seed";

// What the production and video groups leave for the views and unsaved groups: Brand Katalog with its people, its two accounts recorded by
// hand, the Campaign and the Ad "Serum Rose lembap 14 hari" with Variants 1 and 2 locked and produced and Variant 3 a draft. Variant 1
// has a passed Selected Take per Shot, its assembled Video Version, and a newer one that passed Final Video QC, with its packages.
// The Brand Approver is invited by this group's specs.
setup("Brand Katalog has the produced Ad and Video Versions of Variant 1, one with packages", async ({ browser }) => {
  setup.setTimeout(180_000);
  const env = seedEnv(setup.info().project.name);
  const k = await seedKatalog(browser, env, [
    ["manager@katalog.test", "account_manager"],
    ["viewer@katalog.test", "client_viewer"],
    ["editor@katalog.test", "editor"],
    ["qc@katalog.test", "qc_reviewer"],
  ]);
  await recordAccount(k, "instagram", "lumbung.oat");
  await recordAccount(k, "tiktok", "lumbung.oat");
  const editor = await signIn(browser, env, "editor@katalog.test");
  const qc = await signIn(browser, env, "qc@katalog.test");
  const versions = await lockedAd(editor, k.brandId, await serumRose(k));
  await produce(editor, qc, k.brandId, versions);

  type Version = { shots: { id: number; audioMode: string }[]; production: { takes: { id: number; shotId: number; kind: string }[] }; video?: { versions: unknown[]; assembling: boolean } };
  const path = `/brands/${k.brandId}/storyboard-versions/${versions[0]}`;
  const { shots, production } = await call<Version>(editor, "GET", path);
  for (const shot of shots) {
    const take = production.takes.find((t) => t.shotId === shot.id && t.kind === "video")!;
    const aspects = ["identity", "anatomy", "contact", "sku_colour_logo", "claims", "rights", ...(shot.audioMode === "talking" ? ["lip_sync"] : [])];
    await call(qc, "POST", `/brands/${k.brandId}/takes/${take.id}/review`, { data: { aspects: Object.fromEntries(aspects.map((a) => [a, "PASS"])), notes: "" } });
    await call(editor, "PUT", `/brands/${k.brandId}/shots/${shot.id}/selected-take`, { data: { takeId: take.id, storyboardVersionIds: [versions[0]] } });
  }
  const assembled = async () => {
    const { video } = await call<Version>(editor, "GET", path);
    return !!video?.versions.length && !video.assembling;
  };
  await expect.poll(assembled, { timeout: 120_000 }).toBe(true);
  await finishedVideo(editor, qc, k.brandId, versions[0]!);
});
