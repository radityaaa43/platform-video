# Platform Overview — AI Video Marketing Platform for Agency

Product and implementation baseline · Go backend revision · 13 December 2026

## 1. Purpose and scope

An end-to-end web platform for one Agency that manages video marketing for many Clients and Brands. The platform connects AI Creative Studio, Agency Management and Marketing Operations from brief through results measurement. Workflow V2 is the production quality baseline; the application orchestrates the proven steps through Provider APIs and provides controlled import when needed.

Phased pilot M1–M4: one Agency, two Clients, three Brands, one language (Indonesian), vertical 9:16 video, organic distribution, and all four pilots: production, agency operations, distribution and marketing. The initial pilot uses one lipstick SKU, one Character, a 25-second video and two hook Variants. Scope is not limited to cosmetics.

Companion documents:
- [Video Marketing Platform Blueprint](Blueprint_Platform_Video_Marketing.md)
- [Video Marketing Agency Platform Development Plan](Development_Plan_Video_Marketing_Agency_Platform.md)
- End-to-End Realistic AI UGC Workflow V2 (production SOP document).
- GLOSSARY.md and the ADRs in the repository are the reference for terminology and architecture decisions; this overview does not replace those documents.

Use GLOSSARY.md for terms, ADRs for decisions and ENGINEERING.md for implementation.

## 2. User roles

- **Agency Admin**: configuration of the Agency, access, Clients, Brands, Categories, Providers, policies and budgets.
- **Account Manager**: Client onboarding and briefs, assignments, Campaigns, deadlines, communication, comments and monitoring.
- **Editor**: designs the storyboard, Characters, media, Shots, Takes, assembly and revisions; accesses only assigned Brands.
- **QC Reviewer**: Take QC and Final Video QC based on PASS/FAIL per critical aspect.
- **Brand Approver**: approves or requests revision of a Publication Package according to the Brand Mandate and Brand Assignment. Login required.
- **Publisher**: account connections, schedules, distribution, manual confirmation and Takedown Tasks.
- **Panel Rater**: independent rater in Naturalness Evaluation; is not told the source identity of the videos during the test.

One user may hold several roles if authorized. An Editor may run QC on their own Takes if the Brand Mandate allows it; the maker and the checker are recorded. The Brand Mandate can require Segregation of Duties. The Account Manager has no separate approval by default.

## 3. End-to-end platform workflow

```mermaid
flowchart TD
    A[Agency, Client and Brand Onboarding] --> B[Brand Kit, Product and Approved Claim]
    B --> C[Character and Voice Studio]
    C --> D[Campaign Brief]
    D --> E[Ad and Variant]
    E --> F[Storyboard Version and Shot]
    F --> G[Render Job via Provider or media import]
    G --> H[Take QC]
    H -->|FAIL| G
    H -->|PASS| I[Selected Take]
    I --> J[Auto Assembly or External Finish]
    J --> K[Final Video QC]
    K -->|FAIL| F
    K -->|PASS| L[Publication Package]
    L --> M{Approval mandate met?}
    M -->|Revision Request| F
    M -->|Yes| N[Scheduling and Publishing]
    N --> O[Analytics and Client Reporting]
    O --> P[Creative Optimization]
    P --> D
```

### 3.1 Client and Brand onboarding

The Agency Admin or Account Manager creates the Agency → Client → Brand structure, invites members, grants Brand Assignments, and sets the Brand Mandate, Brand Budget and roles. Assets and jobs may only be accessed by authorized parties, including when executed by a background worker.

The versioned Brand Mandate governs QC, Brand Approval (ANY or ALL; default ANY), the authorized Brand Approvers, Publishers, Segregation of Duties, usage rights and the Brand Budget reference. A Campaign may use an allocated cap under the Brand Budget without exceeding the applicable limit.

### 3.2 Brand Kit and Product onboarding

A Product is a product line. Each SKU has its own Product Reference Pack, including labels, swatches and licensed footage. The Brand Kit stores the Brand identity, language style, logo and CTA.

An Approved Claim is owned by a Brand, scoped to the whole Brand or to one/several Products/SKUs. A Claim has versions, supporting sources, a status and a validity period. Scripts/Shots and Publication Packages must explicitly reference the Approved Claims used; they must not merely store free text.

Product Category is managed by the Agency as a flat taxonomy. Exclusive Usage Grants are checked by the intersection of category IDs and periods, not by hierarchy or semantic guesses about competitors. A category that covers several Products can be owned by one Brand.

### 3.3 Character and Voice Studio

Use Character as the domain term, not Avatar, Model or Influencer as synonyms. AI Model and Provider product names may keep their official technical terms.

