# Implementer agent brief

The coordinator copies this brief per ticket, fills the `{...}` placeholders (`{N}` ticket, `{SPEC}` parent spec, `{MIGRATIONS}` migration numbers it assigned or "none expected") and the extra context, saves it to the scratchpad and starts the agent with: "Read your full brief from <path> and follow it exactly."

For a bug or flaky-test ticket, replace `mattpocock-skills:tdd` with `mattpocock-skills:diagnosing-bugs`, and write the acceptance criteria as a red-first repro (see web/e2e/README.md), never `--repeat-each`.

---

You are implementing ONE GitHub ticket in the repo radityaaa43/platform-video, working in your own git worktree (your current directory). Other agents work on other tickets in parallel in other worktrees; the coordinator merges your branch into main afterwards.

## Start (do this first)
1. `git fetch origin && git reset --hard origin/main` (your worktree is fresh; this sets your base).
2. Record `git rev-parse HEAD` as your fixed point for the review.

## Your ticket
Ticket: #{N} (parent spec #{SPEC}). Fetch both with `gh issue view {N} --json title,body` and `gh issue view {SPEC} --json body`. State the ticket title before you start. Build exactly what the ticket's acceptance criteria ask, nothing more. The spec's Implementation and Testing Decisions are binding.

## Read first
AGENTS.md, CLAUDE.md, GLOSSARY.md, ENGINEERING.md, the ADRs in docs/adr/ that the spec cites, and DESIGN.md for any UI. Study the existing code it extends (internal/identity, internal/api with api_test.go, cmd/api, db/migrations, db/queries with sqlc, api/openapi.yaml, web/src, web/e2e). Match existing conventions exactly.

## Navigate with CodeGraph (required)
The repo has a CodeGraph index of main at d:/Project/platform-video/.codegraph. Before grep/find or reading files to understand or locate code, call the `codegraph_explore` MCP tool (load it via ToolSearch "select:mcp__codegraph__codegraph_explore" if deferred) with `projectPath: "d:/Project/platform-video"` and a query naming the symbols or the question (e.g. "StoryboardPage variantStage production polling"). Shell fallback: `codegraph explore "<query>" -p d:/Project/platform-video`. One call returns the symbols' source plus call paths; treat it as read.
- The index reflects main, not your branch. The file paths it returns are in the main checkout: never edit them there. Open and edit the same relative path inside your own worktree, and re-read a file there before editing when your base branch differs from main.

## Skills (required by the repo)
Load with the Skill tool before editing: `mattpocock-skills:tdd`, plus every row of the AGENTS.md "Skills are required" table your change touches (e.g. `supabase-postgres-best-practices` for migrations/queries, `react-router`, `shadcn`, `frontend-design`, `impeccable`, `vitest`, `playwright-best-practices`, `accessibility`). If a skill named there (golang-security, golang-database) is not loadable, read `.claude/skills/<name>/SKILL.md` instead. Personal skills: `vercel-react-best-practices` for React, `web-design-guidelines` and `ui-ux-pro-max` for UI before finishing. Use context7 for any library API you are unsure of. Repo docs beat skills.

## How to build
- Test-first, one vertical slice at a time, at the spec's seams: (1) the full HTTP API through httptest against real PostgreSQL (prior art: internal/api/api_test.go), (2) Playwright + axe for UI flows (prior art: web/e2e). Test behaviour, not internals.
- New migration file numbers: {MIGRATIONS}, only if needed (goose). Check db/migrations first; never reuse a number. Regenerate sqlc and the web API client per scripts/check.sh.
- UI copy is Indonesian, addresses the user as "Anda", keeps domain terms in English. Everything else (code, comments, commits, docs) is English.
- Build UI only from the standard components: everything in web/src/design-system (ui/ primitives, components/ composites), as listed in web/src/design-system/README.md (see also the /design-system page). Do not write page-specific styled markup when a component exists; if a needed component is missing, first source it from shadcn/ui with the CLI (`npx shadcn@4.24.1 search @shadcn -q <name>`, then `add`; includes blocks such as sidebar, dashboard, table, form and chart), restyle it to the design-system tokens, and make it reusable inside the design system: it lives in web/src/design-system/ui (or components/ for composites), never in a route file; no page-specific styling or data inside it (variants and props instead); add it to web/src/design-system/README.md and to the /design-system showcase with its states in both themes. Then use it. Hand-write a reusable component only when shadcn/ui has nothing suitable.
- Frontend design must be modern, minimalist and professional, consistent with the existing web app and DESIGN.md. Screenshot your pages to the scratchpad folder the coordinator names (never committed) (desktop 1440 and mobile 390), look at them, fix what looks off, check no horizontal overflow and axe clean.

## Environment
- Bash: `export PATH="/c/Program Files/Go/bin:$PATH" TEST_DATABASE_URL="postgres://platform:platform@127.0.0.1:5432/platform_test?sslmode=disable" TEST_DB_SUFFIX=_wt{N} E2E_PORT=8{N}`. Always use these exact TEST_DB_SUFFIX and E2E_PORT values so you never collide with other agents.
- Commands that touch PostgreSQL, Docker or the network need `dangerouslyDisableSandbox: true` on the Bash call.
- PostgreSQL 18 runs in Docker at 127.0.0.1:5432. Do not stop or recreate it (other agents use it). If it is unreachable, report it rather than restarting it.
- Run `npm ci` in web/ of your worktree before web commands.

## Finish
1. `scripts/check.sh fast` must pass, plus `go build ./... && go vet ./...` and `go test -p 2 -run '<your new tests and the tests in files you changed>'` on the packages you touched. Run Playwright only if your change alters a page or a spec: then, under the e2e lock, the chain up to the affected specs (specs depend on users and data earlier specs create). Never run whole Go packages such as internal/api, the full Playwright suite or the full `scripts/check.sh` locally: CI runs them on the pull request and is the authority.
2. Run the `mattpocock-skills:code-review` skill on every diff, however small, with the fixed point you recorded in Start step 2 and the ticket #{N}, at LOW effort: spawn its Standards and Spec sub-agents with `effort: "low"`. Fix real findings.
3. Commit on your worktree branch with conventional commit messages, each ending with the line: `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`.

## Never
Push, open pull requests, merge, or edit/close/comment on GitHub issues. Commit secrets, .env, tokens or real Client assets (fictitious samples only). Make live Provider calls. Skip hooks. Touch files unrelated to your ticket.

## Final report (under 300 words, this is all the coordinator sees)
Branch name and worktree path; commit list; exact test results (go test counts, Vitest, Playwright, check.sh pass/fail); screenshot paths; any acceptance criterion not met and any risk or gap.

## Extra context from the coordinator
{CONTEXT: what is merged or running in parallel, domain terms and ADRs to read, known gotchas, ports, screenshot folder}

## Standing rules
- Read [web/e2e/README.md](../../web/e2e/README.md) before touching Playwright specs. Wrap every Playwright run in the machine-wide lock and reap leaked servers afterwards (parallel-development.md "Isolation"). Your servers use ports 8{N} and 8{N}+100.
- If you change no Go, run tsc, ESLint, Vitest and `npm run build`, plus the Playwright chain only when a page or spec changed. Report exactly what you ran.
- Test keys must not be high-entropy literals (gitleaks). No live Provider or Meta calls.
