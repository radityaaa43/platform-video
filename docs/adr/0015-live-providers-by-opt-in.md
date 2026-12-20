# Live Providers in the worker by opt-in, on the SOP baseline

**Status:** Accepted · 20 December 2026

**Context.** Only fake Providers run in the worker; real adapters (ElevenLabs, HeyGen) are reachable only through `provider-check --live --max-cost`. To produce real videos the worker must call paid models, without paid calls ever happening by accident. The Production SOP V2 names a baseline model stack, and a vendor review (docs/research/vendor-capabilities.md) found where that baseline can no longer be followed exactly.

**Decision.**
- Fakes stay the default in every environment. Live adapters run only when the environment enables them and sets the vendor's key; a live configuration missing a key the worker needs makes it refuse to start, never fall back to a fake.
- A per-call ceiling (default US$5, the CLI's cap) refuses one call whose estimate exceeds it. It guards against misconfiguration; it is not a budget, so ADR-0013 stands.
- Brand assets (Character faces, product references, voices) may be sent to the live Providers Agency-wide; every Render Job records its Provider and model. Inputs are not left stored at a Provider when it can be avoided: fal.ai requests always opt out of input/output storage.
- Prompt Templates live in code with an ID and version; changes go through review with golden tests. They are not editable in the UI.
- Baseline pins:
  - Stills: OpenAI `gpt-image-2.6-sunburst` (dated snapshot). The SOP names `gpt-image-2`, which OpenAI shuts down on 10 February 2027.
  - Speech and voice design: ElevenLabs, a model that lists Indonesian.
  - Talking video: HeyGen Avatar IV pinned, 9:16, 1080p, `expressiveness: high` with the Step 10 motion prompt by default (the SOP's "Expressive"); `low` on Regenerate for the SOP's "Stable".
  - Image-to-video and motion transfer: Wan 2.2 on fal.ai as the SOP names, at 720p, scaled to 1080×1920 in assembly.
  - Script planner, trait and voice-prompt extraction, Automated QC: a pinned current Claude model.

**Alternatives considered.**
- Keep live calls CLI-only: Studio could never produce a real video end to end.
- A per-Brand switch for sending assets to Providers: more control than the pilot needs; revisit if a Client contract forbids it.
- Wan 3.0 (native 1080p) or newer gpt-image versions without a benchmark: they depart further from the SOP baseline. A pin changes only after the SOP's Appendix C benchmark.

**Consequences.** Only HeyGen offers an idempotency key; an ambiguous failure at OpenAI, ElevenLabs or fal.ai is reconciled, never retried blindly. HeyGen and fal.ai report no cost, so their actual cost stays the estimate. AGENTS.md and ENGINEERING.md change from "paid calls need `--live --max-cost`" to this opt-in.
