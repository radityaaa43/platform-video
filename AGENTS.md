# Platform-video — project instructions

## Stack and scope
- Go module at repo root. React 19, TypeScript, Vite, React Router, Tailwind CSS 4 and shadcn/ui in web/. Use the OpenAPI contract for HTTP JSON.
- PostgreSQL 18, private S3-compatible object storage, River queue in PostgreSQL, separate render/publish workers and FFmpeg.
- Use Go testing for backend tests. Develop vertically by evidence-based milestones M1–M4.
- UI in Indonesian; domain terminology, source code and identifiers in English.
- Everything written into the repo is English: docs (`*.md`, ADRs, plans, benchmarks), code comments, commit messages, PR descriptions and CLI/log text. Only product UI copy is Indonesian; quote it verbatim with an English gloss.
- MFA/2FA implementation is deferred. Preserve invitation-based login, Brand-scoped authorization and audit controls.

## Domain invariants
- Product is a product line; SKU is a sellable variant with its own reference pack and asset versions.
- Brand Assignment governs access; Client Viewer receives no automatic access to newly created Brands.
- Pin Character/Voice and asset versions. Use locked external audio for AI Talking Shots.
- Fork Shot when its creative specification changes; regenerate the same Shot into new Takes.
- Storyboard Version, Take, Video Version and Publication Package are immutable once used; authorized Purge follows retention rules.
- Only Take PASS may be selected for assembly. QC and approval remain separate.
- A new package requires the applicable approval; revalidate rights and claims before publication.
- Reserve and reconcile cost atomically; shared Shots are charged once. Never blindly retry paid or publish operations.

## Read relevant guidance
- Read GLOSSARY.md for domain definitions, then relevant docs/adr/ decisions.
- Use ENGINEERING.md for implementation, lifecycle, security and milestone-specific gates.
- Use DESIGN.md for UI; docs/engineering/AGENT_GUIDE.md for skill selection and review.
- Use reviewed, revision-locked project UI skills; keep Claude/Codex copies aligned.

## Definition of done
- Implement one testable behavior at a time; prefer existing components and Go package conventions.
- M1: gofmt, go vet and go test against real PostgreSQL, including race detection in GitHub Actions (Linux, SHA-pinned actions). Provider calls are fake by default; paid calls need `--live --max-cost`. M2 adds TS strict, ESLint, Vitest, critical Playwright and axe.
- Enable visual regression after the Studio baseline stabilizes; test applicable domain invariants from day one.
- Report actual test results, relevant UI evidence, unresolved gaps, and changed files.
- Never commit secrets, confidential Client assets, or unreviewed skill executables.
