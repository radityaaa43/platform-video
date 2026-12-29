package production

import (
	"context"
	"fmt"

	"github.com/radityaaa43/platform-video/internal/provider"
)

// CallCeiling wraps each Provider so that one call whose estimate is above maxMicros is refused before anything is sent
// (PROVIDER_MAX_CALL_USD, ADR-0015). The refusal is a provider.ErrRejected: the Runner ends the job at no cost with the
// reason as its failure message and never sends it again. It guards against misconfiguration; it is not a budget.
func CallCeiling(maxMicros int64, kf KeyframeProvider, act ActionProvider, voice VoiceProvider, talking TalkingShotProvider) (KeyframeProvider, ActionProvider, VoiceProvider, TalkingShotProvider) {
	var k KeyframeProvider = ceilingKeyframes{kf, maxMicros}
	if s, ok := kf.(StillMaker); ok {
		k = ceilingStills{s, maxMicros}
	}
	var v VoiceProvider = ceilingVoice{voice, maxMicros}
	if d, ok := voice.(VoiceDesigner); ok {
		v = ceilingDesigner{d, maxMicros}
	}
	return k, ceilingActions{act, maxMicros}, v, ceilingTalking{talking, maxMicros}
}

// ceilingDesigner is ceilingVoice for a VoiceDesigner, which stays one; DesignVoice holds its own ceiling
// (ElevenLabs.MaxCallMicros).
type ceilingDesigner struct {
	VoiceDesigner
	max int64
}

func (c ceilingDesigner) Synthesize(ctx context.Context, s provider.Speech) (provider.Audio, error) {
	return ceilingVoice{c.VoiceDesigner, c.max}.Synthesize(ctx, s)
}

// ceilingStills guards the call a StillMaker is made through; its queue methods are never called.
type ceilingStills struct {
	StillMaker
	max int64
}

func (c ceilingStills) MakeKeyframe(ctx context.Context, k provider.Keyframe) (provider.Still, error) {
	if err := overCeiling(c.Name(), c.EstimateKeyframeMicros(k), c.max); err != nil {
		return provider.Still{}, err
	}
	return c.StillMaker.MakeKeyframe(ctx, k)
}

type ceilingKeyframes struct {
	KeyframeProvider
	max int64
}

func (c ceilingKeyframes) SubmitKeyframe(ctx context.Context, k provider.Keyframe) (string, error) {
	if err := overCeiling(c.Name(), c.EstimateKeyframeMicros(k), c.max); err != nil {
		return "", err
	}
	return c.KeyframeProvider.SubmitKeyframe(ctx, k)
}

type ceilingActions struct {
	ActionProvider
	max int64
}

func (c ceilingActions) SubmitAction(ctx context.Context, a provider.ActionVideo) (string, error) {
	if err := overCeiling(c.Name(), c.EstimateActionMicros(a), c.max); err != nil {
		return "", err
	}
	return c.ActionProvider.SubmitAction(ctx, a)
}

type ceilingVoice struct {
	VoiceProvider
	max int64
}

func (c ceilingVoice) Synthesize(ctx context.Context, s provider.Speech) (provider.Audio, error) {
	if err := overCeiling(c.Name(), c.EstimateVoiceMicros(s), c.max); err != nil {
		return provider.Audio{}, err
	}
	return c.VoiceProvider.Synthesize(ctx, s)
}

type ceilingTalking struct {
	TalkingShotProvider
	max int64
}

func (c ceilingTalking) Submit(ctx context.Context, v provider.TalkingVideo) (string, error) {
	if err := overCeiling(c.Name(), c.EstimateVideoMicros(v), c.max); err != nil {
		return "", err
	}
	return c.TalkingShotProvider.Submit(ctx, v)
}

// ceilingError reads as its reason alone on the Render Job, and is still a refusal to the Runner.
type ceilingError string

func (e ceilingError) Error() string { return string(e) }
func (ceilingError) Unwrap() error   { return provider.ErrCostCeiling }

func overCeiling(name string, estimate, maxMicros int64) error {
	if estimate <= maxMicros {
		return nil
	}
	return ceilingError(fmt.Sprintf("estimate US$%.4f is above PROVIDER_MAX_CALL_USD US$%.4f: nothing was sent to %s",
		float64(estimate)/1e6, float64(maxMicros)/1e6, name))
}
