import { test as setup } from "@playwright/test";

import { publicationEnv } from "../playwright.config";
import { call, finishedVideo, lockedAd, recordAccount, seedKatalog, serumRose, signIn } from "./seed";

// What the approval group leaves for the publication group: Brand Katalog with its people and the Brand Approver authorized by the
// mandate, its two accounts recorded by hand, the Campaign, the Ad "Serum Rose lembap 14 hari" with Variants 1 and 2 locked, and
// a Video Version of Variant 1 that passed Final Video QC, whose Instagram package is approved and whose TikTok package has a
// Revision Request, as workflow-z-approval-portal.spec.ts decides them. The Publisher is invited by this group's specs.
setup("Brand Katalog has an approved Instagram package and a TikTok package sent back for revision", async ({ browser }) => {
  setup.setTimeout(120_000);
  const k = await seedKatalog(browser, publicationEnv, [
    ["manager@katalog.test", "account_manager"],
    ["viewer@katalog.test", "client_viewer"],
    ["editor@katalog.test", "editor"],
    ["qc@katalog.test", "qc_reviewer"],
    ["approver@katalog.test", "brand_approver"],
  ]);
  const { brandId, manager } = k;
  await recordAccount(k, "instagram", "lumbung.oat");
  await recordAccount(k, "tiktok", "lumbung.oat");
  const { version: v, candidates } = await call<{ version: { version: number; generationLimit: unknown }; candidates: { brandApprovers: { id: number }[] } }>(
    manager,
    "GET",
    `/brands/${brandId}/mandate`,
  );
  await call(manager, "PUT", `/brands/${brandId}/mandate`, {
    data: {
      baseVersion: v.version, approvalAndQcRequired: true, approvalPolicy: "any", segregationOfDuties: false, autoPublication: false,
      generationLimit: v.generationLimit, brandApproverIds: candidates.brandApprovers.map((p) => p.id), publisherIds: [],
    },
  });

  const editor = await signIn(browser, publicationEnv, "editor@katalog.test");
  const [variant1] = await lockedAd(editor, brandId, await serumRose(k));
  await finishedVideo(editor, await signIn(browser, publicationEnv, "qc@katalog.test"), brandId, variant1!);
  const { packages } = await call<{ packages: { id: number; account: { channel: string } }[] }>(editor, "GET", `/brands/${brandId}/publication-packages`);
  const approver = await signIn(browser, publicationEnv, "approver@katalog.test");
  for (const p of packages) {
    await call(editor, "POST", `/brands/${brandId}/publication-packages/${p.id}/submissions`);
    const decision = p.account.channel === "instagram" ? { decision: "approved", comment: "" } : { decision: "revision_requested", comment: "Ganti klaim di caption dengan klaim yang sudah disetujui." };
    await call(approver, "POST", `/brands/${brandId}/publication-packages/${p.id}/approvals`, { data: decision });
  }
});
