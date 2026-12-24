import { test as setup } from "@playwright/test";

import { seedEnv } from "../playwright.config";
import { approvedClaim, call, recordAccount, seedKatalog } from "./seed";

// What the journey and auto groups start from: Brand Katalog with its Account Manager, Editor,
// QC Reviewer and a Brand Approver the mandate authorizes, the Approved Claim, the two accounts recorded by hand and
// @brand.instagram connected through the (fake) Instagram login.
setup("Brand Katalog has its people, an authorized approver, an Approved Claim and three accounts", async ({ browser }) => {
  setup.setTimeout(120_000);
  const env = seedEnv(setup.info().project.name);
  const approverEmail = "approver@katalog.test";
  const k = await seedKatalog(browser, env, [
    ["manager@katalog.test", "account_manager"],
    ["editor@katalog.test", "editor"],
    ["qc@katalog.test", "qc_reviewer"],
    [approverEmail, "brand_approver"],
  ]);
  const { brandId, manager } = k;
  await approvedClaim(k);
  await recordAccount(k, "instagram", "lumbung.oat");
  await recordAccount(k, "tiktok", "lumbung.oat");

  const { authorizationUrl } = await call<{ authorizationUrl: string }>(manager, "POST", `/brands/${brandId}/instagram-connections`);
  await manager.page.goto(authorizationUrl); // the development server's fake login approves at once
  await manager.page.waitForURL(/\/brands\/\d+\/settings\?instagram=connected$/);

  const { users } = await call<{ users: { id: number; email: string }[] }>(k.admin, "GET", "/users");
  const { version } = await call<{ version: { version: number; generationLimit: unknown } }>(manager, "GET", `/brands/${brandId}/mandate`);
  await call(manager, "PUT", `/brands/${brandId}/mandate`, {
    data: {
      baseVersion: version.version,
      approvalAndQcRequired: true,
      approvalPolicy: "any",
      segregationOfDuties: false,
      autoPublication: false,
      generationLimit: version.generationLimit,
      brandApproverIds: [users.find((u) => u.email === approverEmail)!.id],
      publisherIds: [],
    },
  });
});
