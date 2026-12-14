# platform-video technical standards

This document defines the target architecture. M1 implements the CLI, Provider adapters and PostgreSQL job ledger. The [benchmark](docs/benchmarks/M1-provider-validation.md) records validation status. The HTTP API, web app, Brand permissions, River and private object storage start in M2. Channel workers follow in M3.

## 1. Work order

- **M1, two weeks.** Test Providers through the Go CLI cmd/provider-check and the Go adapters the worker will use. Prepare one SKU, a licensed Character and Voice Version, a human control fixture, two Indonesian sentences and one product interaction. Record results, cost, number of attempts, latency and failure reasons. Start Meta access. If no AI Talking Shot with external audio passes QC, mark the capability as not yet validated. M2 may use licensed Real Footage with a consistent identity.
- **M2, features 2–10 and 14.** Follow the [Studio build order](plan/Development_Plan_Video_Marketing_Agency_Platform.md#m2-build-order-for-one-developer). Prove isolation and assembly from licensed imports before enabling paid generation. Reforecast after four weeks.
- **M3, features 11–12.** Scheduling, accounts, rights checks, Instagram as permissions allow, and manual TikTok with evidence. If external permission is held up, report its status. A simulation test is not the same as live success.
- **M4, features 1 and 13.** Dashboard and Client reports. Link each Metric Snapshot to the correct post ID, period, channel and Variant. Metrics that are not yet available are shown as not yet available. All four pilots and the 14 features remain within the target. The old 16-week plan is only a comparison.

## 2. Stack and application boundaries

Use Go as a modular monolith backend at the repo root. React 19, TypeScript strict, Vite, React Router, Tailwind CSS 4 and shadcn/ui form the frontend in web/. HTTP JSON at /api/v1 connects the two. Keep the OpenAPI contract in api/openapi.yaml and generate the TypeScript client types from that contract. CI checks contract changes and the frontend build starting in M2.

One Go module contains the entry points, which share application services and adapters. Target structure:

```text
go.mod
go.sum
cmd/api/
cmd/worker/
cmd/provider-check/
internal/production/
internal/cost/
internal/review/
internal/access/
internal/provider/
internal/db/
db/migrations/
db/queries/
api/openapi.yaml
web/src/components/ui/
web/src/features/studio/
web/src/features/review/
```

HTTP uses net/http and chi. Handlers, the CLI and workers call the same application services. Pass context.Context for timeouts and cancellation. pgx/v5 and sqlc run PostgreSQL queries. Goose manages domain migrations, while the queue schema follows River's official migrations. Use the same pgx transaction for reservation and enqueue. Separate the Voice, Talking Video and Motion capability interfaces on the consumer side.

React Router handles navigation. A typed API client fetches data according to role. Keep preview selection and player position in local state. The URL holds filters and pagination. The server determines the Selected Take, permissions, cost and approval. Use polling for active jobs and stop at a terminal status. An expected_version conflict returns HTTP 409 so the Editor can load the latest draft.

## 3. PostgreSQL data and consistency

Use foreign keys and constraints for rules that must hold even under two concurrent requests. Data that matters for search, permissions, cost, rights and version relationships is stored relationally. JSONB is used for Provider parameters, structured snapshots and variable metadata, with schema_version. Binary files go into private object storage.

**M1 to M2 migration.** Existing benchmark jobs and Takes have no Brand or Shot. Keep them isolated from production queries. Never assign them to the first Brand during a backfill. New production rows must have explicit ownership. Support imported Takes without a paid Render Job. Test forward migrations against a populated M1 database as well as an empty one. Verify that no benchmark media can be selected by a Brand and that old evidence remains readable by the operator.

- **Access.** Store the global Agency role and a brand_assignments table for per-Brand roles. Use one Go policy across handlers, Brand-scoped queries, downloads, exports and workers. Account Manager and Client Viewer get data access only on assigned Brands. Cross-Brand administrative rights must be stated explicitly. Re-read the assignment before a job causes an external effect.
- **Assets.** Product is a product line within a Brand; SKU is a sellable variant within a Product. Use products and product_skus with a foreign key from SKU to Product. The Product Reference Pack and the color references, swatches, footage and asset versions belong to the SKU. A Campaign/Shot that shows a product must reference the SKU used along with its Asset Version. Approved Claim Version belongs to the Brand and may have Brand, Product or SKU scope; validate that the SKU actually falls within the scope of the approved claim. SKU, Approved Claim Version, Character Version, Voice Version per language and Usage Grant are recorded separately. Validate the license term and exclusive-category overlap when selecting, rendering, scheduling and sending. For concurrent license changes, lock the Character consistently and repeat the conflict check inside the transaction.
- **Creative.** Campaign → Ad → Variant → Storyboard Version. Shot belongs to the Ad. A substantial change to dialogue or visual instructions creates a new Shot with forked_from_shot_id. Regenerating the same specification produces a new Take. One storyboard row links the order, Shot, trim and Selected Take. Store the selection in each Variant's own snapshot. A composite FK (shot_id, selected_take_id) to Take (shot_id, id) prevents the wrong Shot if the target pair is made UNIQUE. Verify that the Ad and Brand match, the QC results and that all slots are complete before assembly.
- **Versions.** Use UNIQUE(variant_id, version_number), UNIQUE(storyboard_version_id, position), and an expected_version check when saving drafts. Return a conflict if an old version is submitted. A snapshot that has been used is not overwritten. Video Version stores a manifest and checksum. External Finish stores basic provenance and declarations of additional assets/claims, followed by QC of the actual file.
- **Storyboard lock and Shot forks.** A draft Storyboard Version locks only when the Workflow V2 Step 06 gate holds, checked and written in one transaction on the version's row (`internal/storyboard/lock.go`): the timeline total equals the Campaign target; every Shot has a purpose (its action or dialogue is written) and a SKU reference file (duration, audio mode and Production Route are NOT NULL, so they cannot be missing); every Approved Claim a Shot cites (`shot_claims`) is valid for the Shot's SKU at lock time, judged by the rights module's `ClaimValidity`; and each hook and CTA differs, by action and dialogue ignoring case, from the other Variants' latest versions. A refusal is 409 `gate_failed` listing every unmet condition. A lock records `locked_by` and `locked_at`, and a locked version answers 409 `version_locked` to every edit. A Shot is **used** once a locked Storyboard Version lists it (Takes do not exist yet; when they do, a Shot with a Take is used too). A change to the creative specification of a used Shot (any field of the Shot form) never edits it: it inserts a new Shot with `parent_shot_id` set, owned by the editing Variant, and swaps it into the draft being edited only; an unchanged specification forks nothing. Locking creates no Render Job and calls no Provider: the lock response carries a computed plan (a voice and a video job per non-silent Shot, none for a Shot another locked version already produces, an information-only estimate for roles with `ReadCost`). Production starts from the locked version in a later ticket.
- **Publication.** Publication Package locks the video, caption, cover, disclosure, channel and account. Approval records the package, mandate version, actor, decision and time. A caption change can reuse the same video with a new package. ANY/ALL follows the Brand Mandate. A valid Revision Request holds publication. When a claim is revoked, hold the affected packages, reconcile if one is being sent, and create a manual Takedown Task if it is already live.
- **Time and cost.** Store instants in timestamptz and include the IANA zone for local schedules. Store costs as NUMERIC with enough precision for vendor units or as an integer in a documented smallest unit. Keep the currency, unit, exchange rate and date. Avoid floating point for the ledger. Costs of failed results are still recorded. Corrections take the form of adjustment entries that reference the original transaction.
- **Initial indexes.** Consider (brand_id, status, updated_at) for Campaign search, (shot_id, created_at) for Take, (status, scheduled_at) for publishing, and unique keys based on Provider, vendor account and external event ID. Evaluate with EXPLAIN on representative data. JSONB indexes or an additional search service wait for evidence that they are needed.

### Cost recording example

Costs are information, never a gate (ADR-0013). Every paid step records an estimate before submission and the actual cost after it, and nothing waits on a balance.

1. Accept a stable operation ID for one user intent. Validate that the same ID is not used for different input. Use a unique constraint per scope and operation ID.
2. Start a short transaction. Recheck access and the Generation Limit inside it. If the limit is reached, stop the Shot, record the reason and notify the Editor; an Editor's extension is an audited action, not an approval.
3. Record the Render Job with its cost estimate and the River job in the same transaction. Release the transaction before calling the vendor.
4. When the charge is final, create the Cost Entry once and keep the estimate beside it. A duplicate or late callback must not add a second Cost Entry. An uncertain status is reconciled before any further paid attempt.

One Cost Entry is attributed to Agency Overhead or to one Brand, plus a Campaign and Variant where they apply. An exclusive Character goes to the Brand, and a shared Character owned by the Agency goes to Agency Overhead. Shared Shots Rp120.000 + Hook A Rp30.000 + Hook B Rp30.000 = Rp180.000. The additional cost of B is Rp30.000. Totals per Client, Brand, Campaign and video are views over Cost Entries, shown to Agency staff only.

## 4. Workers, Providers and the media pipeline

From M2, use River in PostgreSQL. M1 runs synchronously through the CLI. Write the reservation, Render Job and River job through InsertTx in the same transaction. Use the same pattern for scheduled Publication Intents and publish work. Job rows that commit with the transaction serve as the transactional outbox for this work. Separate the render and publish worker processes and their concurrency limits. Business status is stored separately from worker attempts. Every retry uses the same operation ID and checks for earlier external effects.

- Render Job statuses include queued, submitting, pending_provider, processing, awaiting_limit_extension, needs_reconciliation, succeeded, failed and cancelled. When the Generation Limit is reached, store the reason, notify the Editor and recheck the limit before continuing. succeeded states technical render success; QC remains separate. The term Hold is reserved for Publication Hold in this domain. Record every attempt. A duplicate or late callback must not double the cost or return a terminal status to pending. Ensure the signature and the external account identity match the Provider protocol.
- Use the vendor idempotency key when available. A timeout after submit can mean the job was accepted. Check the external ID, webhook, status and cost. If no mechanism for checking is available, hold the job for manual review. Do not retry blindly. Apply limits and backoff to polling. Set a deadline per Provider call and a time limit per job. Split submit, polling and result retrieval so the worker does not sleep waiting for the vendor.
- **M1.** Keep a private fixture record linking the input files to Character Version, Voice Version and license evidence. For an AI Talking Shot, create the locked speech first. Store the audio checksum, duration, input and pronunciation test results. Use only adapters that accept that audio and pass QC. The initial SOP limits are 2–4 still candidates, 2 talking candidates and at most 2 action-correction rounds. Distinguish initial candidates from correction rounds. provider-check uses the Fake Provider by default. Paid calls run only with `--live --max-cost <USD>` and stop before submit if the estimate exceeds the limit. The estimate ceiling is US$5 per operation. Track the monthly Rp2 million target and Rp5 million maximum manually using the benchmark runbook. Provider API keys exist only in the local `.env`. Before changing a Provider adapter or adding webhooks, read [Provider API notes](docs/research/provider-apis.md) for endpoints, idempotency, statuses, pricing and unverified behavior.
- **M2.** FFmpeg assembly from Selected Take PASS. Use exec.CommandContext to run the binary with separate arguments and controlled filters. Limit CPU, memory, duration and temporary space. Do not interpolate user input into a shell. Use FFprobe for streams, codec, resolution and duration. Also check the visual result, loudness and sync. Initial target: MP4 H.264 1080×1920 CFR 30 fps with AAC audio. Create a poster and a lightweight preview, keep one active player, and do not load the full master for grids. The final master remains the basis for QC.
- **Production Route suggestion (storyboards).** A Shot's route is suggested from the risk of its action text (`internal/storyboard/route.go`): words for a hand touching the product, product applied to skin or lips, a colour or shade proof, or a readable logo or label (Indonesian and English) suggest Real Footage; words for a moving product (pour, spray, twist, drip) suggest Hybrid; anything else suggests Full-AI. Motion Transfer is never suggested because it needs a licensed motion reference. The rule is a keyword heuristic (an Indonesian stem matches anywhere, an English word at the start of a word) and only suggests: the Editor may choose any route, and a Shot that follows the suggestion is recomputed whenever its action changes. The storyboard cost estimate prices the default five Shots at the Provider unit rates (video per second, voice per 1,000 characters at 15 characters a second) with the shared Shots counted once; it is information only, makes no Provider call and is never sent to a Brand Approver or Client Viewer (ADR 0013).
- **M3.** Recheck approval, licenses, rights, holds and the account before an external effect. One Publication Intent per destination and schedule. Store the external post ID before declaring an API publication successful. A manual status must have evidence and the actual time.

## 5. Security and deployment

On Windows, use the native Go SDK and PostgreSQL 18 in Docker Compose, with separate dev and test databases. PostgreSQL 18 is also used in CI and production (ADR 0006). Node is used for Vite in M2. Pin the Go toolchain in go.mod and CI, and commit go.sum, the frontend lockfile and the generator tool versions. For the pilot, one VPS runs Nginx, static assets from web/dist, the Go API at /api/v1 and a supervised Go worker. Persistent schedules come from PostgreSQL. Private R2 stores media. Install FFmpeg and FFprobe on the render worker. Start with one heavy encode at a time, measure the load, and test restore from an off-host backup.

- Invitation-based login with server-side sessions in PostgreSQL, Secure/HttpOnly/SameSite cookies, session rotation on login and revocation on logout. Protect browser mutations with a CSRF token and Origin validation. Serve the SPA and API from one origin, and use the Vite proxy during development. Limit login attempts and keep vendor details out of Client responses. Invitation tokens, Account Manager and Agency Admin scope, and HTTP status rules follow [ADR 0008](docs/adr/0008-brand-scoped-authorization.md). MFA is deferred per project decision.
- Upload to a quarantine location with a unique object key. Validate size, actual type, codec, dimensions, duration and ownership before promotion. Restrict Provider input URLs to allowed destinations. Previews and downloads, including HTTP Range requests, go through the API, which checks authorization on every request so a revoked assignment takes effect immediately (ADR 0008). Storage sits behind one interface: filesystem for development and tests, private R2 for the pilot.
- Keep secrets separate per environment. Encrypt integration tokens at rest. Log only correlation IDs, duration, status, error codes and relevant costs. Strip tokens, signed URLs, voice data and sensitive payloads.
- Authorized Purge checks shared assets, dependencies, retention and backups. Keep the minimum permitted trace. On restore, reapply the purge and hold records before access is opened.
- Monitor the age of the oldest job, errors per Provider, render time, held reservations, backup failures, cost per QC-passed second and missed schedules. Provide a publication hold switch per channel/Brand. Before a release: back up, run a compatible migration, deploy, restart workers safely, test one flow, then monitor the queue. Test rollback without resending vendor jobs.

## 6. Testing and completion criteria

Use the testing package and net/http/httptest. Test migrations on an empty database and run integration tests on PostgreSQL with the same major version as the pilot.

- M1 uses [Linux CI](.github/workflows/ci.yml) with PostgreSQL 18 and SHA-pinned actions. CI and developers run the same gate, [scripts/check.sh](scripts/check.sh): gofmt, English-only docs, vendored skills match [skills-lock.json](skills-lock.json), sqlc drift, gitleaks, go vet and go test (with -race in CI). Enable the fast pre-commit variant once per clone with `git config core.hooksPath .githooks`. Provider calls are simulated. Test competing job claims on separate connections. The local integration suite truncates its tables. Use a disposable test database.
- M2 adds concurrent reservation and rollback tests. Rolling back after enqueue must leave neither a reservation nor a River job. The gate also runs the web checks: the generated API client matches [api/openapi.yaml](api/openapi.yaml), strict TypeScript, ESLint, Vitest, Vite build, and Playwright with axe (WCAG 2.2 A/AA) in [web/e2e](web/e2e) against the Go API serving the built app on a fresh `platform_e2e` database. Add Playwright for Take selection, Approval and Brand isolation, and keyboard navigation checks as those features land. Run `npm run …` scripts in web/, not bare `npx tsc`: a shell wrapper can pick a global TypeScript.
- End of M2: enable visual regression after the Studio layout is stable and the screenshot baseline has been reviewed.
- M3–M4: extend testing to match the distribution and analytics features. Keep paid smoke tests separate from daily CI. Fake integration tests use sanitized responses that represent the actual contract.

Domain and security acceptance scenarios must be tested from the moment the related feature is built. Tooling phasing does not delay isolation, concurrent reservation or idempotency tests.

Priority acceptance scenarios:

- [ ] Client Viewer A cannot find or download B's assets through a direct ID, filter, export or worker. Switching context within the same worker does not carry over permissions.
- [ ] Two reservations collide using two separate DB connections. Only one succeeds if the balance is enough for only one.
- [ ] Two identical requests produce one business operation. A replayed webhook and a simulated crash after submit do not produce a duplicate charge/publication.
- [ ] A FAIL Take is rejected on the server. Changing the Take in Variant A does not change B. A dialogue fork creates a new Shot. The other four media stay the same.
- [ ] Voice rights expire between scheduling and sending. The job is held. Revoking a claim on a published post creates a Takedown Task.
- [ ] The caption changes after approval. The new package requires review even if the video checksum is the same.
- [ ] Restore the DB and a media sample in staging. Match the checksums and verify that holds and purges still apply.
- [ ] The naturalness panel runs separately, outside the app, for the pilot. Store version IDs, a sample of 24 AI + 8 control, the locked protocol and the results. Operational QC remains PASS/FAIL.

## Technical references

[chi](https://github.com/go-chi/chi) · [pgx and sqlc](https://docs.sqlc.dev/en/latest/guides/using-go-and-pgx.html) · [Goose](https://github.com/pressly/goose) · [River transactional enqueueing](https://riverqueue.com/docs/transactional-enqueueing) · [River migrations](https://riverqueue.com/docs/migrations) · [TypeScript client](https://openapi-ts.dev/openapi-fetch/) · [Session Management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html) · [Go race detector](https://go.dev/doc/articles/race_detector)

See the [visual guide](DESIGN.md) and the [agent guide](docs/engineering/AGENT_GUIDE.md). These recommendations have not yet been tested against live Providers, the VPS configuration or the production application.
