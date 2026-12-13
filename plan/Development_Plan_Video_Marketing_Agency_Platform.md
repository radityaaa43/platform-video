# Development plan for an AI video marketing platform for agencies

Go backend revision · 13 December 2026 · Domain terms follow [GLOSSARY.md](../GLOSSARY.md). Technical decisions follow [ADR](../docs/adr/).

## 1. Outcomes to achieve

One Agency manages a Campaign from brief to report. The pilot tests two Clients and three Brands. An Editor imports a licensed Character and produces Shots. The QC Reviewer checks Takes and the final video. The Brand Approver approves the package if required by the Brand Mandate. The Publisher verifies accounts and publication results.

**Acceptance demonstration.** Use one lipstick SKU, one character, one 25-second video, and two opening versions. The initial sequence consists of a presenter hook (0–4 seconds), packaging introduction (4–8), one product swipe (8–15), real swatch (15–20), and presenter CTA (20–25). Replace the opening line. The proof that revision works is that the other four scenes use the same assets, the additional cost is recorded, and the new version returns to the Brand Approver. Then run a second flow with different users and brand assets.

**Scope decision.** The pilot covers all 14 blueprint features at the minimum depth an agency can use. The distribution priority is Instagram Reels through an authorized account and a ready-to-post package for TikTok. The initial assumptions are organic distribution, one language, 9:16 format, and one agency. Paid advertising budget, SaaS customer billing, and selling the service to many agencies are decisions for later development. Project duration, team capacity, and test volume are planning estimates.

## 2. Delivery order and responsibilities

- **M1 · Two weeks.** Validate the Go adapters for Voice and Talking Video via cmd/provider-check. Store the audio checksum, Take, cost, latency, rights and Take QC result for Indonesian. Start the Meta access request. If no external audio adapter has passed QC yet, M2 uses Real Footage of a licensed actor with their own voice.
- **M2 · Features 2–10 and 14.** Studio and Agency operations. Proof of completion consists of two Variants sharing four Shots, one traceable hook revision, a matching cost ledger, Approval and package export. Test isolation of two Clients and three Brands. Studio can be released on its own.
- **M3 · Features 11–12.** Demonstrate Instagram Reels on an authorized account and manual confirmation of the TikTok package. Record the live status separately if permission is still pending.
- **M4 · Features 1 and 13.** The dashboard and report connect publication proof to the Variant and the metric source. Set the M2–M4 dates after measuring actual velocity during the first four weeks of M2.

One developer carries out the implementation. PO, QC Reviewer, Brand Approver and Publisher participate according to their business roles. Assets and permissions are prepared from M1.

## 3. Product backlog and acceptance evidence

Feature numbers follow the blueprint. The M label indicates the acceptance milestone.

1. **Agency dashboard (M4).** Account manager filters by client, brand, owner, deadline, and held material. The approved and published counts can be traced to the list of videos that make them up.
2. **Clients, brands, and team (M2).** The admin creates the client–brand structure, invites and revokes members, assigns roles, and tests two brands within one client. Restrictions apply to search, file access, export, and background jobs.
3. **Brand kit and SKU (M2).** The editor selects approved versions of the logo, packaging, swatches, and claims. An SKU change flags active material that requires review before publication.
4. **Campaign and brief (M2).** Account manager sets the message, audience, deliverable targets, channels, owner, deadline, and cost. A/B variants have their own identity and share a parent campaign.
5. **Character and voice (M2).** The library stores the master, three angle references, voice ID or audio, pronunciation samples, channels and license period. Rights are checked at selection and again before publication.
6. **Storyboard (M2).** Shot cards can be reordered, duplicated, and locked as a version. Adding a variant records which shots are shared and which differ.
7. **AI engine and import (M2).** The editor gets a still, speech, talking clip or licensed import according to the shot type. Each result includes its origin, actual provider/model, parameters, and cost.
8. **Take and selective revision (M2).** The editor compares candidates and selects a take. Changing the hook leaves the asset identity of the other four shots unchanged. One change to variant B does not change the result of A.
9. **Finishing and QC (M2).** The editor arranges the sequence, audio, subtitles, music, CTA and cover. The encoded master can be played on a phone and traced to the source version.
10. **Portal and approval (M2).** Brand Approver gives timestamped comments, requests revisions or approves. Store the decision, time, Brand Approver identity, mandate, and package version.
11. **Social connection (M3).** Publisher connects accounts, checks the target account name, views the available permissions, and revokes or renews connections. An account change requires an approval check.
12. **Calendar and publication (M3).** The schedule stores local time and UTC, the approved package, account, delivery attempts and results. The manual feature records who uploaded along with link evidence. Manual and API-confirmed statuses are distinguished.
13. **Analytics and client reports (M4).** Link the post ID, variant, period, metric definition, and sync time. Compare hooks within equivalent channels and periods. Conversion requires an attributable campaign link or purchase event.
14. **Budget and cost (M2).** Record the initial estimate, reservations, actual usage, costs still awaiting confirmation, and failed attempts. Two parallel jobs must not use the same remaining budget. Vendor invoice reconciliation produces a correction trail.

