# AI marketing video platform blueprint for agencies
Product design · Go backend revision · 14 December 2026

## 1. How the agency and clients work

The agency manages a portfolio of clients. One client can have several brands. Each brand has products, characters that may be used, campaigns, and social media accounts. Each campaign has a brief, a storyboard, video variants, a posting schedule, and reports. Each upload refers to the selected video version and brand account.

**Example.** Client A has a skincare brand and a cosmetics brand. Client B has a coffee brand. An account manager assigned to all three sees every deadline in the agency calendar. The cosmetics Brand Approver opens the cosmetics materials shared with them. An editor who moves to the coffee campaign sees the products, characters, and destination accounts permitted for the coffee brand.

**Assignment and approval flow.** The Account Manager records the brief and Deliverable target. The Editor writes the storyboard or edits an AI draft and locks it; production then runs automatically. The QC Reviewer checks the Takes and final video, or Automated QC does when the Brand Mandate waives human QC (ADR-0011). The Brand Approver reviews each Publication Package when required by the Brand Mandate. The Publisher schedules the exact package that passed review, or the system does under Auto Publication (ADR-0012). A material change creates a new package for review.

**Pilot scope.** The initial proposal uses one agency, several client brands, Indonesian-language vertical videos, and organic distribution. Paid media buying can be added through a separate Ads Manager integration. Agency team access, Brand Approver access, and the decision to later offer the platform to other agencies are separate decisions.

## 2. Main screens and objects

- **Agency dashboard.** Show active campaigns, owners, videos promised and completed, deadlines, materials awaiting approval, and cost per client. The combined calendar can be filtered by client, brand, or team member.
- **Client portal.** A Client Viewer reads shared material and reports for assigned Brands. A Brand Approver can also comment at a timecode, request revisions and approve a Publication Package. Both roles are excluded from vendor costs and internal notes.
- **Brand & Products.** Store visual guidelines, language style, CTAs, SKUs, official photos, swatches, logos, and approved claims with their sources. Assets have an owner, versions, and a usage scope. Separate access per brand.
- **Character Library.** Store the master portrait, side profile, smiling expression, waist-up, voice, pronunciation samples, and cross-environment test results. Record face and voice usage rights. Distinguish brand-exclusive characters from agency-owned characters that can be licensed to specific brands. Store the permitted brands, channels, and usage period. Check rights when a character is selected and when a video is scheduled for publication. Lock the Character Version at the Campaign level and one Voice Version per language.
- **Campaigns.** Record objective, audience, channels, target duration, language, tone, CTA, deadline, KPIs, the default Character Version and the SKUs. Group Variants under an Ad: the Ad holds the core message and the shared Shots, and Variants differ in their hook and CTA Shots.
- **Storyboard Studio.** One card per shot contains the purpose, duration, spoken text, voice-over, references, framing, movement, production method, and pass criteria. Editors can reorder shots, select takes, or create variants by sharing the same shot.
- **Production & Review.** Show estimated and actual costs, queue progress, candidate comparisons, timestamped comments, and changes that still need approval. Allow uploads of real footage.
- **Channels & Calendar.** Map accounts to brands, record connection permissions, and prepare captions, covers, AI-use or promotion disclosure, time zone, and publish date per channel. Show the status of each destination independently.
- **Performance.** Link upload IDs to material versions and the available metrics. Show the retrieval time and metric definitions per channel. Conversions require additional sources such as campaign links and purchase events.

## 3. Mapping SOP V2 to the engine

Part I of the document is the creator baseline. Part II is an R&D design to extend it to ads. The model names below refer to the SOP. API access, usage rights, and UI/API output parity need to be tested on the accounts that will be used.

1. **Steps 01–02, Character.** Create or refine the master and three angle references outside the MVP. Import the locked Character Version and its rights evidence.
2. **Step 03, environment.** Pair character references with licensed environment photos. The QC Reviewer checks identity continuity, light direction, pose, perspective, and background.
3. **Steps 04–05, Voice and Talking Shot.** Design the Voice externally and import the Voice Version and its separate grant. Test pronunciation first. Pass the exact audio to the Talking Video Provider. Use licensed Real Footage with the actor’s own voice across presenter Shots if the AI route has not passed QC (ADR 0009).
4. **Step 06–07, storyboard and product.** Start the brief from the outset. After the character is selected, lock the script, shot list, and SKU reference pack. Store open and closed product photos, label close-ups, size and color examples, and action footage when available.
5. **Step 08–09, keyframes and interaction.** Approve the human–product composition before animation. For simple reveals, try image-to-video with small motion. For fingers touching lips, opening a cap, or showing the shade being sold, prioritize a real demonstration or packshot. If synthetic motion damages the product, replace the shot with footage.
6. **Step 10–12, production and delivery.** Render audio first to set the timing. Run independent shots in parallel. Combine the selected takes, VO, captions, CTA, licensed music, and cover. Check the video after final encoding, then export the MP4 with metadata and approval notes.

**Experiment options from the V2 appendix.** Compare Qwen-Image-Edit-2511 for visuals, Wan2.2-S2V for talking, and Wan2.2-Animate for motion against the same baseline. Test Indonesian voice using brand samples before replacing the voice component. Record duration, cost per accepted second, retry rate, and failures per shot class. Cost per accepted second = total cost of all attempts / duration of clips that pass. If no clip passes, report the failure.

