import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";

/** Fails on any WCAG 2.2 A/AA violation axe can detect on the page as rendered now. */
// Waits for running animations and transitions first: axe reads mid-fade colors as contrast failures.
// Looping animations (spinners, skeletons) never finish, so they are ignored. A form's submit button is
// dimmed while its request runs and fades back after, so axe also waits for no busy form and checks the
// animations again two frames later, once the fade back has started.
// A fade can still start while axe runs (a button re-enabled after its request and the loaders' revalidation), so
// transitions are switched off for the scan: every color is then its settled one, and color-contrast stays on.
export async function expectNoAxeViolations(page: Page) {
  const settled = () =>
    page.waitForFunction(
      () =>
        !document.querySelector('form [aria-busy="true"]') &&
        document.getAnimations().every((a) => a.playState !== "running" || a.effect?.getComputedTiming().iterations === Infinity),
    );
  await settled();
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  await settled();
  // An adopted sheet, unlike an injected <style>, is not subject to the page's CSP.
  await page.evaluate(() => {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync("*, *::before, *::after { transition: none !important; }");
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
    (window as unknown as { __axeSheet: CSSStyleSheet }).__axeSheet = sheet;
  });
  const { violations } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze()
    .finally(() =>
      page.evaluate(() => {
        const w = window as unknown as { __axeSheet: CSSStyleSheet };
        document.adoptedStyleSheets = document.adoptedStyleSheets.filter((s) => s !== w.__axeSheet);
      }),
    );
  expect(violations).toEqual([]);
}