## 4. Technical design to be built

A Go modular monolith backend at the repo root. The HTTP JSON API and CLI share application services with Go workers. React 19 and strict TypeScript in web/ use Vite, React Router, Tailwind CSS 4 and shadcn/ui. OpenAPI defines the contract. PostgreSQL stores transactions, River handles the render and publish queues, private S3-compatible object storage stores media, and FFmpeg assembles video. The M1 CLI and M2 workers use the same adapters. Tooling choices and repo layout are detailed in ENGINEERING.md.

**Module boundaries.** The identity module manages memberships and assignments. The brand module owns assets, characters and licenses. The campaign module owns storyboards and their versions. The production module owns jobs, takes, and exports. The review module owns decisions. The distribution module owns accounts, schedules, and results. The reporting module reads event and cost data. Synchronous communication is used for short metadata changes. Paid calls, media processing, and statistics synchronization run in workers.

**Minimum data and consistency rules**

- Agency, Client, Brand, Membership, and BrandAssignment provide the context for every request. The backend determines access from the user's identity and the stored relations. Private preview links have a limited lifetime.
- Product is a product line. SKU has a Product Reference Pack. A Brand's Approved Claim Version can cover the Brand, a Product or an SKU. Asset Version, Character Version, Voice Version and Usage Grant record rights and validity periods. Media deletion follows Purge (ADR 0007).
- Campaign → Ad → Variant → Storyboard Version. Shot is owned by Ad, Take is owned by Shot. Render Job stores the inputs and the Provider ID. Video Version locks the manifest, audio, subtitles and checksum, including the source Storyboard Version for an external finish.
- Approval references an immutable PublicationPackage that covers the VideoVersion, caption, cover, AI Disclosure, account, and channel. PublicationIntent references that package, the schedule, and the approval version. The final check covers the token, permissions, asset rights and material changes.
- PublicationAttempt stores the internal operation key, external container/post ID, time, and status. Store the intent and the queue event atomically through the transactional outbox pattern. Internal job deduplication and reconciliation of uncertain external responses are handled separately.
- BudgetReservation, CostEntry, and MetricSnapshot support reconciliation and reporting. Each CostEntry has one cost owner (Agency, Brand, or Campaign) without duplication; shared Shot costs are recorded once at the Ad level, and allocation per Variant is only a report view. Store the provider's original currency and unit. If the report uses rupiah, record the agreed exchange rate and conversion date.

**Operations contract.** The minimum API covers create campaign, create storyboard version, render shot, select take, export, submit for review, approve or request revision, connect account, schedule or cancel publication, check status, and read report. Every long-running operation returns a job ID. Storyboard or approval changes carry the last-read version so that concurrent edits do not overwrite other people's work. Access rights are checked before worker execution and when output is delivered.

**Statuses the operator must understand.** The creative flow moves from draft to production, Final Video QC, Brand Approval when required by the mandate, then approved or needs revision. The distribution flow starts from scheduling, media preparation, delivery, then confirmed published. Provide separate statuses for needs action, uncertain external status, failed, or cancelled. If a cancellation coincides with delivery, check the channel status before confirming the cancellation.

## 5. Engine development plan following Workflow V2

**Step 01–02: character.** The operator creates or refines the master outside the platform. The platform imports the result along with the Usage Grant. Select a portrait, three reference angles, and test continuity in two scenes. Store the master version used by each shot. The document's visual baseline uses GPT Image 2.

**Step 03: environment.** Use licensed character and environment references for keyframes. Check perspective, lighting, proportions, and hair on the still before paying for animation.

**Step 04–05: voice and talking avatar.** Test ElevenLabs Voice Design and the HeyGen Avatar 4 path shown in the document. For each API route, store the actual test results. Check the articulation of brand names, numbers, pauses, expression, and lip-sync on two Indonesian sentences. Provide audio import or an editor take while the automated path has not yet reached pilot quality.

**Step 06–07: storyboard and product.** Start the brief at kickoff. Per shot, store the script, duration, method, references, and pass criteria. For each SKU, provide open/closed packaging photos, label close-ups, color samples and hand footage where relevant.

**Step 08–09: keyframe and interaction.** For reveals with small motion, test image-to-video. For hand contact, application on the lips, color proof and close-up logos, use real footage as the pilot route. Motion transfer can be tried with a separate experiment budget.

**Step 10–12: production, finishing and delivery.** Create the audio first, lock the duration, run independent shots, select takes, then encode the master and preview. Check the master after encoding so that subtitles, audio, or packaging details damaged by compression can be found.

