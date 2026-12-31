package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ClaudeQC is the Automated QC Provider on Claude vision (ADR-0011): the sampled frames, and the spoken line for
// lip-sync, judged against the critical gate, PASS or FAIL with a reason per aspect, or held for a QC Reviewer when the
// media cannot show it. It sends through Claude.Message, so an uncertain send is ErrAmbiguous and nothing here retries it.
type ClaudeQC struct{ *Claude }

// qcCannotVerify is the answer for an aspect the media cannot show: it gets no verdict and waits for a QC Reviewer.
const qcCannotVerify = "CANNOT_VERIFY"

// claudeTokensPerFrame is a ceiling for the estimate: Anthropic scales a larger image down to about 1,600 tokens.
const claudeTokensPerFrame = 1600

// qcAspectGuide says what each critical aspect asks of the media: Take QC first, then Final Video QC.
var qcAspectGuide = map[string]string{
	"identity":        "the person is one consistent fictional adult throughout: face, hair, skin and wardrobe never drift or morph",
	"anatomy":         "hands, fingers, face and body are anatomically correct: no extra, missing or fused fingers, no distorted features",
	"contact":         "hands touch and hold the product physically correctly: no clipping, floating, sliding or morphing objects",
	"sku_colour_logo": "the product keeps its exact shape, colour, packaging and logo, undistorted and with no invented text",
	"claims":          "no visible text or spoken line makes a fabricated testimonial, an exaggerated before/after result or another unapproved claim",
	"rights":          "nothing visible needs rights the Agency may lack: no recognisable real person, other brand, logo or watermark besides the product",
	"lip_sync":        "the mouth movements across the frames plausibly match the spoken line",
	"continuity":      "the Shots cut together consistently: the same character, wardrobe, product and lighting, with no jarring jump or black frame",
	"audio":           "the sound is clean and the dialogue clear",
	"subtitles":       "the captions match the dialogue and are timed to it",
	"cta":             "the call to action is shown legibly as an overlay on the closing Shot",
	"ai_disclosure":   "a visible AI disclosure label is legible in the video",
	"export_spec":     "the video is vertical 9:16 and fills the frame, with no letterboxing, stretching or black frames",
}

