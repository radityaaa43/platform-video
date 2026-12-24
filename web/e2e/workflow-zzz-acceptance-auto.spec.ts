import { expect, test } from "@playwright/test";

import { managerEmail, editorEmail, reviewerEmail, approverEmail, screens, inspect, newPerson, katalogId, setMandate, openCampaigns, createCampaign, draftWithAI, openStoryboard, lockGaps, lock, openTab, videoSection, waiting, openApprovals, openPublication, intentRow } from "./acceptance";

// The journey-auto group, after journey.setup.ts: flow 2 of the acceptance gate (workflow-zzz-acceptance.spec.ts holds flow 1). Brand Katalog's
// mandate waives Approval and human QC and turns Auto Publication on. Providers, Instagram and TikTok are the development fakes; nothing is live.
const run = Date.now().toString(36);
const flow = { campaign: `Peluncuran Otomatis ${run}`, message: `Serum Rose lembap, alur dua ${run}` };

test("flow 2: on a waived Brand with Auto Publication nobody reviews, approves or schedules; the packages reach sent and upload-ready", async ({ browser }) => {
  test.setTimeout(420_000);
  const manager = await newPerson(browser, managerEmail);
  await setMandate(manager, { waived: true, autoPublication: true });
  await createCampaign(manager, flow.campaign);

  // The Editor drafts one Variant with AI, which already meets the 30 second target, and locks. That is the last
  // time a person touches production: Automated QC passes the Takes, selects them and passes the Video Version.
  const e = await newPerson(browser, editorEmail);
  await draftWithAI(e, flow.campaign, flow.message, 1);
  await expect(lockGaps(e)).toContainText("7 dari 7 selesai");
  await lock(e);
  await inspect(e, "f2-locked");
  // The page keeps polling through production, assembly and Automated QC, so the Editor never reloads to see the Video Version.
  await openTab(e, "Video");
  await expect(videoSection(e).locator("video")).toBeVisible({ timeout: 240_000 });
  await expect(videoSection(e).getByText("Versi 1, terbaru")).toBeVisible();
  await expect(videoSection(e)).toContainText("Automated QC", { timeout: 30_000 });
  await inspect(e, "f2-video-version");

  // Nobody presses "Ajukan": with Approval waived and Auto Publication on, the platform submits each package once its caption is drafted.
  await openTab(e, "Paket posting");
  const ig = e.getByRole("region", { name: "Instagram @brand.instagram" });
  const tt = e.getByRole("region", { name: "TikTok @lumbung.oat" });
  await expect(e.getByRole("status").filter({ hasText: "Terbitkan otomatis aktif" })).toBeVisible();
  await expect(e.getByRole("status").filter({ hasText: "Paket posting diajukan otomatis" })).toBeVisible();
  await expect(async () => {
    await e.reload();
    await openTab(e, "Paket posting");
    for (const pack of [ig, tt]) await expect(pack.getByText(/^(Disetujui|Terjadwal|Siap diunggah manual|Sedang dikirim|Tayang), versi 1$/)).toBeVisible({ timeout: 3000 }); // no Approval to wait for: it moves on by itself
  }).toPass({ timeout: 60_000, intervals: [2000] });
  await expect(e.getByRole("button", { name: "Ajukan" })).toHaveCount(0);
  await inspect(e, "f2-packages");

  // The publish worker sends Instagram through its fake channel and leaves TikTok for manual upload, all without a Publisher.
  await openPublication(manager);
  await expect(async () => {
    await manager.reload();
    await expect(intentRow(manager, "Instagram @brand.instagram", flow.message).getByText("Tayang", { exact: true })).toBeVisible({ timeout: 3000 });
    await expect(intentRow(manager, "TikTok @lumbung.oat", flow.message).getByText("Siap diunggah manual", { exact: true })).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 120_000, intervals: [3000] });
  await expect(intentRow(manager, "Instagram @brand.instagram", flow.message)).toContainText("Dijadwalkan oleh fitur Terbitkan otomatis, tanpa Publisher.");
  await inspect(manager, "f2-publication");

  // Nobody else had anything to do for this Campaign.
  const reviewer = await newPerson(browser, reviewerEmail);
  await reviewer.goto("/qc");
  await expect(reviewer.getByRole("heading", { name: "Antrean QC", level: 1 })).toBeVisible();
  await expect(reviewer.getByText(flow.campaign)).toHaveCount(0);
  const approver = await newPerson(browser, approverEmail);
  await openApprovals(approver);
  await expect(waiting(approver).getByText(flow.message)).toHaveCount(0);
});

test("the pages of flow 2 are accessible and fit a 390 px phone", async ({ browser }) => {
  test.setTimeout(180_000);
  const phone = screens[1];
  const e = await newPerson(browser, editorEmail, phone);
  await openStoryboard(e, flow.campaign, flow.message);
  await openTab(e, "Paket posting");
  await expect(e.getByRole("status").filter({ hasText: "Terbitkan otomatis aktif" })).toBeVisible();
  await inspect(e, "f2-packages");

  const m = await newPerson(browser, managerEmail, phone);
  await openCampaigns(m);
  await expect(m.getByRole("link", { name: new RegExp(flow.campaign) })).toBeVisible();
  await inspect(m, "campaigns");
  await openPublication(m);
  await expect(intentRow(m, "TikTok @lumbung.oat", flow.message)).toBeVisible();
  await inspect(m, "publication");

  const r = await newPerson(browser, reviewerEmail, phone);
  await r.goto("/qc");
  await expect(r.getByRole("heading", { name: "Antrean QC", level: 1 })).toBeVisible();
  await inspect(r, "qc");
});

test("failure state: revoking the Approved Claim holds the upload-ready package and opens a Takedown Task for the post already sent", async ({ browser }) => {
  test.setTimeout(120_000);
  const m = await newPerson(browser, managerEmail);
  await m.goto(`/brands/${await katalogId(m)}/claims`);
  await expect(m.getByRole("heading", { name: "Klaim yang disetujui", level: 1 })).toBeVisible();
  await m.getByRole("button", { name: "Cabut klaim Kulit terasa lembap 24 jam" }).click();
  await m.getByRole("dialog").getByRole("button", { name: "Cabut klaim", exact: true }).click();
  await expect(m.getByRole("dialog")).toBeHidden();

  await openPublication(m);
  const row = intentRow(m, "TikTok @lumbung.oat", flow.message);
  await expect(row).toContainText("Posting ditahan: Klaim yang disetujui dicabut atau kedaluwarsa.");
  await expect(row.getByText("Posting ditahan", { exact: true })).toBeVisible();
  await expect(row.getByRole("link", { name: /Unduh paket/ })).toHaveCount(0); // a held package is not offered for upload
  // Instagram was already sent for the waived Brand: nothing is deleted, a person takes the post down.
  await expect(intentRow(m, "Instagram @brand.instagram", flow.message)).toContainText("Posting harus diturunkan");
  await inspect(m, "f2-hold");
  await m.setViewportSize(screens[1]);
  await inspect(m, "f2-hold");
});
