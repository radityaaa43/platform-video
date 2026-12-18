# Development plan for an AI video marketing platform for agencies

Delivery plan · 14 December 2026 · [Glossary](../GLOSSARY.md) · [Architecture decisions](../docs/adr/) · [Engineering standards](../ENGINEERING.md)

## 1. Outcomes to achieve

One Agency manages a Campaign from brief to report. The pilot tests two Clients and three Brands. An Editor imports a licensed Character and produces Shots. The QC Reviewer checks Takes and the final video. The Brand Approver approves the package if required by the Brand Mandate. The Publisher verifies accounts and publication results.

**Acceptance demonstration.** Build one Ad for a lipstick SKU. Assemble a 25-second Variant A from a presenter hook (0–4 s), packaging (4–8), application (8–15), swatch (15–20) and CTA (20–25). Fork the hook Shot for Variant B. Compare the two manifests, approvals and costs. S02–S05 must have identical Selected Take IDs. Only B incurs the new hook cost. Repeat the access checks as a user assigned to another Brand.

**Scope decision.** The pilot covers all 14 blueprint features at the minimum depth an agency can use. The distribution priority is Instagram Reels through an authorized account and a ready-to-post package for TikTok. The initial assumptions are organic distribution, one language, 9:16 format, and one agency. Paid advertising budget, SaaS customer billing, and selling the service to many agencies are decisions for later development. Project duration, team capacity, and test volume are planning estimates.

## 2. Delivery order and responsibilities

- **M1 · Two weeks.** The Go CLI, adapters and PostgreSQL tests exist. Use the [M1 benchmark](../docs/benchmarks/M1-provider-validation.md) for outstanding work, evidence and the route decision. Start Meta access in parallel. If AI remains unvalidated, start M2 with licensed Real Footage and re-evaluate the Provider monthly (ADR 0009).
- **M2 · Features 2–10 and 14.** Studio and Agency operations. Proof of completion consists of two Variants sharing four Shots, one traceable hook revision, a matching cost ledger, Approval and package export. Test isolation of two Clients and three Brands. Studio can be released on its own.
- **M3 · Features 11–12.** Demonstrate Instagram Reels on an authorized account and manual confirmation of the TikTok package. Record the live status separately if permission is still pending. Auto Publication (ADR-0012) ships here: Instagram Reels through the API, TikTok as an upload-ready package until the Direct Post audit passes.
- **M4 · Features 1 and 13.** The dashboard and report connect publication proof to the Variant and the metric source. Set the M2–M4 dates after measuring actual velocity during the first four weeks of M2.

One developer builds the platform. The product owner (PO), QC Reviewer, Brand Approver and Publisher supply business decisions and evidence. Record the commit, proof, remaining blockers and owner at each milestone. Report live, simulated and manually verified results separately.

### M2 build order for one developer

Deliver each step through the UI, Go service and PostgreSQL before broadening the next one. Run the acceptance example above throughout.

1. **Isolate two Clients and three Brands (2, 3).** Invite an Editor and Client Viewer. Import one private SKU reference. A direct ID, preview, search or export from another Brand must fail. Revoke an assignment and repeat.
2. **Assemble from licensed imports (4–9).** Pin rights and references. Build both Variants with shared Shots. Enforce PASS on every required aspect, reject stale saves, and compare manifests after a hook change. Include an External Finish with additional declared claims and check the actual file. Add the Brand Scene library and the Character Version lock gate (skin texture, reference angles, a test in two Scenes, saved Voice Version, lip-sync test; Workflow V2 Steps 01–05).
3. **Add paid generation with cost recording (7, 8, 14).** Connect a validated adapter through River. Until validation, exercise the same path with a fake. Race two submissions of the same operation and exercise rollback, timeout and repeated completion. Require one charge per billable operation and one shared Shot cost. Keep manual import available. Add the AI storyboard draft (the Editor still locks it) and Automated QC for Brands whose mandate waives human QC (ADR-0011); both call Providers on this path.
4. **Release Studio (9, 10).** Record a Brand-owned destination account and channel for each package before OAuth integration in M3. Check Final Video QC, mandate rules and export authorization. Change only the caption and prove that a new package needs fresh review with the same video checksum. Revoke a claim and block affected handoffs. Exercise ANY, ALL, no required Brand Approval and a Revision Request after an earlier approval.