// Review samples the media, then asks Claude for the verdict. An answer without one is ErrRejected; an aspect Claude
// cannot verify is Held. Checking that the answer covers exactly the aspects asked is the caller's (qc.RecordAutomated...).
func (c ClaudeQC) Review(ctx context.Context, r QCRequest) (QCVerdict, error) {
	m, err := r.Media(ctx)
	if err != nil {
		return QCVerdict{}, err
	}
	if len(m.Frames) == 0 {
		return QCVerdict{}, fmt.Errorf("%w: no frame to judge", ErrRejected)
	}
	text := qcPrompt(r, m)
	var content []map[string]any
	image := func(jpeg []byte) {
		content = append(content, map[string]any{"type": "image",
			"source": map[string]any{"type": "base64", "media_type": "image/jpeg", "data": base64.StdEncoding.EncodeToString(jpeg)}})
	}
	images := len(m.Frames)
	for _, ref := range m.references() {
		if ref.jpeg != nil {
			content = append(content, map[string]any{"type": "text", "text": "Reference, not part of what you judge: " + ref.name + "."})
			image(ref.jpeg)
			images++
		}
	}
	if len(content) > 0 {
		content = append(content, map[string]any{"type": "text", "text": "The frames to judge:"})
	}
	for _, f := range m.Frames {
		image(f)
	}
	content = append(content, map[string]any{"type": "text", "text": text})
	est := int64(len(text)+claudeTokensPerFrame*images)*claudeInputMicrosPerToken + claudeMaxTokens*claudeOutputMicrosPerToken
	if c.MaxCallMicros > 0 && est > c.MaxCallMicros {
		return QCVerdict{}, fmt.Errorf("%w: estimate US$%.4f is above PROVIDER_MAX_CALL_USD US$%.4f: nothing was sent to Anthropic",
			ErrCostCeiling, float64(est)/1e6, float64(c.MaxCallMicros)/1e6)
	}
	if r.Sending != nil {
		if err := r.Sending(ctx, est); err != nil {
			return QCVerdict{}, err
		}
	}
	answer, cost, err := c.Message(ctx, content, qcSchema(r.Aspects))
	if err != nil && !errors.Is(err, ErrContentRefused) {
		return QCVerdict{}, err
	}
	var a map[string]struct {
		Result string `json:"result"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(answer, &a); err != nil {
		return QCVerdict{CostMicros: cost}, fmt.Errorf("%w: Anthropic's answer holds no verdict", ErrRejected)
	}
	v := QCVerdict{Results: make(map[string]string, len(a)), Reasons: make(map[string]string, len(a)), CostMicros: cost}
	for _, aspect := range r.Aspects {
		x, ok := a[aspect]
		unreferenced := slices.ContainsFunc(m.references(), func(ref qcReference) bool { return ref.aspect == aspect && ref.jpeg == nil })
		switch {
		case !ok: // the verdict is incomplete, which the caller refuses
		case x.Result == qcCannotVerify, x.Result == "PASS" && unreferenced:
			v.Held = append(v.Held, aspect)
		default:
			v.Results[aspect], v.Reasons[aspect] = x.Result, x.Reason
		}
	}
	return v, nil
}

// qcReference is an image the Take must match, and the aspect it decides.
type qcReference struct {
	name, aspect string
	jpeg         []byte
}

func (m QCMedia) references() []qcReference {
	refs := []qcReference{{"the product", "sku_colour_logo", m.Product}}
	if !m.Footage {
		refs = append(refs, qcReference{"the character", "identity", m.Portrait})
	}
	return refs
}

func qcPrompt(r QCRequest, m QCMedia) string {
	what := "a generated Take of one Shot (a single image is a keyframe still)"
	if r.Subject == QCVideoVersion {
		what = "a finished video"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "You are the Automated QC of an AI UGC video studio. The images are frames sampled in order from %s. "+
		"Judge each critical aspect below as PASS or FAIL; one clear defect fails its aspect. An aspect the frames (and the "+
		"spoken line, when given) cannot show is "+qcCannotVerify+", never PASS: a person checks it. The frames carry no sound "+
		"and no captions, so audio and subtitles are always "+qcCannotVerify+". Give each aspect one short reason written in "+
		"Indonesian; for a FAIL, name what is wrong so the Editor knows what to regenerate.\n\nAspects:\n", what)
	for _, a := range r.Aspects {
		fmt.Fprintf(&b, "- %s: %s\n", a, qcAspectGuide[a])
	}
	for _, ref := range m.references() {
		if !slices.Contains(r.Aspects, ref.aspect) {
			continue
		}
		if ref.jpeg == nil {
			fmt.Fprintf(&b, "\nNo reference of %s was sent, so %s is "+qcCannotVerify+", never PASS; FAIL it only for a defect the frames themselves show.\n", ref.name, ref.aspect)
			continue
		}
		fmt.Fprintf(&b, "\nJudge %s against the reference of %s: a mismatch with it is a FAIL. A Shot that does not show %s does not fail for that.\n", ref.aspect, ref.name, ref.name)
	}
	if m.Transcript != "" {
		fmt.Fprintf(&b, "\nThe line spoken on camera: %q\n", m.Transcript)
	}
	return b.String()
}

// qcSchema requires exactly the aspects asked, each a reason and a result: PASS, FAIL, or that the media cannot show it.
func qcSchema(aspects []string) map[string]any {
	verdict := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"reason", "result"},
		"properties": map[string]any{"reason": map[string]any{"type": "string"}, "result": map[string]any{"type": "string", "enum": []string{"PASS", "FAIL", qcCannotVerify}}}}
	props := make(map[string]any, len(aspects))
	for _, a := range aspects {
		props[a] = verdict
	}
	return map[string]any{"type": "object", "properties": props, "required": aspects, "additionalProperties": false}
}
