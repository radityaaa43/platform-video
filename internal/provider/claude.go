package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/radityaaa43/platform-video/internal/prompt"
)

// Claude is the Anthropic Messages API adapter (POST /v1/messages): the script planner, and the client that trait
// extraction, voice prompts and Automated QC reuse through Message. The API has no idempotency key, so any send that
// may have reached Anthropic is ErrAmbiguous and nothing here retries it.
type Claude struct {
	APIKey  string
	BaseURL string // default https://api.anthropic.com
	HTTP    *http.Client
	// MaxCallMicros is PROVIDER_MAX_CALL_USD: a draft estimated above it is refused before it is sent. Zero means none.
	MaxCallMicros int64
}

// ClaudeModel is the pinned model (ADR-0015). Its list prices turn the usage Anthropic reports into the actual cost, so a
// new pin changes them together.
const ClaudeModel = "claude-opus-5-5"

const (
	claudeInputMicrosPerToken  = 4  // US$4 per million input tokens
	claudeOutputMicrosPerToken = 20 // US$20 per million output tokens, thinking included
	claudeMaxTokens            = 16000
	anthropicVersion           = "2026-10-21"
)

func (c *Claude) Name() string { return "claude" }

// Message sends one user message and returns the text of the answer, which the JSON schema constrains, with the cost of
// the usage Anthropic reports. content is the prompt text, or a list of content blocks (images, then text) for vision.
// A paid answer that holds nothing usable (a refusal, a cut-off at max_tokens) returns no text and no error, so the
// caller records its cost and refuses it.
func (c *Claude) Message(ctx context.Context, content any, schema map[string]any) ([]byte, int64, error) {
	payload, err := json.Marshal(map[string]any{
		"model":         ClaudeModel,
		"max_tokens":    claudeMaxTokens,
		"output_config": map[string]any{"effort": "medium", "format": map[string]any{"type": "json_schema", "schema": schema}},
		"messages":      []map[string]any{{"role": "user", "content": content}},
	})
	if err != nil {
		return nil, 0, err
	}
	base := c.BaseURL
	if base == "" {
		base = "https://api.anthropic.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/messages", bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("anthropic-version", anthropicVersion)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrAmbiguous, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: reading the answer: %v", ErrAmbiguous, err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, 0, classify(resp, data)
	}
	var m struct {
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int64 `json:"input_tokens"`
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, 0, fmt.Errorf("%w: unreadable answer: %v", ErrAmbiguous, err)
	}
	cost := m.Usage.InputTokens*claudeInputMicrosPerToken + m.Usage.OutputTokens*claudeOutputMicrosPerToken
	if m.StopReason == "refusal" {
		return nil, cost, ErrContentRefused
	}
	if m.StopReason != "end_turn" {
		return nil, cost, nil
	}
	for _, b := range m.Content {
		if b.Type == "text" {
			return []byte(b.Text), cost, nil
		}
	}
	return nil, cost, nil
}

// EstimateScriptMicros is a ceiling: the answer is priced at max_tokens.
// shortcut: the prompt's bytes plus 2,000 stand in for its input tokens, until the token-counting endpoint is worth a call.
func (c *Claude) EstimateScriptMicros(r ScriptRequest) int64 {
	text, _ := plannerPrompt(r)
	return int64(len(text)+2000)*claudeInputMicrosPerToken + claudeMaxTokens*claudeOutputMicrosPerToken
}

// PlanScript drafts a storyboard from the Step 06 Prompt Template. An answer that is not the draft shape comes back
// empty with its cost, for the draft check to refuse.
func (c *Claude) PlanScript(ctx context.Context, r ScriptRequest) (Script, error) {
	text, err := plannerPrompt(r)
	if err != nil {
		return Script{}, fmt.Errorf("%w: %v", ErrRejected, err)
	}
	if est := c.EstimateScriptMicros(r); c.MaxCallMicros > 0 && est > c.MaxCallMicros {
		return Script{}, fmt.Errorf("%w: estimate US$%.4f is above PROVIDER_MAX_CALL_USD US$%.4f: nothing was sent to Anthropic",
			ErrCostCeiling, float64(est)/1e6, float64(c.MaxCallMicros)/1e6)
	}
	answer, cost, err := c.Message(ctx, text, scriptSchema)
	if err != nil && !errors.Is(err, ErrContentRefused) {
		return Script{}, err
	}
	out := Script{Model: ClaudeModel, CostMicros: cost, CostSource: "provider"}
	var s struct {
		Shared   []ScriptShot    `json:"shared"`
		Variants []ScriptVariant `json:"variants"`
	}
	if json.Unmarshal(answer, &s) == nil {
		out.Shared, out.Variants = s.Shared, s.Variants
	}
	return out, nil
}

