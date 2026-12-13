# TikTok uses manual publication in the MVP

**Status:** Accepted · 13 December 2026 · Amended by ADR-0012

**Context.** Instagram Reels can be published via API after professional account authorization. TikTok Direct Post requires a dedicated consent UX and an app audit. Unaudited apps have restricted visibility, and TikTok names internal utilities that upload to team-managed accounts as an example of unacceptable use (Blueprint §6).

**Decision.** For TikTok, the MVP provides an upload-ready Publication Package, internal scheduling, reminders, and manual confirmation by the Publisher (including recording the post ID). Instagram Reels uses the API.

**Alternatives considered.**
- Applying for the Direct Post audit from the start: the agency-internal business model risks rejection, and the MVP schedule depends on an outside party.
- Postponing TikTok entirely: the calendar and reports lose the main UGC channel.

**Rationale.** Calendar, Approval, Publication Hold and analytics stay consistent across channels. Only the TikTok delivery step is done by a human.

**Trade-offs.** There is a risk of wrong uploads (wrong version or account) and late status recording. Publication Hold cannot prevent a manual upload that has already been done.

**Consequences.** The TikTok channel adapter declares "manual publication". Its status becomes published only after the Publisher confirms. If the business model changes, for example to a creator SaaS, this decision is reviewed again.