At the four-week M2 checkpoint, record completed flows, work time, blocked time and remaining dependencies. Forecast M2–M4 from this evidence. If Meta access is delayed, continue Studio and manual distribution. Keep live Instagram acceptance open until an authorized post has a media ID.

## 3. Product backlog and acceptance evidence

These feature numbers are stable references across milestones. The label in parentheses gives the acceptance milestone.

1. **Agency dashboard (M4).** Account Manager filters by client, brand, owner, deadline, and held material. The approved and published counts can be traced to their source records. Count a Deliverable once per eligible Variant regardless of the number of approved packages or channels. Count published posts separately.
2. **Clients, brands, and team (M2).** The admin creates the client–brand structure, invites and revokes members, assigns roles, and tests two brands within one client. Restrictions apply to search, file access, export, and background jobs.
3. **Brand kit and SKU (M2).** The editor selects approved versions of the logo, packaging, swatches, and claims. A SKU change flags active material that requires review before publication.
4. **Campaign and brief (M2).** The Account Manager sets the goal, audience, channels, target duration, language, tone, CTA, Deliverable target, owner, deadline, default Character Version and SKUs. Two hook Variants share one Ad in the Campaign.
5. **Character and voice (M2).** The library stores the master, three angle references, voice ID or audio, pronunciation samples, channels and license period. Rights are checked at selection and again before publication.
6. **Storyboard (M2).** Shot cards can be reordered, duplicated, and locked as a version. Adding a variant records which shots are shared and which differ.
7. **AI engine and import (M2).** The editor gets a still, speech, talking clip or licensed import according to the shot type. Each result includes its origin, actual provider/model, parameters, and cost.
8. **Takes and Selective Regeneration (M2).** Regenerating an unchanged Shot adds a Take. Editing dialogue or action forks the Shot. Preview is read-only. Selecting a PASS Take changes only the active Variant’s next Storyboard Version.
9. **Finishing and QC (M2).** The editor arranges the sequence, audio, subtitles, music, CTA and cover. The encoded master can be played on a phone and traced to the source version.
10. **Portal and approval (M2).** Brand Approver gives timestamped comments, requests revisions or approves. Store the decision, time, Brand Approver identity, mandate, and package version.
11. **Social connection (M3).** Publisher connects accounts, checks the target account name, views the available permissions, and revokes or renews connections. Changing the destination creates a new Publication Package requiring fresh review.
12. **Calendar and publication (M3).** The schedule stores local time and UTC, the approved package, account, delivery attempts and results. For TikTok, record the Publisher, post ID, link and actual publication time. Manual and API-confirmed statuses are distinguished.
13. **Analytics and client reports (M4).** Link the post ID, variant, period, metric definition, and sync time. Test two destination posts for one Variant. Expect one Deliverable and two posts. Distinguish an unavailable metric from a measured zero. Compare hooks within equivalent channels and periods. Conversion requires an attributable campaign link or purchase event.
14. **Cost (M2).** Record the initial estimate, actual usage, costs still awaiting confirmation, and failed attempts. Costs are information, never a gate (ADR-0013); two parallel callbacks must not record the same cost twice. Vendor invoice reconciliation produces a correction trail.

## 4. Technical design to be built

A Go modular monolith backend at the repo root. The HTTP JSON API and CLI share application services with Go workers. React 19 and strict TypeScript in web/ use Vite, React Router, Tailwind CSS 4 and shadcn/ui. OpenAPI defines the contract. PostgreSQL 18 stores transactions, River handles the render and publish queues, private S3-compatible object storage stores media, and FFmpeg assembles video. The M1 CLI and M2 workers use the same adapters. Tooling choices and repo layout are detailed in ENGINEERING.md.

**Module boundaries.** The identity module manages invitations, Agency roles and Brand Assignments. The brand module owns assets, characters and licenses. The campaign module owns storyboards and their versions. The production module owns jobs, takes, and exports. The review module owns decisions. The distribution module owns accounts, schedules, and results. The reporting module reads event and cost data. Synchronous communication is used for short metadata changes. Paid calls, media processing, and statistics synchronization run in workers.

**Minimum data and consistency rules**

