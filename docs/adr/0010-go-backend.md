# Architecture decision · Go backend for platform-video

Decided 13 December 2026. Effective from M1. A project owner decision replacing the Laravel backend with Go.

## Decision

Use a single Go module at the root. The Provider validation CLI, the HTTP API and the workers run the same application services. React and TypeScript communicate through a JSON API with an OpenAPI contract. PostgreSQL stores metadata, rights, cost records and the River queue. FFmpeg processes media from the render worker.

## Impact on earlier decisions

The Laravel, Inertia, Artisan, Spatie Teams, PHPUnit, Pint, Larastan and Laravel Boost provisions in earlier records are superseded by the implementation in ENGINEERING.md. Per-Brand access rules follow ADR 0008 with a Go implementation on top of PostgreSQL.

Brand Assignment in PostgreSQL becomes the authorization source for the Go policy. Invitation login, per-Brand separation, decision auditing and the MFA deferral follow the project mandate. The team needs to provide the invitation flow, sessions, CSRF protection and access testing when building the M2 portal.

M1 tests two adapters from the CLI. Technical success is reported together with evidence of external audio, Take QC, and actual Provider costs and statuses. Use tests with simulated adapters in CI. The schedule and acceptance criteria follow the M1–M4 plan.
