# Playwright specs

Gotchas that cost a debugging session each. Read before writing or fixing a spec.

- **Specs run in groups.** [playwright.config.ts](../playwright.config.ts) lists them, each a Playwright project with its own `platform_e2e…` database and its own api, worker and publisher on its own port:
  - `admin`, `shell`, `team`: the Agency Admin's own pages (first-agency-admin bootstraps the admin in `admin`), the app shell with Brand Purge, and people.
  - `theme`: studio-theme, every page in both themes and both screens (CI runs two of the four pairs, see below). Its tests are independent of each other and run in any order.
  - `pilot`: pilot-acceptance, from the bootstrap command on.
  - `library`, `character`, `scene`: Brand Katalog's catalog built in the browser: Products, rights and references; Character and Voice; Scenes.
  - `campaign`, `overview`: Campaign, the Storyboard editor and accounts; AI drafts, the Brand overview, Instagram connection, Dashboard filters and Brand Kit music.
  - `production`, `regeneration`, `takes`, `cost`: the locked Storyboard; Selective Regeneration; Take QC; production cost.
  - `video`, `approval`: Video Versions and Final Video QC; packages and Approval.
  - `publication`, `layout`: publication, metrics, Auto Publication, Performance Report, M4 acceptance and Purge; the Campaign board and the Publikasi layout.
  - `views`, `unsaved`: the Variant tabs and role views; the question before unsaved changes are dropped.
  - `journey`, `auto`: the Campaign-to-publication acceptance gate, flow 1 with Approval and flow 2 without; both use [acceptance.ts](acceptance.ts).
- **A group runs alone, from an empty database:** `npx playwright test --project=<group>` starts only that group's servers. CI runs a few groups per job (`groups` of the e2e job in [ci.yml](../../.github/workflows/ci.yml)). `npm run e2e` runs them all, one after another.
- **Inside a group, specs are still a chain.** They run in file-name order, one worker, each building on rows earlier specs of the group made. A spec cannot run alone, and `--repeat-each` fails on its second pass. To run one spec, run its group.
- **A group that does not start from the bootstrap seeds first.** `<seed>.setup.ts` (the `<group>-seed` project; `seed` in the config names the file, and groups that start alike share one) makes over the API, with [seed.ts](seed.ts), exactly what the group's specs used to find from specs now in other groups: the admin, Brand Katalog, its people, catalog, locked Character, accounts. Seed only what no spec of the group creates itself: a seeded person the group's own spec then invites breaks that spec.
- **Where a new spec belongs:** in the group whose rows it reads; add its file name to that group's `specs` in playwright.config.ts, and name it so it sorts after the specs it needs (`workflow-zz…`). The config refuses to load while a spec is in no group or in two. A spec that needs only the admin and makes its own Client and Brand goes in `admin`. In CI a job gets 3 minutes of Playwright; past that it fails and names its groups (`globalTimeout` and [budget-reporter.ts](budget-reporter.ts)). Keep a group under about 90 seconds of tests (the job log lists each test's time); when it grows past that, move specs to a new or another group that seeds what they read, never raise the budget.
- **A new group goes in a CI job.** Add it to an entry of `groups` in ci.yml (the config refuses to load otherwise). A job runs two tests at once, so give each job about 150 seconds of tests and no group over 80; the account runs only 20 jobs at once, shared with its other repositories, and CI already takes nearly all of them. Playwright finishes every seed, and every group without one, before it starts the seeded groups, so pair `admin` and `pilot` only with each other.
- **Theme and width go in the title, theme first** (`dark theme, 390 px`). A page looped over both themes and both widths runs in CI only as light at 1440 px and dark at 390 px (`grepInvert` in the config); all four run locally. A test that later tests depend on must not sit in such a loop.
- **Bring time forward, never wait it out.** A Publication Intent takes whole minutes: schedule it a few minutes ahead and call `makeDue` ([seed.ts](seed.ts)).
- **A flaky spec is proven fixed by a red-first repro**, not by repetition: a step that forces the race (a delayed `page.route` answer, a held mouse press, an action mid-transition) and fails before the fix.
- **Base UI popups make the page inert.** While a Select or Menu popup is open, everything behind it is unreachable. After choosing an option, wait for `getByRole("listbox")` to be hidden before the next locator.
- **Accessible names are exact.** An `sr-only` span inside a link joins its text with a space Chrome inserts ("Lihat daftar : X"), so `getByRole("link", { name })` misses. Name such links with `aria-label`.
- **axe runs through `expectNoAxeViolations`** ([axe.ts](axe.ts)): it waits for animations and busy forms and switches transitions off for the scan. Never call `AxeBuilder` directly.
- **One run per machine.** Wrap every run in the lock and reap leaked servers afterwards: see [docs/agents/parallel-development.md](../../docs/agents/parallel-development.md) "Isolation".
- **CI failure traces** are the small `playwright-traces-<groups>` artifact of the failed job: `gh run download <run-id> -n playwright-traces-<groups>`, then `npx playwright show-trace <path>/trace.zip`. The full `playwright-report-<groups>` artifact is large.