- One Agency serves multiple Clients. Use Brand Assignment and the explicit Agency Admin policy for access to Brand data (ADR 0008). Private preview links are short-lived.
- Product is a product line. SKU has a Product Reference Pack. A Brand's Approved Claim Version can cover the Brand, a Product or one or more SKUs. Asset Version, Character Version, Voice Version and Usage Grant record rights and validity periods. Media deletion follows Purge (ADR 0007).
- Campaign → Ad → Variant → Storyboard Version. Shot is owned by Ad, Take is owned by Shot. Render Job stores the inputs and the Provider ID. Video Version locks the manifest, audio, subtitles and checksum, including the source Storyboard Version for an external finish.
- Approval references one immutable Publication Package, one destination and the Brand Mandate version. Each Publication Intent references that package, its schedule and applicable decisions. Recheck current eligibility before dispatch.
- Store the Publication Intent and its River job in the same PostgreSQL transaction. A Publication Attempt records the operation key, external container or post ID, time and status. Reconcile ambiguous outcomes before retrying.
- A Cost Entry is attributed to Agency Overhead or to one Brand, plus a Campaign and Variant where they apply; totals are shown to the Agency Admin only. Report shared Shot costs once under their Ad. Show incremental costs per Variant. Preserve the original currency, units, exchange rate and conversion date.

**Operations contract.** The minimum API covers create campaign, create storyboard version, render shot, select take, export, submit for review, approve or request revision, connect account, schedule or cancel publication, check status, and read report. Every long-running operation returns a job ID. Storyboard or approval changes carry the last-read version so that concurrent edits do not overwrite other people's work. Access rights are checked before worker execution and when output is delivered.

**Statuses the operator must understand.** The creative flow moves from draft to production, Final Video QC, Brand Approval when required by the mandate, then approved or needs revision. The distribution flow starts from scheduling, media preparation, delivery, then confirmed published. Provide separate statuses for needs action, uncertain external status, failed, or cancelled. If a cancellation coincides with delivery, check the channel status before confirming the cancellation.

## 5. Engine development plan following Workflow V2

**Step 01–02: character.** The operator creates or refines the master outside the platform. The platform imports the result along with the Usage Grant. Select a portrait, three reference angles, and test continuity in two scenes. Store the master version used by each shot. The document's visual baseline uses GPT Image 2.

**Step 03: environment.** Use licensed character and environment references for keyframes. Check perspective, lighting, proportions, and hair on the still before paying for animation.

**Steps 04–05 · Voice and Talking Shot.** Design the Voice outside the platform. Use the pinned Voice Version for speech, check two Indonesian lines with a Brand name, numbers and pauses, then pass the verified audio to the Talking Video Provider. If the route fails, use a licensed human presenter with their own voice consistently across the hook and CTA (ADR 0009).

**Step 06–07: storyboard and product.** Start the brief at kickoff. Per shot, store the script, duration, method, references, and pass criteria. For each SKU, provide open/closed packaging photos, label close-ups, color samples and hand footage where relevant.

**Step 08–09: keyframe and interaction.** For reveals with small motion, test image-to-video. For hand contact, application on the lips, color proof and close-up logos, use real footage as the pilot route. Motion transfer can be tried with a separate experiment budget.

**Step 10–12: production, finishing and delivery.** Create the audio first, lock the duration, run independent shots, select takes, then encode the master and preview. Check the master after encoding so that subtitles, audio, or packaging details damaged by compression can be found.

**Experiments after the baseline.** Candidates from the SOP appendix include Qwen-Image-Edit for visuals, Wan2.2-S2V for the presenter, and Wan2.2-Animate for action. Compare them with the same references, iteration limits, and panel. The Provider experiment stages have their own timing, independent of delivery milestones. Stage 2 uses managed models billed per second. In stage 3, move one component to self-hosting only if accepted quality, total cost, hardware requirements, and operating time meet the agency's targets.

## 6. Quality, marketing and production economics testing

Run Naturalness Evaluation outside the app. It informs Provider replacement and new Production Route decisions. Routine package release uses QC and the Brand Mandate.

1. Before rating, freeze the sample, critical aspects, thresholds and exclusion rules. Randomize 24 AI Video Versions and 8 licensed human controls. Blind the Panel Raters to origin. Keep published disclosures intact.
2. Exclude a Panel Rater who scores 5 or more of the 8 controls at 2 or below. Replace excluded or missing ratings until each video has 3 valid independent ratings. A video is Natural if at least 2 rate it 4 or 5 overall and all critical aspects pass.
3. If fewer than 6 of 8 controls are Natural, invalidate the batch. For a valid batch, Human-like Rate = Natural AI videos / 24. Keep failures in the denominator and report the control result separately.
4. The earlier pilot target was 80% of 20 AI videos. Applying 80% to the current 24 requires at least 20 Natural AI videos. Treat this as a proposed adaptation and lock the decision rule with the PO before rating.

