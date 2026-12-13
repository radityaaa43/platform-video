# Brands can publish automatically; TikTok stays manual until its audit passes

**Status:** Accepted · 14 December 2026 · Amends ADR-0005

**Context.** The Agency wants a Brand setting under which finished videos go to the Brand's connected social media accounts with no person in the loop. ADR-0005 keeps TikTok manual in the MVP because the Direct Post API requires an app audit: before it, posts can only be private, and TikTok names internal tools that upload to team-managed accounts as an example of unacceptable use.

**Decision.** The Brand Mandate gains Auto Publication. Under it, every Publication Package that has passed QC (human or Automated QC, ADR-0011) and any required Approval automatically gets a Publication Intent at its proposed time and is sent through the channel API. Rights and Approved Claims are revalidated before sending, Publication Hold still applies, and an uncertain publish status is reconciled before any retry. A channel the Agency cannot yet post to by API, which is TikTok until its Direct Post audit is approved, receives the upload-ready package with a reminder to the Publisher, exactly as in ADR-0005. When the audit passes, only the TikTok channel adapter changes. The Agency applies for the audit now.

**Alternatives considered.**
- Post to TikTok by API before the audit: every post would be private, so nothing would reach an audience.
- Exclude TikTok from Auto Publication: the Brand would have no signal that TikTok needs a person, and the main UGC channel would sit outside the calendar.

**Rationale.** Auto Publication is a product rule; whether a channel can deliver it is a property of its adapter. Keeping the two apart means the rule does not change when TikTok's status does.

**Trade-offs.** Until the audit passes, "automatic" is not fully true for TikTok, and the manual-upload risks of ADR-0005 remain there. A wrong package on an API channel is live before anyone sees it; only a Takedown Task can remove it.

**Consequences.** Brands connect their social media accounts once; account tokens are stored encrypted and never written to logs or the audit trail. Each connected account and channel gets its own Publication Package, with a caption drafted from Approved Claims and AI Disclosure always on. Each channel adapter declares whether it delivers by API or manually.
