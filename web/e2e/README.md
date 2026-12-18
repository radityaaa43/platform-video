# Playwright specs

Gotchas that cost a debugging session each. Read before writing or fixing a spec.

- **Specs are a chain.** One `platform_e2e` database serves the whole run, and specs run in file-name order, each building on rows earlier specs made. A spec cannot run alone, and `--repeat-each` fails on its second pass. To run one spec, run the chain up to it; name a new spec so it sorts after the specs it needs (`workflow-zz…`).
- **A flaky spec is proven fixed by a red-first repro**, not by repetition: a step that forces the race (a delayed `page.route` answer, a held mouse press, an action mid-transition) and fails before the fix.
- **Base UI popups make the page inert.** While a Select or Menu popup is open, everything behind it is unreachable. After choosing an option, wait for `getByRole("listbox")` to be hidden before the next locator.
- **Accessible names are exact.** An `sr-only` span inside a link joins its text with a space Chrome inserts ("Lihat daftar : X"), so `getByRole("link", { name })` misses. Name such links with `aria-label`.
- **axe runs through `expectNoAxeViolations`** ([axe.ts](axe.ts)): it waits for animations and busy forms and switches transitions off for the scan. Never call `AxeBuilder` directly.
- **One run per machine.** Wrap every run in the lock and reap leaked servers afterwards: see [docs/agents/parallel-development.md](../../docs/agents/parallel-development.md) "Isolation".
- **CI failure traces** are the small `playwright-traces` artifact: `gh run download <run-id> -n playwright-traces`, then `npx playwright show-trace <path>/trace.zip`. The full `playwright-report` artifact is large.
