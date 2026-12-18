# Coding standards

Judgement calls a reviewer enforces on Go and web changes. Mechanical rules live in [scripts/check.sh](scripts/check.sh); domain invariants live in [AGENTS.md](AGENTS.md). Reviewers also apply the project skills that the changed files map to in [AGENTS.md](AGENTS.md) "Skills are required" and flag where the change departs from them; where a skill disagrees with this file or the repo docs, the repo wins.

## Provider calls

- A call that may have reached the vendor (transport error, timeout, 5xx, 409 in progress, unreadable 2xx body) returns `provider.ErrAmbiguous`. The job moves to `needs_reconciliation`; nothing resubmits it. Only a definitive refusal (4xx) fails the job.
- Free calls (uploads, status reads, downloads) fail plainly; only the paid call classifies errors as ambiguous.
- Bookkeeping after a Provider call (attempt rows, status changes) runs on `context.WithoutCancel(ctx)`, so a call that timed out is still recorded.
- Send the vendor idempotency key when the vendor has one. The operation ID is that key, so it stays within the strictest vendor charset.

## State and money

- Every status change guards its source states in SQL (`WHERE status IN (...)`) and checks rows affected. Terminal states are never left, so duplicate or late events are no-ops and cost is recorded once.
- Money is an integer in the smallest documented unit (micro-USD today) with its currency. Floats appear only at the CLI boundary for parsing and display.
- Files a Take points to are content-addressed and never overwritten.

## Structure

- Capability interfaces (Voice, Talking Video) live with their consumer in `internal/production`; request types and adapters live in `internal/provider`.
- Handlers, CLI and workers call the same service methods; no business rule lives only in a command.
- A known limit gets a one-line `shortcut: <limit>, <when to upgrade>` comment.

## Tests

- Test behavior through the service's public methods against real PostgreSQL; adapters through `httptest`.
- Prove "no double submit / no double cost" with counters on the Fake Provider (`Calls`, `Generations`) and the stored cost, not with mocks of internal calls.
- Every sqlc query used by a command is exercised by at least one test, including rows with NULL columns.

## Web

- Give a link or button its accessible name with visible text or `aria-label`, never visible text plus an `sr-only` span: the browser joins them with an extra space, and the name no longer matches what tests and screen readers expect.
- Move focus programmatically only to replace focus that was lost (the focused element left the DOM, so focus fell to `<body>`). Taking focus the person put elsewhere can scroll the page under their pointer and swallow their click.
- Wait in a Playwright spec for an observable state (a URL, a role, `aria-busy`), never a fixed sleep. Gotchas live in [web/e2e/README.md](web/e2e/README.md).