Operators create the master, angle references and voice outside the platform following SOP Steps 01–04. The Editor imports the Character Version, Voice Version, pronunciation test results and Usage Grant for use in Campaigns.

By default a Character is Brand-exclusive; an Agency-owned Character can be licensed with a Usage Grant. The system rejects prohibited overlaps of category and period exclusivity. There is no automatic cross-Brand use.

A Character Version has one default Voice Version per language. Face rights and Voice rights are managed separately. The Campaign sets the default version for each Character, then the Ad/Variant uses the locked version; an explicit upgrade creates a revision and does not change past production. The actual Voice Version and Product Asset Version are also locked in production.

### 3.4 Campaign and Ad

The Account Manager creates the brief: objective, audience, Product/SKU, Approved Claims, target deliverables, language, channels, deadline and Campaign Budget. The Editor uses the brief to build the Ad, that is, one creative concept and base script. A Variant changes the hook, CTA or creative approach; additional formats and languages are post-MVP expansion.

### 3.5 Storyboard and Shot

The Editor builds the storyboard in an editable draft. A Storyboard Version is an immutable snapshot used by the Render Job/assembly and prevents concurrent changes from overwriting results. The snapshot includes the Shot order, script, scene length, references, Production Route, asset versions, Selected Take (if available), trims and acceptance criteria.

A Shot is owned by an Ad and can be referenced by several Variants. A change to dialogue or visual instructions creates a new Shot with forked_from_shot_id. Old Takes stay with the original Shot. Trims, order and Take selection are stored on the Storyboard Version.

### 3.6 AI Production Engine

The Go worker uses the assets imported from Steps 01–04 and orchestrates production per Shot. Choose a Production Route per Shot:

- Full-AI Generation: all Shot media from AI, if the result passes QC.
- Hybrid Generation: a combination of AI and real footage.
- Real Footage: import of licensed original media.
- Motion Transfer: animation based on a licensed motion reference.

The baseline chooses an AI talking Character for the presenter, and real footage for packshots, hand/lip contact, demonstrations or difficult color proof. Full-AI for complex interactions is used only after benchmarks and QC prove it.

A Render Job stores the input snapshot, Provider/AI Model version, parameters, external job ID, status, cost/reservation, output and failures. Use a Provider Adapter for image, voice, talking clip and animation; test the actual API capabilities (do not assume UI and API parity). Audio is created first to lock timing; run independent Shots in parallel according to quota/cap. Controlled import is available when the API does not yet meet the need. Retries are limited, and an uncertain external status must be reconciled before a paid retry.

### 3.7 Take QC, selection and Selective Regeneration

A Take is one candidate result of generation or import for a Shot. A Take is immutable and every attempt, including failed ones, is recorded. The QC Reviewer decides PASS/FAIL per critical aspect, not a 1–5 score. Aspects include identity, lip-sync, apparent visual naturalness, product accuracy, interaction, artifacts and asset rights.

The Editor picks the Selected Take from PASS candidates. A draft may not yet have a Selected Take; a storyboard to be used for assembly requires exactly one Selected Take on every Shot. A change of selection produces a new Storyboard Version. Selective Regeneration always creates a new Take and reschedules only the affected dependencies.

A shared Shot that gets a new Take does not automatically change old Video Versions: the Editor chooses whether a given Variant uses the new candidate. If a previous Take is proven to have a critical defect, apply a Publication Hold or Takedown Task to the affected publications even though the old version is immutable.

### 3.8 Assembly and finishing

Auto-assembly via an FFmpeg template: Shot order, trims, speech/VO, licensed music, subtitles, CTA overlay and AI Disclosure; master output 1080×1920, 30 fps, MP4 H.264 as the initial target, plus preview, cover, captions and manifest. The UI provides basic editing controls; a browser-based professional timeline editor is outside the MVP.

A Video Version is an immutable output together with its metadata, checksum, Storyboard Version, manifest and provenance. For internal assembly, the manifest links the Selected Takes and the assets actually used. External Finish allows exporting assets for finishing in DaVinci and importing the result. An external finish Video Version references the base Storyboard Version and records additional assets/claims and metadata; the base manifest does not guarantee that the final content is identical. Final Video QC must check the actual result. A relevant Take change requires re-finishing, not automatic propagation.

### 3.9 Final Video QC and Approval

The QC Reviewer checks the entire actual video: identity, continuity, product/color/scale, audio, lip-sync, subtitles, claims, usage rights, disclosure, framing and technical specifications. All critical aspects must PASS; an average score cannot cover a critical failure. Final Video QC PASS is the default internal acceptance gate. The Account Manager can view and comment. Additional internal approval is a future option.

