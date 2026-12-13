// Package provider holds the request/result types shared by Provider adapters
// and the adapters themselves (Fake, ElevenLabs, HeyGen). Capability interfaces
// live with their consumer in internal/production.
package provider

import (
	"errors"
	"fmt"
	"net/http"
)

// ErrAmbiguous means the request may have reached the Provider (for example a
// timeout after sending), so the outcome is unknown. Reconcile; never blindly retry.
var ErrAmbiguous = errors.New("provider outcome unknown")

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
	return fmt.Errorf("%w: HTTP %d: %s", ErrRejected, resp.StatusCode, body)
}

// microsFor returns ceil(units * rate / per) without floating point.
func microsFor(units, rateMicros, per int64) int64 {
	return (units*rateMicros + per - 1) / per
}
