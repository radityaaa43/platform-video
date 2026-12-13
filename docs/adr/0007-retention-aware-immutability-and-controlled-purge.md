# Retention-aware immutability and controlled Purge

**Status:** Accepted · 13 December 2026

**Context.** ADR 0004 makes Storyboard Version, Video Version, Take and Publication Package immutable. A Client contract can require deletion of media (Character masters, Takes, exports) when the contract ends (Development Plan §7). If immutability is interpreted as "keep forever", the platform breaches the contract and cannot limit data storage.

**Decision.** Immutability means a version's content is never overwritten while that version is stored, not that the file must be available forever. Media is deleted only through **Purge**, with status Available → Purge Pending → Purged. Purge requires explicit authorization, checks the retention policy, references and cross-Brand usage, and publication status, then records the executor, time, scope and result. The minimum record (ID, checksum, Cost Entry, Approval, audit) is kept as long as the retention policy allows.

**Alternatives considered.**
- Hard delete of records and files: breaks the cost ledger, approval audit and publication reconciliation.
- Never deleting: breaches contracts and increases data risk.
- Overwriting files with a placeholder: violates immutability and makes checksums meaningless.

**Rationale.** Cost and decision history stays auditable, while deletion obligations are still met.

**Trade-offs.** Every view and worker must handle versions whose record exists but whose media no longer does. Purge must also reach copies, Provider caches and backups according to policy.

**Consequences.** Media still legitimately used by another version is not Purged with it. A video already live is not removed from the channel by Purge; taking it down still goes through a Takedown Task. Retention policy becomes an attribute of Client and Brand contracts that needs to be modelled.