// plannerPrompt is the filled Step 06 Prompt Template followed by the brief, the Character, the SKUs, the Scenes and
// the Approved Claims with their IDs, then the JSON shape of a drafted storyboard.
func plannerPrompt(r ScriptRequest) (string, error) {
	p, err := prompt.Render("step06.planner", prompt.Inputs{Duration: r.Target, Language: r.Language, Category: r.Category})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(p.Text)
	fmt.Fprintf(&b, "\n\nBrief:\n- Core message: %s\n- Goal: %s\n- Audience: %s\n- Tone: %s\n- Call to action: %s\n",
		r.CoreMessage, r.Goal, r.Audience, r.Tone, r.CTA)
	fmt.Fprintf(&b, "\nCharacter: %s, a %s.\n- Persona: %s\n- Physical description: %s\n", r.Character, r.Subject, r.Persona, r.Description)
	b.WriteString("\nSKUs:\n")
	for _, k := range r.SKUs {
		fmt.Fprintf(&b, "- %s\n", k)
	}
	b.WriteString("\nScenes, by ID:\n")
	for _, s := range r.Scenes {
		fmt.Fprintf(&b, "- %d: %s\n", s.VersionID, s.Name)
	}
	b.WriteString("\nApproved Claims, by ID. Dialogue states no other claim:\n")
	for _, c := range r.Claims {
		fmt.Fprintf(&b, "- %d: %s\n", c.ID, c.Text)
	}
	fmt.Fprintf(&b, "\nReturn the storyboard as JSON. \"shared\" holds the three Shots every Variant shares, in this order: "+
		"product_reveal, demonstration, result_detail. \"variants\" holds %d objects, one per Variant, each with its own \"hook\" "+
		"and \"cta\" Shot; no two hooks and no two CTAs say the same. Every Shot has: role; seconds, from 1 to 60; framing; "+
		"action, which also says how the product is visible and which source assets the Shot needs; dialogue, the spoken line or voice-over, empty for silent footage; audio_mode, talking when the Character "+
		"speaks on camera, voice_over for narration over footage, silent for footage without speech; scene_version_id, a "+
		"Scene ID above or 0 for none; claim_ids, the IDs of the Approved Claims its dialogue states.", r.Variants)
	return b.String(), nil
}

// scriptSchema is the structured output of the planner: the draft shape, with every field required.
var scriptSchema = func() map[string]any {
	object := func(props map[string]any) map[string]any {
		required := make([]string, 0, len(props))
		for k := range props {
			required = append(required, k)
		}
		slices.Sort(required)
		return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	}
	enum := func(v ...string) map[string]any { return map[string]any{"type": "string", "enum": v} }
	str, integer := map[string]any{"type": "string"}, map[string]any{"type": "integer"}
	shot := object(map[string]any{
		"role":             enum("hook", "product_reveal", "demonstration", "result_detail", "cta"),
		"seconds":          integer,
		"framing":          enum("wide", "medium", "close_up"),
		"action":           str,
		"dialogue":         str,
		"audio_mode":       enum("talking", "voice_over", "silent"),
		"scene_version_id": integer,
		"claim_ids":        map[string]any{"type": "array", "items": integer},
	})
	return object(map[string]any{
		"shared":   map[string]any{"type": "array", "items": shot},
		"variants": map[string]any{"type": "array", "items": object(map[string]any{"hook": shot, "cta": shot})},
	})
}()

// voicePromptSchema is the structured answer of Step 04: the voice description alone.
var voicePromptSchema = map[string]any{"type": "object", "properties": map[string]any{"voice_prompt": map[string]any{"type": "string"}},
	"required": []string{"voice_prompt"}, "additionalProperties": false}

// EstimateVoicePromptMicros is a ceiling: one portrait, the short prompt, and the answer priced at max_tokens.
func (c *Claude) EstimateVoicePromptMicros() int64 {
	return int64(claudeTokensPerFrame+500)*claudeInputMicrosPerToken + claudeMaxTokens*claudeOutputMicrosPerToken
}

// WriteVoicePrompt sends the master portrait with the Step 04 Prompt Template and returns the ElevenLabs Voice Design
// prompt Claude wrote. A paid answer that holds none comes back with its cost and no text, for the caller to refuse.
func (c *Claude) WriteVoicePrompt(ctx context.Context, p VoicePrompt) (VoiceDescription, error) {
	if est := c.EstimateVoicePromptMicros(); c.MaxCallMicros > 0 && est > c.MaxCallMicros {
		return VoiceDescription{}, fmt.Errorf("%w: estimate US$%.4f is above PROVIDER_MAX_CALL_USD US$%.4f: nothing was sent to Anthropic",
			ErrCostCeiling, float64(est)/1e6, float64(c.MaxCallMicros)/1e6)
	}
	content := []map[string]any{
		{"type": "image", "source": map[string]any{"type": "base64", "media_type": http.DetectContentType(p.Image), "data": base64.StdEncoding.EncodeToString(p.Image)}},
		{"type": "text", "text": p.Prompt + "\n\nAnswer with the voice prompt alone, in English, in at most 1000 characters."},
	}
	answer, cost, err := c.Message(ctx, content, voicePromptSchema)
	if err != nil {
		return VoiceDescription{CostMicros: cost}, err
	}
	var a struct {
		VoicePrompt string `json:"voice_prompt"`
	}
	_ = json.Unmarshal(answer, &a) // an answer without one leaves Text empty
	return VoiceDescription{Text: strings.TrimSpace(a.VoicePrompt), CostMicros: cost}, nil
}
