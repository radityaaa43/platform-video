# Playwright specs

Gotchas that cost a debugging session each. Read before writing or fixing a spec.

- **Specs run in groups.** [playwright.config.ts](../playwright.config.ts) lists ten groups, each a Playwright project with its own `platform_e2e…` database and its own api, worker and publisher on its own port:
  - `admin`: the Agency Admin's own pages (first-agency-admin bootstraps the admin), team, search and Brand Purge specs.
  - `theme`: studio-theme, every page in both themes and both screens.
  - `pilot`: pilot-acceptance, from the bootstrap command on.
  - `library`: Brand Katalog's catalog built in the browser: Products, rights, Scenes, references, Character and Voice. A spec that reads the locked Character or the Voice library goes here.
  - `campaign`: Brand Katalog's Campaign, Storyboards, accounts, overview, Instagram connection, Dashboard filters and Brand Kit music.
  - `production`: the locked Storyboard, regeneration and Take QC.
  - `video`: cost, Video Versions, Final Video QC, packages and Approval.
  - `publication`: publication, metrics, Auto Publication, the Campaign board, Performance Report, the Publikasi layout, M4 acceptance and Purge.
  - `views`: the Variant tabs, role views and the question before unsaved changes are dropped.
  - `journey`: workflow-zzz-acceptance, the Campaign-to-publication acceptance gate.
- **A group runs alone, from an empty database:** `npx playwright test --project=<group>` starts only that group's servers. CI runs every group in parallel, one job each. `npm run e2e` runs them all, one after another.
- **Inside a group, specs are still a chain.** They run in file-name order, one worker, each building on rows earlier specs of the group made. A spec cannot run alone, and `--repeat-each` fails on its second pass. To run one spec, run its group.
- **A group that does not start from the bootstrap seeds first.** `<group>.setup.ts` (the `<group>-seed` project) makes over the API, with [seed.ts](seed.ts), exactly what the group's specs used to find from specs now in other groups: the admin, Brand Katalog, its people, catalog, locked Character, accounts. Seed only what no spec of the group creates itself: a seeded person the group's own spec then invites breaks that spec.
- **Where a new spec belongs:** in the group whose rows it reads; add its file name to that group's `specs` in playwright.config.ts, and name it so it sorts after the specs it needs (`workflow-zz…`). The config refuses to load while a spec is in no group or in two. A spec that needs only the admin and makes its own Client and Brand goes in `admin`. In CI a group gets 4 minutes of Playwright, so its job ends within about 5; past that the job fails and names the group (`globalTimeout` and [budget-reporter.ts](budget-reporter.ts)). Aim for about 3 minutes (the job log lists each test's time); when a group grows past that, move specs to a new or another group that seeds what they read, never raise the budget.
- **A flaky spec is proven fixed by a red-first repro**, not by repetition: a step that forces the race (a delayed `page.route` answer, a held mouse press, an action mid-transition) and fails before the fix.
- **Base UI popups make the page inert.** While a Select or Menu popup is open, everything behind it is unreachable. After choosing an option, wait for `getByRole("listbox")` to be hidden before the next locator.
- **Accessible names are exact.** An `sr-only` span inside a link joins its text with a space Chrome inserts ("Lihat daftar : X"), so `getByRole("link", { name })` misses. Name such links with `aria-label`.
- **axe runs through `expectNoAxeViolations`** ([axe.ts](axe.ts)): it waits for animations and busy forms and switches transitions off for the scan. Never call `AxeBuilder` directly.
- **One run per machine.** Wrap every run in the lock and reap leaked servers afterwards: see [docs/agents/parallel-development.md](../../docs/agents/parallel-development.md) "Isolation".
- **CI failure traces** are the small `playwright-traces-<group>` artifact of the failed group: `gh run download <run-id> -n playwright-traces-<group>`, then `npx playwright show-trace <path>/trace.zip`. The full `playwright-report-<group>` artifact is large.
