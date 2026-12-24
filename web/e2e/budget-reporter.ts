import type { FullResult, Reporter } from "@playwright/test/reporter";

/** In CI, names the job whose groups ran past globalTimeout (playwright.config.ts) and says what to do about it. */
export default class BudgetReporter implements Reporter {
  onEnd(result: FullResult) {
    if (result.status !== "timedout") return;
    const job = process.env.E2E_GROUPS ?? "all groups";
    console.error(`::error::e2e job "${job}" ran past its 3-minute CI budget: split its groups into ones that seed what they read, or pair them differently (web/e2e/README.md).`);
  }
}
