package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// ElevenLabs is the Voice adapter (POST /v1/text-to-speech/{voice_id}).
// TTS has no idempotency key, so any send that may have reached the vendor is ErrAmbiguous.
type ElevenLabs struct {
	APIKey          string
	BaseURL         string // default https://api.elevenlabs.io
	HTTP            *http.Client
	MicrosPerKChars int64 // price assumption; the vendor reports characters, not money
}

// wav_24000 keeps duration exact for the HeyGen estimate; 44.1 kHz WAV needs a Pro plan.
const elevenLabsFormat = "wav_24000"

// ElevenLabsModel is the pinned speech model: its documentation lists Indonesian and it honours language_code, which
// eleven_multilingual_v2 does not (docs/research/vendor-capabilities.md).
const ElevenLabsModel = "eleven_v3"

func (e *ElevenLabs) Name() string { return "elevenlabs" }

func (e *ElevenLabs) EstimateVoiceMicros(s Speech) int64 {
	return microsFor(int64(len([]rune(s.Text))), e.MicrosPerKChars, 1000)
}

func (e *ElevenLabs) Synthesize(ctx context.Context, s Speech) (Audio, error) {
	model := s.Model
	if model == "" {
		model = ElevenLabsModel
	}
	body := map[string]any{"text": s.Text, "model_id": model}
	if s.Language != "" {
		body["language_code"] = s.Language
	}
	payload, _ := json.Marshal(body)
	base := e.BaseURL
	if base == "" {
		base = "https://api.elevenlabs.io"
	}
	u := base + "/v1/text-to-speech/" + url.PathEscape(s.VoiceID) + "?output_format=" + elevenLabsFormat
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		return Audio{}, err
	}
	req.Header.Set("xi-api-key", e.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.HTTP.Do(req)
	if err != nil {
		return Audio{}, fmt.Errorf("%w: %v", ErrAmbiguous, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return Audio{}, fmt.Errorf("%w: reading audio: %v", ErrAmbiguous, err)
	}
	if resp.StatusCode/100 != 2 {
		return Audio{}, classify(resp, data)
	}
	ms, err := WAVDurationMs(data)
	if err != nil {
		// Paid and delivered, but unusable: keep it for manual review instead of retrying.
		return Audio{}, fmt.Errorf("%w: %v", ErrAmbiguous, err)
	}
	a := Audio{WAV: data, DurationMs: ms, CostMicros: e.EstimateVoiceMicros(s), CostSource: "estimate",
		RequestID: resp.Header.Get("request-id")}
	if chars, err := strconv.ParseInt(resp.Header.Get("character-cost"), 10, 64); err == nil {
		a.CostMicros, a.CostSource = microsFor(chars, e.MicrosPerKChars, 1000), "provider"
	}
	return a, nil
}