**Interpreting 99%.** Report the pass count, denominator, sampling method and uncertainty interval. Even a 24/24 result in the pilot only shows the result for that sample. A 99% population claim needs a follow-up study with a defined sample size and diversity. The publication requirements for every video still include stable identity, accepted synchronization, accurate product and color, caption legibility, claims consistent with the brief, and valid asset rights.

**Measuring the benefit to the agency.** At the start of the pilot, measure the manual working time from brief to approval on several similar jobs. During the pilot, separate active working time, provider wait time, and client wait time. Record the percentage of first takes accepted, hook revision time, cost per passing video, number of on-time deliverables, and the cost difference between variants. PO and the agency set the business thresholds at the end of M1 based on their service rates and target margin.

**Cost model.** Sum the costs of images, speech, provider video seconds, re-renders, encoding, storage, and transfer. Outside the MVP ledger, record editor working hours and the fixed cost allocation separately to calculate the cost of goods per video. Media cost per accepted second = total media attempt cost / unique duration of accepted clips. If nothing is accepted, report the cost with zero output. Avoid charging shared shot costs twice to campaigns.

**Example volume calculation, without vendor price assumptions.** For 20 videos with two AI shots × five seconds and an average of three paid takes per shot, the illustrative requirement is 600 billed video seconds, excluding images, TTS, storage, tax and editor work. Enter the actual prices per model and output type from M1. Cost never blocks a job. Track an exhausted Generation Limit as awaiting_limit_extension until an Editor extends it.

## 7. Channels, identity, and operations

