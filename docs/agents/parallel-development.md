# Parallel development

A coordinator session builds tickets with implementer agents, one agent per ticket, each in its own git worktree. Each agent starts from a brief filled in from [agent-brief.md](agent-brief.md).

## Frontier

- Run one agent for **every** ticket on the frontier: every open ticket whose blockers are all closed. Never cap the count at a fixed number.
- Recompute the frontier after each merge (see **Count open blockers** in `docs/agents/issue-tracker.md`) and launch agents for each newly unblocked ticket at once.
- Start a ticket only from merged `main`. Stacking on an unmerged branch risks redoing the work when review changes the blocker.

## Isolation

Each agent gets values no other running agent uses:

- `TEST_DB_SUFFIX=_wtN`: its own test databases (`[a-z0-9_]` only). It may drop only databases ending in its suffix.
- `E2E_PORT`: its own Playwright web server port.
- Migration numbers: assigned by the coordinator before launch. When two branches collide, the one that merges second renumbers and rebases.
- Agents never stop or recreate the shared PostgreSQL container.
- One Playwright run at a time on the machine: each group starts three servers (a run of every group, fifteen) and the disk is shared. Wrap it in a lock: `until mkdir /tmp/platform-e2e.lock 2>/dev/null; do sleep 30; done; trap 'rmdir /tmp/platform-e2e.lock' EXIT`.
- After every Playwright run, and before launching agents, run `scripts/reap-e2e-servers.ps1` (Windows): an interrupted run leaves its servers holding PostgreSQL connections.

## Agent duties

- Test-first at the spec's seams, required skills loaded, `scripts/check.sh fast`, `go build`/`go vet`, the Go tests of the changed feature (`-run`), and the related Vitest files plus typecheck, lint and build only when web/ changed. No Playwright locally. Whole packages and the full suite, Playwright included, run once in CI on the pull request: internal/api alone takes 20 to 30 minutes locally with several agents on one PostgreSQL, and a Playwright chain queues behind the machine-wide lock.
- Code review against the base commit (`code-review`, both sub-agents) on every diff, however small; the report quotes both verdicts.
- Before touching `web/e2e`, read [web/e2e/README.md](../../web/e2e/README.md).
- Build UI from the design system's standard components. A component the project lacks comes from shadcn/ui first (`npx shadcn@4.24.1 search` then `add`, blocks included: sidebar, dashboard, table, form, chart), restyled to the design-system tokens; hand-write a reusable component only when shadcn/ui has nothing suitable.
- Every added component becomes reusable in the design system: it lives in `web/src/design-system/` (`ui/` or `components/`), never in a route file, carries no page-specific styling or data (variants and props instead), and is listed in the design system's README and shown with its states in the `/design-system` showcase.
- Commit on the worktree branch. Never push, open or merge PRs, or edit issues: the coordinator does that.
- Final report: branch, commits, exact test results, screenshots, unmet criteria and risks.

## Coordinator flow per ticket

1. Push the agent branch as `ticket-N-<slug>` and open a PR (body per the `pr` skill, `Closes #N`).
2. `scripts/merge-when-green.sh <pr>`: waits for CI and merges only when every check passed against the current main. A pull request behind main is updated and checked again first, so merges land one at a time and main stays green.
3. Sync local `main` (`git pull --ff-only origin main`), then remove the agent's worktree and local branch.
4. Recompute the frontier and launch the next agents.