A Publication Package is an immutable snapshot of the Video Version, caption, cover, AI Disclosure, target accounts and channels, and Approved Claim/usage rights dependencies. Approval references the package version and the applicable mandate, not the Variant, which can change. The Brand Approver logs in, gives timestamped comments, and approves or requests revision; all decisions are recorded.

ANY (default) means at least one authorized Brand Approver; ALL means every party must approve. A valid Revision Request from any approver blocks publication and returns the package to revision. A change to caption/cover/account can create a new package without re-rendering the video; a video change creates a new Video Version. Both require the applicable approval again.

### 3.10 Scheduling and publishing

The Publisher creates a Publication Intent per account, channel and time from a Publication Package that satisfies the Brand Mandate. The final check covers approval, face/voice/asset rights, Approved Claims, AI Disclosure, QC status, quota and account authorization.

- Instagram Reels: account authorization, container, ready status, publish and actual media ID if permission is available.
- TikTok: MP4 package, caption, cover, disclosure instructions, reminder and manual confirmation in the form of a link/air time. Does not rely on Direct Post in the MVP for the agency's internal use case.

Store intents and queue events atomically (transactional outbox), Publication Attempts and uncertain status; reconcile before retry. If an account is not yet available, the studio and manual package can still be used. Manual status is distinct from API confirmation.

**Rights/claim changes after scheduling:** dependency analysis finds all affected Video Versions/Publication Packages (including External Finish from base references and additional declarations). Not yet sent → Publication Hold; being sent → status reconciliation; already live → Takedown Task for the Publisher (manual action and confirmation, no automatic deletion). Notification and audit trail are mandatory. A previous approval does not remove the need for revalidation.

### 3.11 Analytics, Client Reporting and optimization

Link publication confirmations/post IDs to the Publication Package, Video Version and Variant. Store Metric Snapshots with source, definition and sync time; data that is not yet available must not be treated as zero. Compare views, engagement, retention/spot completion, and conversions if attribution is available. Variant comparison accounts for channel, period and audience distribution; it is not a causal claim without controls.

The Agency Dashboard tracks target deliverables, deadlines, stalled reviews, cost and live status; a Client sees only reports and materials of the assigned Brands. Creative optimization uses this data for the next brief, hook, CTA, template or Provider choice.

## 4. Concrete example: Rose Lipstick

One Campaign: Rose Lipstick Launch. One Ad; Character Nadia v1 and Voice Indonesia v1 locked; SKU and claims approved; 9:16, 25 seconds. The presenter script is promotional, not a fabricated testimonial about personal experience.

| Shot | Duration | Activity | Initial Production Route |
| --- | --- | --- | --- |
| S01 | 0–4 s | Presenter hook | AI talking Character |
| S02 | 4–8 s | Product Reveal | Real Footage |
| S03 | 8–15 s | One product swipe | Real Footage |
| S04 | 15–20 s | Swatch/true color result | Real Footage |
| S05 | 20–25 s | Presenter CTA | AI talking Character |

Variants A and B differ only in the hook. Variant B references the same S02–S05 media, so only the new hook needs Generate/Select Take. Re-rendering the hook does not change the already approved Video Version A. If S03 is critically invalid, a Hold applies to all affected materials. The revision records the additional cost, goes back to QC and approval, and is then scheduled.

## 5. Concise domain model and invariants

- Agency → Client → Brand; Brand Assignment binds access per Brand.
- Brand → Product/SKU, Approved Claim, Product Category, Brand Mandate, Brand Budget, Social Account.
- Character/Voice and Asset have Versions and Usage Grants that can be revoked/expire.
- Brand → Campaign → Ad → Variant → Storyboard Version. A Shot is owned by an Ad and can be shared across Variants; Shot → Take; the Selected Take is recorded per storyboard snapshot.
- Storyboard Version → Video Version (internal assembly or external finish) → Publication Package → Approval / Publication Intent / Publication Attempt → Metric Snapshot.
- Render Job, Budget Reservation and Cost Entry are linked to Campaign/Shot/Take. The cap must be reserved atomically before a job is submitted; store failed costs and reconciliation status.
- Publication Hold and Takedown Task reference dependencies and the actual publication status.

Invariant: no old media is overwritten; approval does not move automatically to a new version; no cost without a trace; no distribution to unauthorized accounts/Brands; a rights/claim change blocks affected materials; every ambiguous publish/retry is reconciled.

## 6. Naturalness Evaluation

Operational QC is PASS/FAIL on Takes and the final video. Naturalness Evaluation is separate from QC/Approval and is done periodically on samples by independent Panel Raters with a 1–5 score. It does not hold back delivery of each video, but can serve as an acceptance gate for a pilot/provider/Production Route.

