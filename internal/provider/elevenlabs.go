package provider

import (
	"bytes"
	"context"
	"encoding/base64"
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
	// MaxCallMicros is PROVIDER_MAX_CALL_USD for Voice Design: a design estimated above it is refused before it is sent.
	// Speech is held by production.CallCeiling instead. Zero means none.
	MaxCallMicros int64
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

// ElevenLabsDesignModel is the pinned Voice Design model: it designs voices for eleven_v3, the speech pin.
const ElevenLabsDesignModel = "eleven_ttv_v3"

// EstimateVoiceDesignMicros prices a design by its preview text: Voice Design charges only the credits of that text.
func (e *ElevenLabs) EstimateVoiceDesignMicros(d VoiceDesign) int64 {
	return microsFor(int64(len([]rune(d.Text))), e.MicrosPerKChars, 1000)
}

// DesignVoice designs voice previews (POST /v1/text-to-voice/design) and keeps the first, one preview per Character
// Study. It has no idempotency key, so any send that may have reached the vendor is ErrAmbiguous.
func (e *ElevenLabs) DesignVoice(ctx context.Context, d VoiceDesign) (VoicePreview, error) {
	est := e.EstimateVoiceDesignMicros(d)
	if e.MaxCallMicros > 0 && est > e.MaxCallMicros {
		return VoicePreview{}, fmt.Errorf("%w: estimate US$%.4f is above PROVIDER_MAX_CALL_USD US$%.4f: nothing was sent to ElevenLabs",
			ErrCostCeiling, float64(est)/1e6, float64(e.MaxCallMicros)/1e6)
	}
	data, header, err := e.post(ctx, "/v1/text-to-voice/design?output_format=mp3_44100_128",
		map[string]any{"voice_description": d.Description, "model_id": ElevenLabsDesignModel, "text": d.Text})
	if err != nil {
		return VoicePreview{}, err
	}
	var r struct {
		Previews []struct {
			Audio            string `json:"audio_base_64"`
			GeneratedVoiceID string `json:"generated_voice_id"`
		} `json:"previews"`
	}
	if err := json.Unmarshal(data, &r); err != nil || len(r.Previews) == 0 {
		return VoicePreview{}, fmt.Errorf("%w: the design holds no preview", ErrAmbiguous) // paid and delivered, but unusable
	}
	audio, err := base64.StdEncoding.DecodeString(r.Previews[0].Audio)
	if err != nil || len(audio) == 0 {
		return VoicePreview{}, fmt.Errorf("%w: the preview audio is unreadable", ErrAmbiguous)
	}
	p := VoicePreview{Audio: audio, MediaType: "audio/mpeg", GeneratedVoiceID: r.Previews[0].GeneratedVoiceID, CostMicros: est, CostSource: "estimate"}
	if chars, err := strconv.ParseInt(header.Get("character-cost"), 10, 64); err == nil {
		p.CostMicros, p.CostSource = microsFor(chars, e.MicrosPerKChars, 1000), "provider"
	}
	return p, nil
}

// CreateVoice makes a designed preview a voice of the account (POST /v1/text-to-voice) and returns its voice ID, which
// speech then uses.
func (e *ElevenLabs) CreateVoice(ctx context.Context, name, description, generatedVoiceID string) (string, error) {
	data, _, err := e.post(ctx, "/v1/text-to-voice",
		map[string]any{"voice_name": name, "voice_description": description, "generated_voice_id": generatedVoiceID})
	if err != nil {
		return "", err
	}
	var r struct {
		VoiceID string `json:"voice_id"`
	}
	if err := json.Unmarshal(data, &r); err != nil || r.VoiceID == "" {
		return "", fmt.Errorf("%w: the answer names no voice", ErrAmbiguous)
	}
	return r.VoiceID, nil
}

// post sends one JSON request and returns the 2xx answer; a send that may have reached the vendor is ErrAmbiguous.
func (e *ElevenLabs) post(ctx context.Context, path string, body any) ([]byte, http.Header, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, nil, err
	}
	base := e.BaseURL
	if base == "" {
		base = "https://api.elevenlabs.io"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(payload))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("xi-api-key", e.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.HTTP.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrAmbiguous, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: reading the answer: %v", ErrAmbiguous, err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, nil, classify(resp, data)
	}
	return data, resp.Header, nil
}
