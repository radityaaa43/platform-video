# M1 Provider and production validation

**AI route pending live evidence.** The CLI, adapters and PostgreSQL integration tests are in the repo. Automated evidence comes from [CI on d69bdf6](https://github.com/radityaaa43/platform-video/actions/runs/49139255119). No live Take or Meta authorization evidence is recorded below.

At the end of the two-week timebox, record a separate decision for Voice, Talking Video and the product interaction. Enable only capabilities supported by licensed inputs, human QC and reconciled cost evidence. For an unproven Talking Shot, use the same licensed actor and their own voice for the hook and CTA in M2. Record an owner and monthly retest date. Track Meta access independently.

## Reproduce the automated checks

From the repo root in PowerShell, use the Go toolchain in [go.mod](../../go.mod) and Docker Compose. The CLI loads `.env` and applies Goose migrations on startup. Tests read the process environment and **truncate the job, Take and QC tables**. Use the disposable database on the local Compose instance.

```powershell
docker compose up -d --wait
if (!(Test-Path .env)) { Copy-Item .env.example .env }
$env:TEST_DATABASE_URL = 'postgres://platform:platform@127.0.0.1:5432/platform_test?sslmode=disable'
gofmt -l .
go vet ./...
go test -count=1 ./...
```

Expect no filenames from gofmt and successful vet and tests. [CI](../../.github/workflows/ci.yml) also checks sqlc drift and runs the race detector. For a no-charge smoke test, check that DATABASE_URL points to the development database, then run the first command twice.

```powershell
go run ./cmd/provider-check voice --op smoke-voice-01 --voice-id fixture --text "Test"
go run ./cmd/provider-check report
```

Expect the same job and Take IDs both times and a single simulated charge. Fake audio is silent and fake video is placeholder data. Exclude both from human QC evidence and live cost totals.

## Live runbook

Check the budget below before **each** paid step. Use both API keys and verified account-specific rates in the local `.env`. Existing process variables take precedence. Keep media and raw reports in the ignored `var/` directory. Record licensed Character, Voice, SKU and grant references privately. The CLI accepts a vendor voice ID and file path. M2 adds the domain records and rights checks.

Run one command at a time. Choose stable operation IDs for each new intent. Inspect the returned status and Take before continuing. An exit code alone does not establish completion.

```powershell
$voice = Read-Host 'Licensed vendor voice ID'
$line = Read-Host 'Approved Indonesian line'
$qc = Read-Host 'QC Reviewer'
go run ./cmd/provider-check voice --op m1-voice-01 --voice-id $voice --lang id --text $line --live --max-cost 1
```

Listen to the actual file. Check pronunciation, timing and intonation. Record the verdict once per aspect. Continue only for a live audio Take with a pronunciation PASS and no critical failures. Compare the audio and still file hashes with the approved references immediately before submission.

```powershell
$audio = Read-Host 'Live audio Take ID'
$verdict = Read-Host 'Pronunciation PASS or FAIL'
go run ./cmd/provider-check qc --take $audio --aspect pronunciation --result $verdict --reviewer $qc
```

```powershell
$still = Read-Host 'Licensed still path'
go run ./cmd/provider-check talking --op m1-talk-01 --audio-take $audio --image $still --live --max-cost 5
```

Play the downloaded file. Compare the face and speech against the references. Record identity, lip-sync and artifacts separately, including failure timecodes. Repeat with a second line and distinct operation IDs. Check one licensed product interaction against its SKU pack and record the result separately.

```powershell
$video = Read-Host 'Live video Take ID'
foreach ($aspect in 'identity', 'lip_sync', 'artifacts') {
    $verdict = Read-Host "$aspect PASS or FAIL"
    $notes = Read-Host 'Timecode and observation'
    go run ./cmd/provider-check qc --take $video --aspect $aspect --result $verdict --reviewer $qc --notes "$notes"
}
go run ./cmd/provider-check report
```

## Recover an interrupted operation

- **Pending live video.** Resume with `go run ./cmd/provider-check poll --op m1-talk-01 --live --max-cost 5` using the original operation ID. Both flags are required to select the live adapter. Omitting them can complete a live job with fake data. The printed retry hint omits them.
- **Unknown submission.** Keep the operation open and inspect vendor history. If a video exists, attach its verified ID using `resolve --op ID --external-id VIDEO_ID`, then poll in the original mode. Voice has no video polling path. If the vendor confirms no usable result for a job in `needs_reconciliation`, use `resolve --op ID --failed --notes "evidence"` and include `--cost-usd` only for a known charge.
- **Stuck in submitting.** Confirm the original process stopped. Record vendor evidence and escalate any unresolved charge. The CLI cannot close this state with `resolve --failed`. Never issue a fresh operation ID to retry an uncertain submission.
- **Over the estimate ceiling.** `awaiting_budget_override` means submission was blocked. Repeating the operation with a higher flag does not update the stored cap. Reconcile the row before planning any replacement.

## Criteria and evidence

| M1 criterion | Current evidence | Evidence still needed |
|---|---|---|
| App runs with PostgreSQL | goose migration and all integration tests pass on local PostgreSQL 18.7; CI uses a postgres:18 service | None |
| Quality gates pass | Linked CI run passed formatting, sqlc drift, vet and race tests | Re-run on each change |
| Indonesian speech and product interaction | ElevenLabs request and response tested with httptest | Human QC of two live lines and a separate SKU interaction check |
| Talking Video Provider accepts external audio | HeyGen adapter sends `audio_asset_id` with no `voice_id` or `script`; engine pinned to `avatar_iv` | A real run with audio from a PASS Take |
| Identity and lip-sync checked through Take QC | `take_qc_checks` table (pronunciation, identity, lip_sync, artifacts); video can only be made from audio with a pronunciation QC PASS | Human QC of real results |
| Time, cost, configuration and failures recorded | `render_jobs` stores input, checksum, estimate, actual cost, cost source, status and failure code; `render_job_attempts` stores every attempt | Report from a real run |
| Duplicate handling | Concurrent claim, timeout, repeated completion and reconciliation are tested with fakes | Live vendor billing and webhook behavior remain unverified. Avoid duplicate paid submissions as a test. |
| Benchmark results documented | This template and the `report` command | Redacted live results |
| Meta channel-access check started | Not started | Meta checklist below |

## Budget and cost evidence

The ceiling applies to the **estimated USD cost per operation**. Voice and talking are separate operations. Supply a positive `--max-cost` up to US$5. The examples authorize estimates of US$1 and US$5 separately. Compare configured rates and billing units with the account terms before submitting. A credit count alone does not establish a dollar rate.

The [report query](../../db/queries/render_jobs.sql) covers all dates. Its total includes modelled charges and omits pending amounts. Even a Voice row marked `provider` can be a reported character count multiplied by a configured price. Video cost uses duration and a configured rate. Confirm each charge against billing evidence.

Track the monthly experiment budget manually in one private log. Target Rp2 million, maximum Rp5 million. Record the billing period, dated exchange rate, confirmed spend and outstanding exposure by live operation ID. Include failed attempts. Replace pending estimates with confirmed charges once. Pause paid work if outstanding exposure cannot be bounded or the next operation could exceed the monthly cap.

## Run results

For each run retain the date, commit, mode, operation and Take IDs, provider job ID if available, model, input and output checksums, rights references, latency, QC verdicts and failure notes. Record the pinned video engine separately when the report omits it. Keep estimates, confirmed costs and unresolved costs distinct. Commit only a redacted summary with the route decision, evidence reference, owner and next check.

No live results or confirmed monthly spend recorded.

## Meta access checklist

- [ ] Choose the pilot account and login path. Record the owner and application date.
- [ ] Check account eligibility, permission names and review requirements for that path. Record granted and pending permissions separately.
- [ ] In M3, verify the account and returned media ID on an authorized post. A simulated response leaves live acceptance open.

## Implementation priorities

1. Bind submit and poll to the stored Provider and mode. Reject live talking input from a fake Take. Regression test a fresh process polling a pending live job without the live flags. The job, cost and media must stay untouched.
2. Verify the exact audio and image bytes sent against their checksums. Test a changed file and missing, failed or contradictory QC. Reject before a paid submit.
3. Test restart recovery for a stale `submitting` job and repeated completion after a process crash. Preserve the original result and prevent a second billable submit.
4. In M2, introduce Brand scope, private object storage, River and transactional budget reservations. Preserve M1 evidence separately from Brand production data.
