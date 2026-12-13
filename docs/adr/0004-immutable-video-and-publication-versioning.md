# Separate, immutable Storyboard Version, Video Version and Publication Package

**Status:** Accepted · 13 December 2026

**Context.** Shots are reused across Variants, Takes can be replaced, and the caption or target account can change after approval. Approval, schedules and metrics must always point to exactly the same material that was approved.

**Decision.** Three layered snapshots:
- **Storyboard Version**: Shot order, script and configuration. A draft can be changed, but it is immutable once used for rendering.
- **Video Version**: the assembled video + asset manifest (Selected Take, audio, subtitles). Always immutable.
- **Publication Package**: Video Version + caption, cover, AI Disclosure, account and channel. This is the unit of Approval and scheduling.

A new Take never changes an existing version. Applying it is explicit: the editor chooses the Variants that use the new Take, the system creates a new Storyboard Version and Video Version, and the new Publication Package then goes through QC and Approval again.

**Alternatives considered.**
- One mutable "video" object with an approval status: silent changes break the audit trail and metric attribution.
- Merging Video Version and Publication Package: changing the caption or account forces a re-render.

**Rationale.** Approval and metrics are only meaningful if the object does not change. With this separation, a caption change only triggers a new Approval with no render cost.

**Trade-offs.** The number of records and storage grows, and the UI must explain which version is active and why a newer Take exists that is not yet used.

**Consequences.** Immutable does not mean it cannot be blocked: a Publication Hold still applies if a claim is revoked, a Usage Grant expires, an Approval is withdrawn, or an old Take turns out to fail critical QC. Dependencies (Approved Claim, Character Version, Usage Grant, Brand Mandate version) are recorded per version so their impact can be traced.
