@AGENTS.md

# CLAUDE.md

Behavioral guidelines to reduce common LLM coding mistakes. Merge with project-specific instructions as needed.

**Tradeoff:** These guidelines bias toward caution over speed. For trivial tasks, use judgment.

## 1. Think Before Coding

**Don't assume. Don't hide confusion. Surface tradeoffs.**

Before implementing:
- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them - don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.

## 2. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

## 3. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:
- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it - don't delete it.

When your changes create orphans:
- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

The test: Every changed line should trace directly to the user's request.

## 4. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Transform tasks into verifiable goals:
- "Add validation" → "Write tests for invalid inputs, then make them pass"
- "Fix the bug" → "Write a test that reproduces it, then make it pass"
- "Refactor X" → "Ensure tests pass before and after"

For multi-step tasks, state a brief plan:
```
1. [Step] → verify: [check]
2. [Step] → verify: [check]
3. [Step] → verify: [check]
```

Strong success criteria let you loop independently. Weak criteria ("make it work") require constant clarification.

## 5. Use Skills

Stack, domain invariants and quality gates live in `AGENTS.md`; do not restate them here.

**Project skills** are reviewed, revision-locked copies in `.claude/skills/`, mirrored in
`.agents/skills/` and pinned in `skills-lock.json` (`scripts/check.sh` fails on drift; add or update
one per `docs/engineering/AGENT_GUIDE.md`). Load only the ones the change touches:

| When you touch | Load |
|---|---|
| Go HTTP handlers, auth, sessions, cookies, files, secrets | `golang-security` |
| Go code that queries PostgreSQL: transactions, locks, pools | `golang-database` |
| `db/migrations/`, `db/queries/`: schema, indexes, constraints | `supabase-postgres-best-practices` |
| Routes, loaders, actions, navigation in `web/` | `react-router` |
| `vite.config.*` and the frontend build | `vite` |
| Frontend unit tests (`*.test.ts`, `*.test.tsx`) | `vitest` |
| Playwright and axe tests | `playwright-best-practices`, `accessibility` |
| New or reshaped UI | `frontend-design`, `shadcn` for components, `impeccable` to review the render |
| `compose.yaml` | `docker-compose-patterns` |

**Personal skills**, when installed, add: `tdd` then `code-review` for new Go behavior;
`vercel-react-best-practices`, `web-design-guidelines`, `ui-ux-pro-max` for UI;
`github-actions-hardening` for `.github/workflows/`.

- Repo docs beat skills. Where a skill disagrees with `AGENTS.md`, `GLOSSARY.md`, `docs/adr/`,
  `ENGINEERING.md`, `DESIGN.md` or the code, follow the repo.
- Personal plugins (`superpowers`, `ponytail`, mattpocock skills) are optional helpers for whoever
  has them installed; the repo docs and project skills must be enough on their own.

## Agent skills

### Issue tracker

Issues, specs and tickets live in GitHub Issues for radityaaa43/platform-video, via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

---

**These guidelines are working if:** fewer unnecessary changes in diffs, fewer rewrites due to overcomplication, and clarifying questions come before implementation rather than after mistakes.
