# Automated QC replaces human QC when a Brand waives it

**Status:** Accepted · 14 December 2026

**Context.** The video generation engine (End-to-End Realistic AI UGC Workflow V2, Step 12 and the QC form in the self-hosted pilot) assumes people review every Take and the final video against a critical gate: identity, anatomy, physical contact, SKU, colour and logo, claims, rights and lip-sync, where one FAIL holds the Shot. The Agency also wants a fully automatic path for Brands that trust it: once an Editor locks a Storyboard Version, the video is produced and published without anyone else. The repo invariant says only a Take with PASS may be assembled, and QC stays separate from Approval.

**Decision.** The Brand Mandate has one setting that waives both Brand Approval and human QC. When it is waived, an Automated QC Provider gives the PASS/FAIL of Take QC and Final Video QC against the same critical gate, and the system selects the first PASS Take of each Shot as its Selected Take. Only PASS Takes are ever assembled. Only an Account Manager can change the setting; each change creates a new Brand Mandate version and an audit event.

**Alternatives considered.**
- No QC at all, assembling the first finished Take: a Take with a flipped logo or broken lip-sync would go live on the Client's account with nobody having seen it.
- Human QC always required: no fully automatic path, which the Agency rejected.

**Rationale.** The critical gate stays the same whoever applies it, so "PASS" keeps one meaning, and the invariant changes only in who may give it.

**Trade-offs.** Automated QC catches less than the engine's human procedure (playing with and without sound, frame-by-frame review of contact and cuts, checking on a phone). It adds Provider cost, and false FAILs use up the Generation Limit.

**Consequences.** Automated QC sits behind the Provider boundary of ADR-0003 and is enabled or replaced only after a Naturalness Evaluation, like any other Provider. Every QC record states whether a QC Reviewer or Automated QC decided it. Segregation of Duties applies only to human QC. The Generation Limit is what stops a Shot that keeps failing; the Editor is then notified. Automated QC never passes an aspect it cannot verify from what it receives (sound or captions in sampled frames, for example): with nothing it saw failing, the Take or Video Version gets no automated decision and waits for a QC Reviewer, and the Editor sees which aspects need that person (#193).