**Experiments after the baseline.** Candidates from the SOP appendix include Qwen-Image-Edit for visuals, Wan2.2-S2V for the presenter, and Wan2.2-Animate for action. Compare them with the same references, iteration limits, and panel. Stage 2 uses managed models billed per second. In stage 3, move one component to self-hosting only if accepted quality, total cost, hardware requirements, and operating time meet the agency's targets.

## 6. Quality, marketing and production economics testing

A panel outside the application uses 24 AI videos and 8 licensed human controls. Randomize and hide the source. Use 3 valid Panel Raters per video. Natural requires at least two scores of 4 or 5. Exclude raters who give a score of ≤2 on more than half of the controls, and replace them if needed. A batch is valid when at least six controls are Natural. Lock the protocol before the session. The panel measures periodic samples.

**Interpreting 99%.** Report the pass count, denominator, sampling method and uncertainty interval. Even a 24/24 result in the pilot only shows the result for that sample. A 99% population claim needs a follow-up study with a defined sample size and diversity. The publication requirements for every video still include stable identity, accepted synchronization, accurate product and color, caption legibility, claims consistent with the brief, and valid asset rights.

**Measuring the benefit to the agency.** At the start of the pilot, measure the manual working time from brief to approval on several similar jobs. During the pilot, separate active working time, provider wait time, and client wait time. Record the percentage of first takes accepted, hook revision time, cost per passing video, number of on-time deliverables, and the cost difference between variants. PO and the agency set the business thresholds at the end of sprint 1 based on their service rates and target margin.

**Cost model.** Sum the costs of images, speech, provider video seconds, re-renders, encoding, storage, and transfer. Record editor working hours and the fixed cost allocation separately to calculate the cost of goods per video. Media cost per accepted second = total media attempt cost / unique duration of accepted clips. If nothing is accepted, report the cost with zero output. Avoid charging shared shot costs twice to campaigns.

**Example volume calculation, without vendor price assumptions.** For 20 videos with two AI shots × five seconds and an average of three paid takes per shot, the illustrative requirement is 600 billed video seconds, excluding images, TTS, storage, tax and editor work. Enter the actual prices per model and output type from sprint 1. When the budget runs out, hold new jobs and complete the reconciliation of reservations that are still open.

## 7. Channels, identity, and operations