- **Instagram.** Choose the login path that fits the pilot account and the channel requirements. Run permission checks from M1. The worker creates a container, waits until it is ready, calls publish, and stores the media ID before marking it as published. Use backoff and stop retries that require reauthorization. [Meta's official collection for Instagram](https://www.postman.com/meta/instagram/documentation/6yqw8pt/instagram-api) and [Publish Reel](https://www.postman.com/meta/instagram/request/gabnx7r/publish-reel).
- **TikTok.** The Direct Post guidance restricts use for internal utilities that only upload to accounts managed by the team. For this agency operation, the pilot prepares the video, text, cover, label instructions, reminders, and manual upload proof. Apply for the Direct Post audit now, ahead of M3, because review takes time (ADR-0012). Open Direct Post development when the use case, access and audit fit. The product experience must give users control and consent over the content being sent. [TikTok Content Sharing Guidelines](https://developers.tiktok.com/docs/en/content-sharing-guidelines).
- **Data and usage rights.** Store provider credentials in a secrets manager, channel tokens encrypted, and records of access and revocation. Retention parameters for masters, raw takes, provider cache and backups are set per client contract. When a contract ends, revoke access, stop schedules that have not been sent, and process export or deletion as agreed.
- **Environments.** Separate development, staging, and production along with their social accounts, credentials, data, and provider caps. Automated tests use fixtures and simulated adapters. Limited smoke tests use specially authorized accounts and funds.
- **Telemetry.** Monitor queue depth, wait time and render time, failure rate per provider, costs awaiting confirmation, token failures, missed schedules, and uncertain channel status. Assign an owner, a notification channel, and a runbook to every alarm.
- **Recovery.** Back up metadata and versioned media, restore on staging, then match manifests and checksums. During an outage, the operator can stop the publication workers per brand, keep the queue for reconciliation, and restore the application version without resending posts that are already published.

## 8. Testing and go-live decision

1. **End-to-end functional.** Account Manager creates a brief, the editor creates two variants, Brand Approver requests a revision then approves, the publisher hands over or publishes, and the report shows each result. Record evidence from the UI to the external ID or manual proof.
2. **Brand and role isolation.** Use test accounts assigned to different brands. Ensure that search, downloads, comments, schedule lists, and reports contain only permitted material. Revoke a member and check subsequent access. An isolation failure blocks the pilot.
3. **Versions and rights.** Change the script, SKU, caption and account after approval, each separately. Verify that the render or review requirements are calculated according to the change. Revoke an Approved Claim and expire a Voice grant after scheduling. Expect Publication Hold before dispatch, reconciliation during dispatch and a manual Takedown Task after publication. Test an External Finish too.
4. **Partial failure.** Simulate provider quota, timeout after submit, worker restart after publish, duplicate callbacks, revoked token and concurrent cancellation. Ensure that status is traceable, the queue is recoverable, and there are no unexplained duplicate costs or uploads.
5. **Capacity.** Set the target volume at kickoff. As an initial profile, run 10 simulated editors and 20 render requests mixed with publication jobs on staging. Record the p95 metadata response time, schedule delay, vendor queue, and remaining cap. Separate internal bottlenecks from vendor render time.
6. **UAT and release.** PO checks flow completeness, creative lead accepts publication quality, tech lead proves isolation and restore, publisher shows channel evidence, and the Account Manager reviews the costs. Findings of a wrong account, exposure of another client's data, publication of an unapproved version, or unresolved duplicate delivery block the affected path.
7. **Limited launch.** Enable one brand first with a cost limit and a publication switch per channel. Review incidents and costs daily during the first five working days. Expand to the next brand after the results are accepted and critical failures are closed. Keep a rollback procedure for the application and a separate correction procedure for content that is already published.

## 9. Team, capacity, and budget decisions

The active baseline uses one developer. The initial estimate of 5.5 FTE over 16 weeks becomes a historical comparison. After the first four weeks of M2, use the features actually accepted, working time and external blockers to estimate the M2–M4 dates.

**Project budgeting.** Labor cost = number of person-weeks per role × internal rate per role. Add vendor experiment costs per milestone, hosting, storage/transfer, asset licenses, footage production, and panel time. PO approves the first experiment limit at kickoff. After four weeks of M2, use the actual rates and the number of accepted attempts to prepare the pilot cash forecast and a cost range per video. Vendor rates, salaries, cloud, and audit duration have not been provided, so the total rupiah value must be filled in with agency data.

**Decision rhythm.** Account Manager maintains the backlog and the list of client blockers. Each milestone closes with a demo using licensed assets and a one-page report containing acceptance results, risks, actual costs, and decisions for the next milestone. Major changes to channels, the approval workflow, or AI models are estimated together with the feature owner before they enter the active milestone.

## 10. Risks and actions when assumptions fail

- **UI and API output differ.** The developer records the actual inputs and outputs during M1. Use another adapter or a controlled import for the affected step and record the cost/operator consequences.
- **Face or voice changes between scenes.** Creative lead locks the references and voice, runs short cross-scene tests and assesses previews before long renders.
- **Product demo is inaccurate.** The editor uses real packshots and footage. The QC Reviewer matches labels and colors against the SKU on the final master.
- **Client review is slow.** Account Manager sets the authorized Brand Approvers and a review deadline when receiving the brief. The dashboard shows work waiting on the client. The publication schedule waits for the applicable approval mandate.
- **Channel permission is late or revoked.** Publisher uses the ready-to-upload package and records the confirmation source. Engineering continues the studio and enables API delivery after account verification.
- **Cost or queue exceeds the cap.** Tech lead sets per-brand quotas and attempt limits. The editor can choose footage as an alternative. PO evaluates the cost of goods and operator time before expanding volume.
- **Pilot results are not representative enough.** QA separates evaluation samples from prompt-tuning material. Add product categories, skin tones, voice characters, and lighting conditions before drawing conclusions about cross-client quality.

## 11. Development after the pilot

**Next release, prioritized by pilot data.** If most of the time goes into revisions, prioritize storyboard templates per category, bulk hook/CTA variations and asset reuse. If the queue becomes a constraint, prioritize inter-client quotas, provider routing, and GPU benchmarks. If distribution becomes the bottleneck, add one channel based on brand demand and evidence of publication permission and insight data.

**Product expansion.** Evaluate multilingual support with pronunciation tests, paid ads with their own permissions and media budget, conversion attribution through agreed links and events, and multi-agency SaaS with additional isolation, onboarding, billing and customer support. PO orders the follow-up backlog by working hours saved, increase in accepted deliverables, and margin per client.

**M1 handoff.** Record the selected route, evidence gaps, Meta access status and owner of each outstanding check in the [benchmark](../docs/benchmarks/M1-provider-validation.md).

## Project references

- [Platform blueprint](Blueprint_Platform_Video_Marketing.md) for scope and [platform overview](Platform_Overview.md) for the workflow.
- [Production SOP V2](End_to_End_Realistic_AI_UGC_Workflow_V2.docx) for the manual baseline and QC examples.
