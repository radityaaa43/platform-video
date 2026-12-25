# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Primary: the Agency production team, on desktop, in long working sessions.** Editors build Storyboard Versions from Shots and select Takes; QC Reviewers record PASS/FAIL per critical aspect; Account Managers run Client onboarding, briefs, Campaigns and deadlines; the Agency Admin manages access, Clients, Brands, Providers and policies, and is the only role that sees cost totals; Publishers schedule and confirm distribution. This group decides the design (confirmed 2026-12-14).
- **Secondary: Client-side reviewers, often on a phone.** Brand Approvers approve or request revision of a Publication Package; Client Viewers read shared material, Deliverable status and reports for assigned Brands.
- **Planned, not built:** Panel Raters in a blind Naturalness Evaluation, who must not learn the source of a video. Studio has no such role or screen yet (checked in code 2026-12-25).

## Product Purpose

One web platform for one Agency that produces realistic AI UGC marketing videos for many Clients and Brands, from brief to measured results. It orchestrates the proven Production SOP V2 through Provider APIs, keeps every Brand's material isolated, and keeps quality and approval under control while recording what each video costs. Success in the pilot (a target; nobody uses Studio yet, confirmed 2026-12-23): two Clients and three Brands produce, approve and distribute vertical 9:16 videos in Indonesian with no cross-Brand leak and no unreviewed publication.

## Positioning

A production line for AI video with the controls an agency needs, not a generator: pinned Character, Voice and asset versions; Takes that are QC'd PASS/FAIL, by a person or by Automated QC where the Brand Mandate waives human QC, separately from Brand approval; immutable Storyboard Versions, Video Versions and Publication Packages; estimated and actual cost recorded for every paid Provider call, as information and never a gate; and access scoped by Brand Assignment.

## Operating Context

- Work follows the Production SOP V2 (plan/End_to_End_Realistic_AI_UGC_Workflow_V2.docx) and the workflow in plan/Platform_Overview.md: onboarding → Brand Kit and Approved Claims → Character and Voice → Campaign brief → Ad and Variant → Storyboard and Shot → Render Job → Take QC → assembly → Video Version → Final Video QC → Publication Package → Brand Approval → distribution → reporting.
- Characters are created inside Studio as Character Studies or imported from outside tools (ADR-0014).
- The Brand Mandate decides whether human QC and Brand Approval are required and whether Auto Publication is on (ADR-0011, ADR-0012).
- Media is vertical 9:16 video, reviewed in a player; Provider renders are slow and paid.
- Domain vocabulary is defined in GLOSSARY.md; architecture decisions in docs/adr/.

## Capabilities and Constraints

- Built today (checked in code 2026-12-25): the whole workflow above, from invitation and onboarding to publication and Performance Reports, plus Purge, audit, search and the Library Agency, where an Agency Admin or Agency-level Account Manager manages Agency-owned Characters and Voices (ADR-0008). It runs locally only.
- Not yet proven: production with live AI models. Providers are fakes by default; live ones are opt-in (ADR-0015).
- Instagram publishing and Insights run only against fakes, in development and test; no live adapter exists, and the publish worker refuses to start in any other environment.
- TikTok publication is a manual upload with recorded proof until its Direct Post audit passes.
- UI copy is Indonesian, addressing the user as "Anda"; trade terms and roles (Client, Brand, SKU, Take, Shot, Agency Admin…) stay in English, and the system terms in GLOSSARY.md "UI labels" use their plain Indonesian label (Brand Mandate is "Aturan persetujuan Brand").
- Cost totals are shown to the Agency Admin only and never block work (ADR-0013).
- Clients never see vendor prices, internal prompts or private production notes. QC scores are not shown; QC is PASS/FAIL.
- MFA is out of scope for now. One language (Indonesian) in the pilot.
- Stack in place: React, TypeScript, Vite, React Router, Tailwind CSS 4, shadcn/ui on Base UI, lucide icons.

## Brand Commitments

- Product name in the interface: **Studio**. The name and the design system in DESIGN.md are settled; UI work preserves them (confirmed 2026-12-23). The in-app product mark is `StudioMark`.
- Ad creative uses each Brand's own Brand Kit, never Studio's styling.

## Evidence on Hand

- No users, pilot results or usage data exist yet; pilot figures are targets, not evidence.
- No real Client assets, videos or testimonials are in the repository, and none may be committed. Use clearly fictitious sample Clients and Brands in designs; do not invent metrics, customers or claims.

## Product Principles

1. The video is the work: chrome recedes wherever media is being judged.
2. State is explicit: every Take, version and package shows where it is in the workflow, in words.
3. Brand isolation is visible: the current Client and Brand context is always clear.
4. Dense but calm for experts on desktop; simple and safe for approvers on a phone.
5. Irreversible and paid actions are deliberate, never a stray click.

## Accessibility & Inclusion

WCAG 2.2 AA: text 4.5:1, large text 3:1, control indicators 3:1, visible keyboard focus, 44 px primary touch targets, captions for media, keyboard alternatives for drag, reduced motion and 200% zoom (DESIGN.md).