## 4. Realism and acceptance KPIs

The [development plan, §6](Development_Plan_Video_Marketing_Agency_Platform.md#6-quality-marketing-and-production-economics-testing) defines the blind panel, controls and Human-like Rate. Apply it when replacing a Provider or qualifying a Production Route. Report first-attempt pass rates and regeneration costs separately. The 99% ambition requires evidence beyond the pilot.

Publication readiness is assessed separately. A face that changes, clearly off lip-sync, a wrong SKU/color, fingers passing through the product, unsupported claims, or expired asset rights return the version to the editor. Measure realism pass rates on a phone screen with audio, then check hand-contact details and labels on critical frames.

## 5. Initial implementation architecture

- **Web application and API.** Go modular monolith backend at the repo root. The HTTP JSON API and the CLI share application services with the Go workers. React 19 and strict TypeScript in web/ use Vite, React Router, Tailwind CSS 4 and shadcn/ui. OpenAPI defines the contract. PostgreSQL 18 stores transactions, River handles the render and publish queues, private S3-compatible object storage stores media, and FFmpeg assembles videos. Brand Assignment governs access to assets, jobs and reports.
- **Orchestrator + workers.** Each job stores the input version, prompt, provider, configuration, estimate, actual cost, and external operation ID. Use separate queues for render and publication so heavy renders do not delay publishing schedules. Vendor adapters accept input per shot type and return the job ID, status, and output assets. Store failures along with the reason and footage replacement options.
- **Versions and dependencies.** Campaign → Ad → Variant → Storyboard Version. A Shot belongs to an Ad and can be shared across Variants. A dialogue or visual change creates a new Shot with a reference to its origin. Regeneration creates a new Take. A Video Version locks the manifest. A Publication Package locks the video version, caption, cover, account, channel and AI Disclosure.
- **Distribution.** One schedule refers to the approved media version, account, channel, time, caption and settings. Store the provider transaction ID before retrying. If the status is uncertain, reconcile first to prevent duplicate uploads. Recheck the connection and version before sending. Tokens are stored encrypted and can be revoked.
- **Cost.** Record an estimate before each job and the actual cost after it; costs are information, never a gate (ADR-0013). Limit attempts per Shot with the Generation Limit; an Editor may extend it as an audited action. Record Campaign attempts once against the appropriate cost owner, including rejected takes. Aggregate costs per video, campaign, brand, and client for the Agency Admin only. Show cost alongside actual delivery against the contracted number of videos.

## 6. Channels and automation limits

**Instagram Reels.** Connect a professional account through Meta authorization with the appropriate publishing permissions. The scheduler creates a Reel container, monitors it until ready, calls media_publish, and records the media ID. Media upload success and publication success are two different statuses. [Official Meta collection](https://www.postman.com/meta/instagram/documentation/6yqw8pt/instagram-api) · [Publish Reel](https://www.postman.com/meta/instagram/request/gabnx7r/publish-reel)

**TikTok.** The Publisher receives an upload-ready package and disclosure instructions. Before posting, the Publisher rechecks eligibility and the destination, then records the post ID, URL and actual publication time. Mark the result as manually confirmed. See [ADR 0005](../docs/adr/0005-tiktok-manual-publication-for-mvp.md).

**Next channels.** Each adapter declares its support for formats, permissions, scheduled publishing, covers, captions, labels, and metrics. The calendar shows only the options available for the related account.

## 7. Pilot and completion criteria

Set up two clients and three brands to test agency operations. Run initial production on one brand. Use one lipstick SKU, one character, and one 25-second video following the V2 runbook. Seconds 0–4 contain an opening question from the presenter, 4–8 a reveal through product footage, 8–15 a single-swipe demonstration, 15–20 a real swatch, and 20–25 a CTA by the presenter. Create variant B with a different hook and reuse the other media. This way, the incremental cost of variant B can be measured.

1. **Production pilot.** Users can create a Brand and Campaign, import a licensed Character Version, build a storyboard, two variations, and one approved export. Prove that a hook revision redoes only the affected assets. Store costs and QC notes.
2. **Distribution pilot.** With accounts authorized for testing, schedule the final version to Instagram Reels and record the media ID. Test expired tokens and late responses. For TikTok, verify manual posting evidence. Accounts, credentials, model budget and publishing permissions are in place before live testing.
3. **Marketing pilot.** Link channel metrics to each variant. Compare retention or view completion within comparable channels and periods. Record audience distribution and spend where relevant before interpreting results as the impact of the hook.
4. **Agency operations pilot.** Assign a Client Viewer and Brand Approver to just one Brand. Test direct file access, preview links, reports and approval permissions separately. Reject another Brand’s destination. Change only the caption and verify that the new package requires fresh review. Reconcile costs internally.

The release order follows M1–M4 in the [development plan](Development_Plan_Video_Marketing_Agency_Platform.md). Studio and Agency operations can be released after M2, distribution follows in M3, then dashboards and reports in M4.
**Production reference.** End to End Realistic AI UGC Workflow V2, Step 01–12 and Appendices A–D, the attached document. This blueprint sets out the design and acceptance criteria. Model validation, realism scores, and social account testing are pilot work.
