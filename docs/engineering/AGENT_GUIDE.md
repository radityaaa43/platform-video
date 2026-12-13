# Guide for Claude Code and Codex

AGENTS.md is the primary source of project instructions. CLAUDE.md imports @AGENTS.md and only adds Claude Code-specific conventions. Reference skills and documents that actually exist; keep repo rules that are still in force.

## Concise instructions for the repo

Read GLOSSARY.md and the relevant ADRs, then match them against the active milestone. Read DESIGN.md for UI work. Check go.mod, go.sum, web/package.json and the frontend lockfile before choosing an API. If you find a conflict with the old overview, explain the difference and follow the latest agreed project decision. Limit each change to one demonstrable user behavior. Include failing and passing evidence for changed domain rules. Keep paid Provider calls and external publication explicit. Report changed files, actual tests, assumptions and verification gaps.

## Skill selection by task

- **Designing a new screen** — [Anthropic frontend-design](https://github.com/anthropics/skills/tree/main/skills/frontend-design). Make two quick wireframes for the same task. Choose one based on preview readability, number of switches and risk of the wrong Variant. Make DESIGN.md the visual boundary. Do not recreate the color system on every page.
- **Implementing components** — [shadcn/ui skill](https://ui.shadcn.com/docs/skills). Check existing components, alias configuration, presets and themes. Reuse primitives and make sure borrowed examples fit React Router and Vite.
- **Reviewing rendered UI** — [Impeccable](https://github.com/pbakaus/impeccable). Run critique for hierarchy and usability, audit for accessibility, responsiveness and implementation, then polish on specific findings. Keep screen and interaction evidence. If you cannot see the render yet, state the limitation clearly.
- **Go backend** — read go.mod, the HTTP contract and the module being changed. Run gofmt, go vet and go test with PostgreSQL. Test behavior through the CLI, HTTP handler or worker, matching the path the operator uses.
- **Domain and code quality** — [Matt Pocock Skills](https://github.com/mattpocock/skills). Use grill-with-docs when a domain decision is still ambiguous, tdd for new behavior, code-review before merge, and improve-codebase-architecture when real coupling or duplication is found. Keep GLOSSARY.md as the project dictionary. Do not create a parallel dictionary just because a skill's default names differ.

For UI work, use frontend-design, shadcn/ui skill and Impeccable according to the relevant stage. All three skills are project dependencies, not personal plugin requirements. After reviewing the license and source (including SKILL.md and scripts), vendor the version that may be copied, and record the repository, source path, full commit SHA, checksum and license in skills-lock.json. Use consistent copies from the same source revision in .claude/skills/ (Claude Code) and .agents/skills/ (Codex); do not maintain differing manual versions. Commit the skill and lock files after review. If the license does not permit redistribution, use a setup script that fetches the locked version lawfully. Matt Pocock Skills and Superpowers are optional and personal.

Choose only relevant skills. Do not grant access to production tokens. This package does not install skills, does not claim unverified SHAs, and does not provide a lockfile that appears to already lock skills.

## Example first M1 task

Implement a Go CLI in cmd/provider-check to test the Voice Provider and Talking Video Provider through the application interface that cmd/worker also uses. Run go run ./cmd/provider-check once the CLI exists. Use licensed fixtures, fake testing by default and an explicit live mode with a ceiling. Try Indonesian sentences containing a Brand name, numbers and pauses. Store the Voice version ID, audio checksum, provider job ID, actual or pending cost, latency and private output location. Simulate a timeout after submit and a duplicate callback. Prove there is no second submit while the first result is still uncertain. Do not build UI or replace the audio with a built-in voice.

## Example first Studio M2 task

Implement Take selection on S02 in two Variants. Both Variants refer to the same Shot. Previewing a candidate does not change the selection. Saving a Take PASS creates a new Storyboard Version for the active Variant. Reject a Take FAIL, a Take from another Shot, users without an assignment and changes from a stale draft. Aim for zero Provider calls. Show an additional cost of Rp0. Prove that the other Variant and old packages do not change. Attach PostgreSQL test results and desktop and mobile screenshots.

## Short review format

Write the changed behavior, test results, remaining risks and how to revert the change. For UI, attach the normal view and one failure state. For migrations, state the impact on existing data and the recovery plan. For Provider, state fake or live and the cost actually incurred.
