import { test } from "@playwright/test";

import { expectNoAxeViolations } from "./axe";

// A submit button is disabled while its request and the loaders' revalidation run, then fades back to its enabled colors.
// The fade can start while the scan runs, so the scan must measure the settled color, not a frame of the fade.
for (const delay of [0, 20, 40, 60, 80, 100, 120, 160, 200]) {
  test(`the axe scan measures the settled color of a button enabled ${delay} ms after the scan was requested`, async ({ page }) => {
    await page.setContent(`<!doctype html><html lang="en"><head><title>t</title><style>
      button { transition: color 400ms, background-color 400ms; color: #fff; background: #0f5a66; padding: 8px; }
      button:disabled { color: #6b7280; background: #e5e7eb; }
    </style></head><body><main><h1>t</h1><button disabled>Save</button></main></body></html>`);
    await page.evaluate((ms) => {
      setTimeout(() => (document.querySelector("button")!.disabled = false), ms);
    }, delay);
    await expectNoAxeViolations(page);
  });
}
