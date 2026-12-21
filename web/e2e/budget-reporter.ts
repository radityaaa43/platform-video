import type { FullResult, Reporter } from "@playwright/test/reporter";

/** In CI, names the group that ran past globalTimeout (playwright.config.ts) and says what to do about it. */
export default class BudgetReporter implements Reporter {
  onEnd(result: FullResult) {
    if (result.status !== "timedout") return;
    const group = process.env.E2E_GROUP ?? "all groups";
    console.error(`::error::e2e group "${group}" ran past its 4-minute CI budget: split it into groups that seed what they read (web/e2e/README.md).`);
  }
}
