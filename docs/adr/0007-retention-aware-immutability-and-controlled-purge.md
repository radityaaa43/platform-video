# Retention-aware immutability and controlled Purge

**Status:** Accepted · 13 December 2026, amended 19 December 2026 for the Purge Deadline and the Client Retention Policy

**Context.** ADR 0004 makes Storyboard Version, Video Version, Take and Publication Package immutable. A Client contract can require deletion of media (Character masters, Takes, exports) when the contract ends (Development Plan §7). If immutability is interpreted as "keep forever", the platform breaches the contract and cannot limit data storage.

**Decision.** Immutability means a version's content is never overwritten while that version is stored, not that the file must be available forever. Media is deleted only through **Purge**, with status Available → Purge Pending → Purged. Purge requires explicit authorization, checks the retention policy, references and cross-Brand usage, and publication status, then records the executor, time, scope and result. The minimum record (ID, checksum, Cost Entry, Approval, audit) is kept as long as the retention policy allows.

**Alternatives considered.**
- Hard delete of records and files: breaks the cost ledger, approval audit and publication reconciliation.
- Never deleting: breaches contracts and increases data risk.
- Overwriting files with a placeholder: violates immutability and makes checksums meaningless.

**Rationale.** Cost and decision history stays auditable, while deletion obligations are still met.

**Trade-offs.** Every view and worker must handle versions whose record exists but whose media no longer does. Purge must also reach copies, Provider caches and backups according to policy.

**Consequences.** Media still legitimately used by another version is not Purged with it. A video already live is not removed from the channel by Purge; taking it down still goes through a Takedown Task. Retention policy becomes an attribute of Client and Brand contracts that needs to be modelled.

## Amendment, 19 December 2026: Purge Deadline and Client Retention Policy

**Decision.**
- **Purge Deadline.** The media file of a published Video Version must be Purged at most 7 days after its first Post went live, for every Client. Takes and other assets are not covered by this deadline; they follow the Client's Retention Policy.
- **Still manual.** No job Purges on its own. Studio reminds Agency Admins on day 5 and when the deadline has passed, and keeps the item in their work list until it is Purged. Scheduling a Publication Intent after a Video Version's Purge Deadline is refused; an intent still unsent when its Video Version is Purged gets a Publication Hold.
- **Retention Policy per Client.** The contract is with the Client, so the Client carries its contract end date and retention period in months, both optional. A Brand becomes eligible for a whole-Brand Purge only after its Client's contract end plus the retention period; with either value empty it never does.
- **Scope and authority.** A Purge covers either one Video Version or all media of one Brand. Only an Agency Admin requests it, confirming by typing the Brand name; the audit records who, when, scope and result. Agency-owned Characters and Voices, used across Brands through Usage Grants, are never Purged with a Brand. No Purge Hold for the pilot.
- **Live Posts do not block.** A Purge proceeds while Posts are live; the confirmation lists them so the Admin can open a Takedown Task. Cost Entries, Approvals, audit entries, Metric Snapshots and Posts are kept; a Purged Video Version stays listed as Purged, without play, download or schedule.

**Rationale.** The Agency keeps published media only as long as it needs it to publish, which limits the data it holds; contract-end deletion stays a Client-level obligation. A deadline with reminders keeps deletion a recorded human decision, consistent with "the platform never deletes automatically".

**Consequences.** A published Video Version cannot be published again or downloaded after its Purge; it must be reassembled from Takes while those are kept. Metric sync and Performance Reports do not need the media and keep working.
