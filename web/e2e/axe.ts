import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";

/** Fails on any WCAG 2.2 A/AA violation axe can detect on the page as rendered now. */
// Waits for running animations and transitions first: axe reads mid-fade colors as contrast failures.
// Looping animations (spinners, skeletons) never finish, so they are ignored. A form's submit button is
// dimmed while its request runs and fades back after, so axe also waits for no busy form and checks the
// animations again two frames later, once the fade back has started.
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
  const { violations } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(violations).toEqual([]);
}