- **Instagram.** Choose the login path that fits the pilot account and the channel requirements. Run permission checks from sprint 1. The worker creates a container, waits until it is ready, calls publish, and stores the media ID before marking it as published. Use backoff and stop retries that require reauthorization. [Meta's official collection for Instagram](https://www.postman.com/meta/instagram/documentation/6yqw8pt/instagram-api) and [Publish Reel](https://www.postman.com/meta/instagram/request/gabnx7r/publish-reel).
- **TikTok.** The Direct Post guidance restricts use for internal utilities that only upload to accounts managed by the team. For this agency operation, the pilot prepares the video, text, cover, label instructions, reminders, and manual upload proof. Open Direct Post development when the use case, access and audit fit. The product experience must give users control and consent over the content being sent. [TikTok Content Sharing Guidelines](https://developers.tiktok.com/docs/en/content-sharing-guidelines).
- **Data and usage rights.** Store provider credentials in a secrets manager, channel tokens encrypted, and records of access and revocation. Retention parameters for masters, raw takes, provider cache and backups are set per client contract. When a contract ends, revoke access, stop schedules that have not been sent, and process export or deletion as agreed.
- **Environments.** Separate development, staging, and production along with their social accounts, credentials, data, and provider caps. Automated tests use fixtures and simulated adapters. Limited smoke tests use specially authorized accounts and funds.
- **Telemetry.** Monitor queue depth, wait time and render time, failure rate per provider, costs awaiting confirmation, token failures, missed schedules, and uncertain channel status. Assign a PIC, a notification channel, and a runbook to every alarm.
- **Recovery.** Back up metadata and versioned media, restore on staging, then match manifests and checksums. During an outage, the operator can stop the publication workers per brand, keep the queue for reconciliation, and restore the application version without resending posts that are already published.

## 8. Testing and go-live decision

1. **End-to-end functional.** Account manager creates a brief, the editor creates two variants, Brand Approver requests a revision then approves, the publisher hands over or publishes, and the report shows each result. Record evidence from the UI to the external ID or manual proof.
2. **Brand and role isolation.** Use test accounts assigned to different brands. Ensure that search, downloads, comments, schedule lists, and reports contain only permitted material. Revoke a member and check subsequent access. An isolation failure blocks the pilot.
3. **Versions and rights.** Change the script, SKU, caption and account after approval, each separately. Verify that the render or review requirements are calculated according to the change. Test character rights that expire between scheduling time and publication time.
4. **Partial failure.** Simulate provider quota, timeout after submit, worker restart after publish, duplicate callbacks, revoked token and concurrent cancellation. Ensure that status is traceable, the queue is recoverable, and there are no unexplained duplicate costs or uploads.
5. **Capacity.** Set the target volume at kickoff. As an initial profile, run 10 simulated editors and 20 render requests mixed with publication jobs on staging. Record the p95 metadata response time, schedule delay, vendor queue, and remaining cap. Separate internal bottlenecks from vendor render time.
6. **UAT and release.** PO checks flow completeness, creative lead accepts publication quality, tech lead proves isolation and restore, publisher shows channel evidence, and the budget owner accepts the costs. Findings of a wrong account, exposure of another client's data, publication of an unapproved version, or unresolved duplicate delivery block the affected path.
7. **Limited launch.** Enable one brand first with a cost limit and a publication switch per channel. Review incidents and costs daily during the first five working days. Expand to the next brand after the results are accepted and critical failures are closed. Keep a rollback procedure for the application and a separate correction procedure for content that is already published.

## 9. Team, capacity, and budget decisions

The active baseline uses one developer. The initial estimate of 5.5 FTE over 16 weeks becomes a historical comparison. After the first four weeks of M2, use the features actually accepted, working time and external blockers to estimate the M2–M4 dates.

**Project budgeting.** Labor cost = number of person-weeks per role × internal rate per role. Add vendor experiment costs per sprint, hosting, storage/transfer, asset licenses, footage production, and panel time. PO approves the first experiment limit at kickoff. At the end of week 4, use the actual rates and the number of accepted attempts to prepare the pilot cash forecast and a cost range per video. Vendor rates, salaries, cloud, and audit duration have not been provided, so the total rupiah value must be filled in with agency data.

**Decision rhythm.** Account manager maintains the backlog and the list of client blockers. Each sprint closes with a demo using licensed assets and a one-page report containing acceptance results, risks, actual costs, and decisions for the next sprint. Major changes to channels, the approval workflow, or AI models are estimated together with the feature owner before they enter the active sprint.

## 10. Risks and actions when assumptions fail

- **The model in the UI differs from the API.** AI/media engineer proves the actual input/output in weeks 1–2. Use another adapter or a controlled import for the affected step and record the cost/operator consequences.
- **Face or voice changes between scenes.** Creative lead locks the references and voice, runs short cross-scene tests and assesses previews before long renders.
- **Product demo is inaccurate.** The editor uses real packshots and footage. The reviewer matches labels and colors against the SKU on the final master.
- **Client review is slow.** Account manager sets the primary reviewer, a substitute, and a review deadline when receiving the brief. The dashboard shows work waiting on the client. The publication schedule waits for the applicable approval mandate.
- **Channel permission is late or revoked.** Publisher uses the ready-to-upload package and records the confirmation source. Engineering continues the studio and enables API delivery after account verification.
- **Cost or queue exceeds the cap.** Tech lead sets per-brand quotas and attempt limits. The editor can choose footage as an alternative. PO evaluates the cost of goods and operator time before expanding volume.
- **Pilot results are not representative enough.** QA separates evaluation samples from prompt-tuning material. Add product categories, skin tones, voice characters, and lighting conditions before drawing conclusions about cross-client quality.

## 11. Development after the pilot

**Next release, prioritized by pilot data.** If most of the time goes into revisions, prioritize storyboard templates per category, bulk hook/CTA variations and asset reuse. If the queue becomes a constraint, prioritize inter-client quotas, provider routing, and GPU benchmarks. If distribution becomes the bottleneck, add one channel based on brand demand and evidence of publication permission and insight data.

**Product expansion.** Evaluate multilingual support with pronunciation tests, paid ads with their own permissions and media budget, conversion attribution through agreed links and events, and multi-agency SaaS with additional isolation, onboarding, billing and customer support. PO orders the follow-up backlog by working hours saved, increase in accepted deliverables, and margin per client.

**Results of the first five working days.** Day 1: select the brand, PIC and approval mandate. Day 2: collect SKU references, face/voice permissions, and sample videos accepted by the client. Day 3: create one presenter scene and verify API access and the Meta account. Day 4: compare the synthetic demo with real footage while recording cost and time. Day 5: review the two results with the agency and set the interim production route, blocker owners, and second-week test targets.

## Project references

- [Blueprint Platform Video Marketing](https://chatgpt.com/library?file_id=libfile_eb09b5ba9b00819192567ac0e304adfc&account_id=personal), agency scope, brand separation, features, and pilot.
- [End-to-End Realistic AI UGC Workflow V2](https://chatgpt.com/library?file_id=libfile_7142bbda8c9c8191a73e7d04fdf98db6&account_id=personal), Step 01–05 for the creator baseline, Step 06–12 for production R&D, and the appendix for execution and QC examples.
