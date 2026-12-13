# Production Route is chosen per Shot

**Status:** Accepted · 13 December 2026

**Context.** One ad mixes shots with different risks. Talking shots can be made reliably by AI. In contrast, hand–product contact, labels and shade colours often fail generatively (SOP V2 Step 09, Appendix C).

**Decision.** Each Shot chooses its own Production Route: Full-AI, Hybrid, Real Footage or Motion Transfer. The video is assembled from each Shot's Selected Take, whatever its route.

**Alternatives considered.**
- Route per video (the whole video full-AI or the whole video hybrid): one failing shot forces the whole video to change route.
- Hybrid only: rules out full-AI once models pass the same acceptance criteria.

**Rationale.** Cost, risk and product accuracy differ per Shot. Selective Regeneration and replacing a Shot with real footage only make sense if the route is an attribute of the Shot.

**Trade-offs.** There are more paths the engine and QC must support, and continuity between Shots with different routes (lighting, wardrobe) must be checked explicitly in Final Video QC.

**Consequences.** A Take can come from a generative Provider or from a media import. Full-AI becomes a production route for a class of Shot only after passing a Naturalness Evaluation and the same QC as hybrid.
