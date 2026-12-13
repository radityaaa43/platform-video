# PostgreSQL 18 as the primary database

**Status:** Accepted · 13 December 2026 · Amended by ADR-0013

**Context.** This domain needs Provider configuration and version snapshots with varied schemas, a cost ledger, an audit trail, a job queue, and publication state that stays consistent under parallel jobs (Blueprint §5).

**Decision.** PostgreSQL **18** is used for development, test, CI and production. It holds: transactional data, versioned metadata, the cost ledger, the audit trail, the River queue, and publication state. JSONB is only for semi-structured data (Provider configuration and responses, manifests). Domain entities, relations, access rights and constraints stay relational.

**Alternatives considered.**
- MySQL: weaker JSON and constraint support for these snapshot and ledger needs, and River requires PostgreSQL.
- PostgreSQL 19: only reached GA on 19 November 2026. Deferred until its first minor release and library support (pgx, sqlc, River) are proven.

**Rationale.** Immutable snapshots, Provider status reconciliation and budget reservation depend on strict transactions and constraints. JSONB avoids per-vendor tables for configuration.

**Trade-offs.** Tests that touch transactions, concurrency, JSONB or constraints must run on real PostgreSQL, so they are slower than with an in-memory database.

**Consequences.** Dev Docker Compose and the CI service container use PostgreSQL 18, with separate dev and test databases. In-memory databases are not used for integration tests.
