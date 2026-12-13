# M1: Provider and production validation

Status: **not yet validated.** The contracts, Fake Provider, adapters and cost controls pass automated tests. Paid runs wait for ElevenLabs and HeyGen accounts and API keys.

This document records the evidence for the M1 completion criteria. Criteria are judged on real runs, not on Fake Provider tests passing.

## How to run

```powershell
docker compose up -d --wait          # PostgreSQL 18, databases platform and platform_test
copy .env.example .env               # API keys live only in the local .env
go run ./cmd/provider-check voice --op m1-voice-01 --voice-id <VOICE_ID> --text "..." --live --max-cost 1
go run ./cmd/provider-check qc --take <ID> --aspect pronunciation --result PASS --reviewer <name> --notes "..."
go run ./cmd/provider-check talking --op m1-talk-01 --audio-take <ID> --image <still.png> --live --max-cost 5
go run ./cmd/provider-check qc --take <ID> --aspect identity --result PASS --reviewer <name>
go run ./cmd/provider-check qc --take <ID> --aspect lip_sync --result PASS --reviewer <name>
go run ./cmd/provider-check report > docs/benchmarks/M1-run-<date>.md
```

Without `--live` the CLI uses the Fake Provider. `--max-cost` is required with `--live` and is at most US$5 per run. If the estimate exceeds the cap, the job is set to `awaiting_budget_override` and the vendor is never called. The same operation ID with the same input returns the existing job; a different input under the same ID is refused.

If a run ends in `needs_reconciliation`, do not resubmit. Check the vendor dashboard or history, then run `resolve --op <ID> --external-id <vendor id>` if the video exists, or `resolve --op <ID> --failed --cost-usd <charge> --notes "..."` if there is no result.

## Criteria and evidence

| M1 criterion | Current evidence | Evidence still needed |
|---|---|---|
| App runs with PostgreSQL | goose migration and all integration tests pass on local PostgreSQL 18.7; CI uses a postgres:18 service | None |
| Quality gates pass | gofmt, go vet and go test pass locally; CI run 49138185050 passed gofmt, sqlc drift check, go vet and `go test -race` | None |
| Voice Provider produces Indonesian audio | ElevenLabs adapter tested with httptest (`language_code`, `wav_24000`, `character-cost`) | Two Indonesian sentences and one product interaction, pronunciation judged by a human |
| Talking Video Provider accepts external audio | HeyGen adapter sends `audio_asset_id` with no `voice_id` or `script`; engine pinned to `avatar_iv` | A real run with audio from a PASS Take |
| Identity and lip-sync checked through Take QC | `take_qc_checks` table (pronunciation, identity, lip_sync, artifacts); video can only be made from audio with a pronunciation QC PASS | Human QC of real results |
| Time, cost, configuration and failures recorded | `render_jobs` stores input, checksum, estimate, actual cost, cost source, status and failure code; `render_job_attempts` stores every attempt | Report from a real run |
| Timeout and duplicate callback cause no double generation or cost | Tests: concurrent claim (8 goroutines, 1 call), no resubmit after timeout-after-submit, duplicate completion records cost once, reconciliation without a second generation | HeyGen `Idempotency-Key` behavior when resubmitted with different asset IDs (unverified) |
| Benchmark results documented | This template and the `report` command | Results table below |
| Meta channel-access check started | Not started | Meta checklist below |

## Pricing assumptions

Costs are stored in micro-USD. ElevenLabs reports the character count in the `character-cost` header; the price per character is still an assumption from `.env`. HeyGen reports no cost in its API, so video cost is duration times `HEYGEN_USD_PER_SECOND` and marked `estimate`. The Avatar IV rate for self-serve accounts is unpublished; the starting value of US$0.10 per second comes from the 0.1 credit per second example on the Enterprise burst page. Reconcile against the invoice after the first run.

From 1 January 2027 HeyGen's default engine becomes Avatar 6. The adapter pins `avatar_iv` so output and price do not change silently.

## Run results

Fill from the `provider-check report` output. Quality judgments go in the reviewer notes column, written by a human reviewer.

| Date | Operation | Provider / model | Status | Actual cost (USD) | Latency (s) | QC | Reviewer notes |
|---|---|---|---|---|---|---|---|
| | | | | | | | |

Live cost this month: US$0. Monthly target Rp2 million, cap Rp5 million. The CLI enforces only the per-run cap; the monthly cap is checked manually from the report.

## Meta access checklist

- [ ] Agency Meta Business account verified
- [ ] Meta app created with the Instagram API product added
- [ ] Test Instagram Professional account linked to a Facebook Page
- [ ] `instagram_basic` and `instagram_content_publish` permissions submitted for App Review
- [ ] App Review status recorded with dates

## Known gaps

- No automatic reconciliation yet. Ambiguous jobs wait for an operator decision through `resolve`.
- A job left in `submitting` because the process died is not recovered automatically; it shows in the report and needs a manual check.
- River, Budget Reservation and Brand scope arrive in M2. M1 uses only the per-run cap.
- M1 media is stored in the local `MEDIA_DIR`, which Git ignores; private R2 follows in M2.
