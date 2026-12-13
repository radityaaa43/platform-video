# Audio-first Talking Shot production

**Status:** Accepted · 13 December 2026

**Context.** Talking video Providers (for example HeyGen) often offer built-in voices that are the easiest to use. However, a Voice Version is a locked Brand asset, has its own usage rights separate from the face, and must be consistent across Shots and across Variants. It is not yet proven whether the HeyGen API accepts external audio; that is tested in M1.

**Decision.** Every AI Talking Shot starts from a locked Voice Version. Speech is generated and validated first (pronunciation, intonation, duration), then its audio file becomes the input to the Talking Video Provider. A Provider's built-in voice never replaces the Voice Version. A Provider that does not accept external audio is not eligible for this route. If no Provider passes, the Talking Shot uses Real Footage (a human actor with licensed audio) as a valid fallback.

**Alternatives considered.**
- Using the talking video Provider's built-in voice: simpler integration, but the voice can differ between Providers, voice usage rights are uncontrolled, and timing cannot be locked before the video render.
- Relaxing the rule if the API is limited: the Voice Version loses its meaning as a locked asset.

**Rationale.** Locked audio determines Shot and subtitle timing, keeps the Character's voice consistent when the Provider is replaced (ADR 0003), and makes the voice Usage Grant enforceable.

**Trade-offs.** Fewer Provider choices. If M1 fails, the AI Talking Video capability is recorded as not yet validated and Providers are re-evaluated every month.

**Consequences.** The Talking Video Provider contract requires audio input. A storyboard with a Real Footage fallback must not mix a synthetic Character and a human actor as one identity. Success of the fallback path must not be reported as reaching the AI production target.
