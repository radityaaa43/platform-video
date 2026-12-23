# Platform-video — project instructions

## Stack and scope
- Go module at repo root. React 19, TypeScript, Vite, React Router, Tailwind CSS 4 and shadcn/ui in web/. Use the OpenAPI contract for HTTP JSON.
- PostgreSQL 18, private S3-compatible object storage, River queue in PostgreSQL, separate render/publish workers and FFmpeg.
- Use Go testing for backend tests. Develop vertically by evidence-based milestones M1–M4.
- UI in Indonesian; source code and identifiers in English. Trade terms (Client, Brand, Campaign, SKU, Shot, Take) stay in English in the UI; the terms in GLOSSARY.md "UI labels" use their Indonesian label there.
- Everything written into the repo is English: docs (`*.md`, ADRs, plans, benchmarks), code comments, commit messages, PR descriptions and CLI/log text. Only product UI copy is Indonesian; quote it verbatim with an English gloss.
- MFA/2FA implementation is deferred. Preserve invitation-based login, Brand-scoped authorization and audit controls.

## Domain invariants
- Product is a product line; SKU is a sellable variant with its own reference pack and asset versions.
- Brand Assignment governs access; Client Viewer receives no automatic access to newly created Brands.
- Pin Character/Voice and asset versions. Use locked external audio for AI Talking Shots.
- Fork Shot when its creative specification changes; regenerate the same Shot into new Takes.
- Storyboard Version, Take, Video Version and Publication Package are immutable once used; authorized Purge follows retention rules.
- Only Take PASS (from a QC Reviewer or Automated QC, ADR-0011) may be selected for assembly. QC and approval remain separate.
- A new package requires the applicable approval; revalidate rights and claims before publication.
- Record estimated and actual cost and reconcile it atomically; costs are information, never a gate (ADR-0013); shared Shots are charged once. Never blindly retry paid or publish operations.

## Read relevant guidance
- Read GLOSSARY.md for domain definitions, then relevant docs/adr/ decisions.
- Use ENGINEERING.md for implementation, lifecycle, security and milestone-specific gates.
- Use DESIGN.md for UI; docs/engineering/AGENT_GUIDE.md for skill selection and review.

## Skills are required
Before editing, load every project skill whose row the change touches; touching two rows loads both. The reviewer applies the same rows. Skills are reviewed, revision-locked copies in `.claude/skills/` (Claude Code) and `.agents/skills/` (Codex), pinned in `skills-lock.json`; add or update one per docs/engineering/AGENT_GUIDE.md. Where a skill disagrees with the repo docs or code, follow the repo.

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

## Definition of done
- Implement one testable behavior at a time; prefer existing components and Go package conventions.
- M1: gofmt, go vet and go test against real PostgreSQL, including race detection in GitHub Actions (Linux, SHA-pinned actions). Provider calls are fake by default; live Providers run only with `PROVIDERS_LIVE=true` and each vendor key, under the per-call ceiling `PROVIDER_MAX_CALL_USD` (ADR-0015); `provider-check` paid runs need `--live --max-cost`. M2 adds TS strict, ESLint, Vitest, critical Playwright and axe.
- Enable visual regression after the Studio baseline stabilizes; test applicable domain invariants from day one.
- Report actual test results, relevant UI evidence, unresolved gaps, and changed files.
- Never commit secrets, confidential Client assets, or unreviewed skill executables.
