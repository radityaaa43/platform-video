# Per-Brand authorization through Brand Assignment

**Status:** Accepted · 13 December 2026 · Go implementation per [ADR 0010](0010-go-backend.md)

**Context.** Brand Assignment is the sole basis for operational access to a Brand's materials. One user can have different roles in different Brands, for example Editor in Brand A and Client Viewer in Brand B. Cross-Brand leakage blocks the pilot (Development Plan §8).

**Decision.** Agency-level roles (Agency Admin, Account Manager) are stored on the user. Per-Brand roles (Editor, QC Reviewer, Publisher, Brand Approver, Client Viewer) are stored in the `brand_assignments(user_id, brand_id, role)` table in PostgreSQL. One Go policy package decides every action. Agency-level roles do not automatically grant access to all Brands: an Account Manager still needs a Brand Assignment, and cross-Brand authority for an Agency Admin must be stated explicitly in the policy.

**Alternatives considered.**
- Spatie Permission with Brand as the team context: chosen while the backend was still Laravel, then abandoned along with Laravel (ADR 0010). Its team context also has to be reset manually in workers.
- Roles at the Client level: a Client's new Brand would become visible automatically, which contradicts the Client Viewer decision.

**Rationale.** An explicit assignment table and one policy become the same mechanism for HTTP handlers, the CLI and workers, with no hidden context state.

**Trade-offs.** Role and permission logic is written in-house, so policy tests must be complete.

**Consequences.** Data isolation is enforced by the policy plus queries always scoped by `brand_id` (sqlc), in handlers, downloads, exports, signed URLs and workers. Workers re-read assignments before causing external effects. Cross-Brand isolation tests are mandatory from M2. Production users sign in by invitation; there is no public registration that grants access to an Agency or Brand. PostgreSQL Row-Level Security can be added later as an additional layer of defence.