The off-platform pilot protocol uses a form and spreadsheet with 24 AI videos + 8 licensed human videos as controls, randomized and blind, 3 valid Panel Raters per video, Natural if at least 2 give 4/5 or 5/5. The panel is valid if at least 6/8 control videos are Natural. A rater who gives ≤2 on more than half of the controls may be excluded only under rules locked before the session, and is replaced if there are fewer than three valid ratings. Report the sample, numerator, denominator, uncertainty, dimensions and failures. The pilot threshold is not proof of 99%; a 99% Human-like Rate is a population evaluation ambition that requires a representative sample and further study. CTR/CVR do not replace realism assessment.

## 7. Cost and operational capability

The Cost Ledger accounts for Provider usage and tracked direct external production costs, from estimate, reservation, confirmed cost and failure through to correction. Report cost per Take, Video Version, Variant, Campaign, Brand and Client, including rejected attempts. The Brand Budget is the single source of truth referenced by the Brand Mandate; the Campaign Budget is limited by the Brand allocation/cap. The experiment cap of Rp2–5 million/month is a proposal, not an actual rate. Billing, selling price, margin, invoices and SaaS billing are outside the MVP. Also measure operator time, footage cost, hosting and labor cost separately during the pilot's economic evaluation. The Client dashboard does not show internal vendor breakdowns.

## 8. Implementation architecture

- Go modular monolith backend at the repo root. The HTTP JSON API and the CLI share application services with the Go workers. React 19 and strict TypeScript in web/ use Vite, React Router, Tailwind CSS 4 and shadcn/ui. OpenAPI defines the contract. PostgreSQL stores transactions, River handles the render and publish queues, private S3-compatible object storage stores media, and FFmpeg assembles videos.
- Modules for identity/authorization, Brand & assets, Campaign/storyboard, production, review, distribution, reporting and cost management; contracts between modules are clear.
- Store River jobs and domain changes in a single PostgreSQL transaction. Separate the render and publish workers. Reconcile uncertain Provider results before retry.
- Provider abstraction: proprietary API baseline → managed open-source inference → self-hosting once benchmarks prove economic, quality and operational benefit. Cloud CPU for orchestrator/encoding; on-demand GPU if experiments actually require it.
- PostgreSQL 18 integration tests for transaction behavior, constraints, JSONB and concurrency; an in-memory database does not replace these tests.
- Private previews and restricted file access; access is also checked in workers/exports. Versioned backups of metadata and media, restore and checksum tests; observability and runbooks.

## 9. MVP scope and milestones

All 14 features: Agency Dashboard; Client/Brand/Team; Brand Kit & SKU; Campaign/Brief; Character/Voice; Storyboard; AI Engine & Import; Take/Selective Regeneration; Finishing/QC; Client Portal/Approval; Social Account; Calendar/Publishing; Analytics/Reporting; Budget/Cost.

- **M1 · Two weeks.** Validate Go adapters for Voice and Talking Video through cmd/provider-check. Store the audio checksum, Take, cost, latency, rights and Take QC results for Indonesian. Start the Meta access application. If no external audio adapter has passed QC yet, M2 uses Real Footage of a licensed actor with their own voice.
- **M2 · Features 2–10 and 14.** Studio and Agency operations. Evidence of completion: two Variants sharing four Shots, one traceable hook revision, a matching cost ledger, Approval and package export. Test isolation of two Clients and three Brands. The Studio can be released on its own.
- **M3 · Features 11–12.** Demonstrate Instagram Reels on an authorized account and manual confirmation of a TikTok package. Record live status separately if permission is still pending.
- **M4 · Features 1 and 13.** The dashboard and reports connect proof of airing to Variants and metric sources. Set the M2–M4 dates after measuring actual velocity during the first four weeks of M2.

Channel access and collection of licensed assets start in M1. The 16-week plan is a historical point of comparison.

## 10. Application navigation

1. Agency Dashboard
2. Clients & Brands (Brand Mandate, Team Assignment)
3. Product Library (Product Category, Asset Version and Approved Claim)
4. Character & Voice Studio (Usage Grant and Version)
5. Campaign Manager (Ad and Variant)
6. Video Production Studio (Storyboard, Shot, Take)
7. Video Finishing (Auto Assembly and External Finish)
8. Quality & Approval (QC, Publication Package, revision)
9. Publishing Calendar (Publication Hold and Takedown Task)
10. Analytics & Reports (Metric Snapshot and Variant)
11. Cost Management (Budget Reservation and Cost Entry)
12. Administration (roles, policy, Provider, audit)

Principle: Brief → Create → Generate → Validate → Approve → Publish → Measure → Optimize. Decisions and audit are preserved throughout the flow; the choice of model, media, rights, quality and cost is traceable.
