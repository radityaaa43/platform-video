# All generation goes through the Provider abstraction

**Status:** Accepted · 13 December 2026

**Context.** The baseline uses proprietary APIs (GPT Image, ElevenLabs, HeyGen). Stage 2 tests open-source models through managed inference (fal.ai, WaveSpeedAI, Runware), and stage 3 goes self-hosted if it proves cheaper or better. Models and pricing change quickly.

**Decision.** The domain only knows generation step types (image, voice, talking video, motion) and the adapter contract: send input per Shot type, receive the external job ID, status and result assets. Provider selection is configuration, not workflow code.

**Alternatives considered.**
- Calling vendor SDKs directly from the workflow: fastest for one vendor, but every model replacement touches business logic.
- Depending on one aggregator for all models: the abstraction is "free", but it locks pricing and availability to a third party.

**Rationale.** Model decisions must be made on benchmarks (pass rate, Cost per Accepted Second, latency, Naturalness Evaluation), not on rewrite cost.

**Trade-offs.** Adapters can only use shared features. Vendor-specific features (for example HeyGen's Expressive/Stable mode) enter as per-Provider configuration, not domain concepts.

**Consequences.** Every job stores the Provider, model version, configuration, input, estimate and actual cost. A Python worker may become one adapter without changing the main application.
