// Package provider holds the request/result types shared by Provider adapters
// and the adapters themselves (Fake, ElevenLabs, HeyGen, Fal, Claude). Capability interfaces
// live with their consumer in internal/production.
package provider

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ErrAmbiguous means the request may have reached the Provider (for example a
// timeout after sending), so the outcome is unknown. Reconcile; never blindly retry.
var ErrAmbiguous = errors.New("provider outcome unknown")

// ErrNoLookup means the Provider cannot say whether it holds the work of an idempotency key (fal.ai): an ambiguous job
// waits for an operator to find it at the vendor (provider-check resolve), never a second submit.
var ErrNoLookup = errors.New("provider has no lookup by idempotency key: an operator reconciles")

// ErrRejected means the Provider definitively refused the request.
var ErrRejected = errors.New("provider rejected request")

// Speech is a Voice request. Language is a BCP-47-ish code such as "id".
type Speech struct {
	VoiceID  string `json:"voice_id"`
	Model    string `json:"model"`
	Language string `json:"language"`
	Text     string `json:"text"`
}

// Audio is a synthesized WAV clip.
type Audio struct {
	WAV        []byte
	DurationMs int64
	CostMicros int64
	CostSource string // "provider" when the Provider reported usage, else "estimate"
	RequestID  string
}

// TalkingVideo is a Talking Video request driven by locked external audio.
type TalkingVideo struct {
	ImagePath       string
	AudioPath       string
	AudioDurationMs int64
	IdempotencyKey  string
	Expressiveness  string // Avatar IV "high" (the SOP's Expressive) or "low" (Stable); empty leaves the vendor default
	MotionPrompt    string // the Step 10 motion prompt; empty sends none
}

// Keyframe is a still request for one candidate of a Shot, composed from the pinned Character Version, Scene version and
// SKU reference file (Workflow V2 Step 08). A zero ID means the Shot has none.
type Keyframe struct {
	Prompt             string
	CharacterVersionID int64
	SceneVersionID     int64
	SKUAssetID         int64
	Candidate          int
	IdempotencyKey     string
	// References are the reference images in Prompt Template order, as the render log lists them: Storage keys in the
	// worker, file paths in provider-check.
	References []string
	// Size is the pixel size the job's Prompt Template records; empty is a Shot's 9:16 still.
	Size string
	// TextToImage marks a still made from its prompt alone (a Step 02 master portrait); every other one needs references.
	TextToImage bool
}

// Still is a keyframe image a vendor answered with in the same call, and the cost of the usage it reported.
type Still struct {
	PNG        []byte
	CostMicros int64
}

// ActionVideo is an action Shot request: Route is "image_to_video" or "motion_transfer", animating the chosen keyframe.
// SourceAssetIDs are the reference files a Motion Transfer takes its movement from; MotionURI is the Storage key of the
// first of them that is a video, and MotionDurationMs its length.
type ActionVideo struct {
	Route            string
	Prompt           string
	KeyframeURI      string
	SourceAssetIDs   []int64
	MotionURI        string
	MotionDurationMs int64
	DurationSeconds  int
	IdempotencyKey   string
}

// ScriptRequest is what a script planner drafts a storyboard from: the Campaign brief, the Character persona, the
// SKUs, the Scenes and the Approved Claims valid for the SKUs. Variants is X, how many hook and CTA pairs to write.
// Category, Subject and Description fill the Step 06 Prompt Template and the Character it presents.
type ScriptRequest struct {
	CoreMessage string
	Variants    int
	Goal        string
	Audience    string
	Language    string // "id" or "en"
	Tone        string
	CTA         string
	Target      int    // target duration in seconds
	Category    string // what the product demo is of: the Campaign's Product names, as the catalog has no category
	Character   string
	Subject     string // the Character Version's subject, such as "woman"
	Persona     string
	Description string   // the Character Version's physical description
	SKUs        []string // "Product - SKU"
	Scenes      []ScriptScene
	Claims      []ScriptClaim
}

// ScriptScene is a Scene version a drafted Shot may be set in.
type ScriptScene struct {
	VersionID int64
	Name      string
}

// ScriptClaim is an Approved Claim a drafted Shot may cite by ID.
type ScriptClaim struct {
	ID   int64
	Text string
}

// ScriptShot is one drafted Shot. Seconds is a target; ClaimIDs lists the Approved Claims its dialogue cites. The JSON
// names are those a live planner answers with.
type ScriptShot struct {
	Role           string  `json:"role"`
	Seconds        int     `json:"seconds"`
	Framing        string  `json:"framing"`
	Action         string  `json:"action"`
	Dialogue       string  `json:"dialogue"`
	AudioMode      string  `json:"audio_mode"`
	SceneVersionID int64   `json:"scene_version_id"` // 0 means none
	ClaimIDs       []int64 `json:"claim_ids"`
}

// ScriptVariant is the hook and CTA that make one Variant differ from the others.
type ScriptVariant struct {
	Hook ScriptShot `json:"hook"`
	CTA  ScriptShot `json:"cta"`
}

// Script is a drafted storyboard: the Shots every Variant shares (product reveal, demonstration, result detail, in
// that order) and one hook and CTA per Variant.
type Script struct {
	Shared     []ScriptShot
	Variants   []ScriptVariant
	Model      string
	CostMicros int64
	CostSource string // "provider" when the Provider reported usage, else "estimate"
}

// CaptionRequest is what a caption writer drafts one Publication Package's caption from: the channel, the brief's language,
// tone and CTA, the Ad's core message, the SKUs, and the Approved Claims valid for every SKU of the video.
type CaptionRequest struct {
	Channel     string // "instagram" or "tiktok"
	Language    string // "id" or "en"
	Tone        string
	CTA         string
	CoreMessage string
	SKUs        []string // "Product - SKU"
	Claims      []CaptionClaim
}

// CaptionClaim is an Approved Claim a caption may cite by ID.
type CaptionClaim struct {
	ID   int64
	Text string
}

// Caption is a drafted caption and the Approved Claims it cites. Nothing else may be cited.
type Caption struct {
	Text       string
	ClaimIDs   []int64
	Model      string
	CostMicros int64
	CostSource string // "provider" when the Provider reported usage, else "estimate"
}

// VoicePrompt asks a vision model for the voice description of SOP Step 04: the filled Prompt Template and the master
// portrait it describes.
type VoicePrompt struct {
	Prompt string
	Image  []byte
}

// VoiceDescription is the ElevenLabs Voice Design prompt a vision model wrote, and the cost of the usage it reported.
// Text is empty when a paid answer held none.
type VoiceDescription struct {
	Text       string
	CostMicros int64
}

// VoiceDesign asks for a voice preview: the voice described by Description, speaking Text (100 to 1000 characters).
type VoiceDesign struct {
	Description string
	Text        string
}

// VoicePreview is one designed voice preview, with the generated voice ID a vendor voice is created from.
type VoicePreview struct {
	Audio            []byte
	MediaType        string // audio/mpeg or audio/wave
	GeneratedVoiceID string
	CostMicros       int64
	CostSource       string // "provider" when the Provider reported usage, else "estimate"
}

type VideoState string

const (
	VideoPending    VideoState = "pending"
	VideoProcessing VideoState = "processing"
	VideoCompleted  VideoState = "completed"
	VideoFailed     VideoState = "failed"
)

// VideoStatus is a Talking Video job as the Provider reports it.
type VideoStatus struct {
	State          VideoState
	VideoURL       string
	DurationMs     int64
	CostMicros     int64
	CostSource     string
	FailureCode    string
	FailureMessage string
}

// classify maps a non-2xx response: 4xx is a definitive refusal; 5xx and 409
// (request in progress) may have been processed, so they are ambiguous.
func classify(resp *http.Response, body []byte) error {
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusConflict {
		return fmt.Errorf("%w: HTTP %d: %s", ErrAmbiguous, resp.StatusCode, body)
	}
	kind, text := ErrRejected, string(body)
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusPaymentRequired || resp.StatusCode == http.StatusForbidden ||
		strings.Contains(text, "insufficient_quota") || strings.Contains(text, "quota_exceeded") || strings.Contains(text, "credit balance"):
		kind = ErrConfiguration
	case resp.StatusCode == http.StatusTooManyRequests:
		kind = ErrRateLimited
	case refusedContent(text):
		kind = ErrContentRefused
	}
	return fmt.Errorf("%w: HTTP %d: %s", kind, resp.StatusCode, body)
}

// microsFor returns ceil(units * rate / per) without floating point.
func microsFor(units, rateMicros, per int64) int64 {
	return (units*rateMicros + per - 1) / per
}
