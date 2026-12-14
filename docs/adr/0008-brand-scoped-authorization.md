# Per-Brand authorization through Brand Assignment

**Status:** Accepted · 13 December 2026, amended 14 December 2026 for M2 steps 1 and 2 · Go implementation per [ADR 0010](0010-go-backend.md)

**Context.** Brand Assignment is the sole basis for operational access to a Brand's materials. One user can have different roles in different Brands, for example Editor in Brand A and Client Viewer in Brand B. Cross-Brand leakage blocks the pilot (Development Plan §8).

**Decision.**
- Agency-level roles (Agency Admin, Account Manager) are stored on the user. Per-Brand roles (Account Manager, Editor, QC Reviewer, Publisher, Brand Approver, Client Viewer) are stored in `brand_assignments(user_id, brand_id, role)` in PostgreSQL. One Go policy package decides every action.
- **Account Manager.** An `account_manager` Brand Assignment requires the user's Agency-level Account Manager role. An Account Manager who creates a Brand receives that assignment in the same database transaction, and both are audited. The assignment grants nothing on the Client's other Brands.
- **Agency Admin.** Administration and production material are separate. An Agency Admin manages Clients, Brands, users, invitations and Brand Assignments across the Agency, stated explicitly in the policy. Reading or changing a Brand's production material (Products, SKUs, references, Campaigns and later material) requires a Brand Assignment whose role permits the action. Self-assignment is allowed and audited.
- **Invitation.** Users join only by Invitation. A token is random, single-use and stored only as a hash; it is bound to the recipient email and the Brand Assignment it grants, expires after 48 hours by default, and can be revoked. Accepting it creates the user (if new) and the assignment atomically. The raw token never reaches logs or the audit trail. The invite link is delivered manually in the MVP; automated email comes later. MFA stays deferred.
- **File delivery.** Brand files are served through the API, which runs the policy on every request, including previews, downloads and HTTP Range requests. A revoked assignment takes effect on the next request. Storage sits behind one interface (filesystem for development and tests, Cloudflare R2 for the pilot); changing it does not change the domain or API contract.
- **Agency-owned Characters and Voices.** A Character or Voice with no Brand belongs to the Agency. The `ManageAgencyLibrary` action covers it, and only an Agency Admin or an Agency-level Account Manager may perform it; every other user gets 403. It is exposed only through `GET` and `POST` on `/agency/characters` and `/agency/voices` (list and create); the lock gate, images and Voice Versions exist only under a Brand for now. A Brand sees no Agency-owned Character or Voice, and cannot use one, until a valid Usage Grant exists. That check is deferred: until it is wired in, a Brand never sees Agency-owned assets and asking for one by ID answers 404.
- **HTTP outcomes.** Not signed in: 401. Same Brand, role does not permit the action: 403. Resource in a Brand the user is not assigned to: 404, identical to a resource that does not exist. Conflicting change: 409. Invalid input: 400. Search results, pagination and counts include only Brands the user is assigned to.

**Alternatives considered.**
- Spatie Permission with Brand as the team context: chosen while the backend was still Laravel, then abandoned along with Laravel (ADR 0010). Its team context also has to be reset manually in workers.
- Roles at the Client level: a Client's new Brand would become visible automatically, which contradicts the Client Viewer decision.
- Agency Admin with implicit access to all Brand material: simpler, but it hides who looked at Client material; self-assignment keeps that access explicit and audited.
- Long-lived signed URLs for files: cheaper to serve, but a revoked assignment would keep working until the URL expires.

**Rationale.** An explicit assignment table and one policy become the same mechanism for HTTP handlers, the CLI and workers, with no hidden context state. Answering 404 across Brands does not reveal that another Brand's resource exists.

**Trade-offs.** Role and permission logic is written in-house, so policy tests must be complete. Streaming files through the API costs server bandwidth that signed URLs would avoid.

**Consequences.** Data isolation is enforced by the policy plus queries always scoped by `brand_id` (sqlc), in handlers, search, downloads, exports and workers. Workers re-read assignments before causing external effects. Cross-Brand isolation tests are mandatory from M2. There is no public registration that grants access to an Agency or Brand. PostgreSQL Row-Level Security can be added later as an additional layer of defence.
