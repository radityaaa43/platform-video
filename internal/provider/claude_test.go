package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// claudeAnswer is a Messages API response as documented: an empty thinking block, then the text block that holds the
// structured output, the stop reason and the usage.
func claudeAnswer(stop, text string) string {
	b, _ := json.Marshal(map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
		"content":     []map[string]any{{"type": "thinking", "thinking": "", "signature": "sig"}, {"type": "text", "text": text}},
		"stop_reason": stop,
		"usage":       map[string]any{"input_tokens": 1200, "output_tokens": 900},
	})
	return string(b)
}

const plannedJSON = `{
 "shared": [
  {"role":"product_reveal","seconds":4,"framing":"close_up","action":"Botol serum di meja","dialogue":"Kenalan dengan Serum Rose.","audio_mode":"voice_over","scene_version_id":12,"claim_ids":[]},
  {"role":"demonstration","seconds":6,"framing":"medium","action":"Sari meneteskan serum ke telapak tangan","dialogue":"","audio_mode":"silent","scene_version_id":12,"claim_ids":[]},
  {"role":"result_detail","seconds":4,"framing":"close_up","action":"Kulit tampak segar","dialogue":"Kulit terasa lembap 24 jam.","audio_mode":"voice_over","scene_version_id":0,"claim_ids":[7]}
 ],
 "variants": [
  {"hook":{"role":"hook","seconds":3,"framing":"medium","action":"Sari menyapa kamera","dialogue":"Kulit kering terus?","audio_mode":"talking","scene_version_id":12,"claim_ids":[]},
   "cta":{"role":"cta","seconds":3,"framing":"medium","action":"Sari menunjuk ke bawah","dialogue":"Cek keranjang kuning.","audio_mode":"talking","scene_version_id":12,"claim_ids":[]}}
 ]
}`

func planRequest() ScriptRequest {
	return ScriptRequest{
		CoreMessage: "Serum Rose bikin kulit lembap seharian", Variants: 1, Goal: "Naikkan penjualan", Audience: "Perempuan 25-35",
		Language: "id", Tone: "Hangat", CTA: "Beli sekarang", Target: 30, Category: "Serum Rose",
		Character: "Sari", Subject: "woman", Persona: "Presenter ramah.", Description: "Rambut hitam sebahu, kulit sawo matang.",
		SKUs: []string{"Serum Rose - Serum Rose 30 ml"}, Scenes: []ScriptScene{{VersionID: 12, Name: "Kamar"}},
		Claims: []ScriptClaim{{ID: 7, Text: "Kulit terasa lembap 24 jam"}},
	}
}

// The planner sends one Messages API request to the pinned model, with the Step 06 Prompt Template filled and followed
// by the brief, the Character, the SKUs, the Scenes and the Approved Claims by ID, and asks for structured JSON. The
// answer is parsed into the draft shape, and the cost comes from the reported usage.
func TestClaudePlansAScriptWithTheStep06PromptAndCostsItFromUsage(t *testing.T) {
	var body struct {
		Model        string `json:"model"`
		MaxTokens    int    `json:"max_tokens"`
		OutputConfig struct {
			Format struct {
				Type   string         `json:"type"`
				Schema map[string]any `json:"schema"`
			} `json:"format"`
		} `json:"output_config"`
		Messages []struct{ Role, Content string } `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "test-key" ||
			r.Header.Get("anthropic-version") != "2026-10-21" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request %s %s %v", r.Method, r.URL, r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Write([]byte(claudeAnswer("end_turn", plannedJSON)))
	}))
	defer srv.Close()
	c := &Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}

	s, err := c.PlanScript(context.Background(), planRequest())
	if err != nil {
		t.Fatal(err)
	}
	if body.Model != "claude-opus-5-5" || body.MaxTokens <= 0 || body.OutputConfig.Format.Type != "json_schema" ||
		body.OutputConfig.Format.Schema["type"] != "object" || len(body.Messages) != 1 || body.Messages[0].Role != "user" {
		t.Fatalf("request %+v", body)
	}
	p := body.Messages[0].Content
	for _, want := range []string{
		"Create a 30-second vertical Indonesian Serum Rose product demo. Return a shot list with shot ID, duration, framing, action, dialogue or voice-over, product visibility, and required source assets. Use only approved claims. Avoid fabricated testimonials and exaggerated before/after results. Use natural spoken Indonesian and short sentences.",
		"Serum Rose bikin kulit lembap seharian", "Naikkan penjualan", "Perempuan 25-35", "Hangat", "Beli sekarang",
		"Sari", "woman", "Presenter ramah.", "Rambut hitam sebahu, kulit sawo matang.",
		"Serum Rose - Serum Rose 30 ml", "12: Kamar", "7: Kulit terasa lembap 24 jam",
		"talking", "voice_over", "silent",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	if !strings.HasPrefix(p, "Create a 30-second") {
		t.Errorf("the Step 06 text does not open the prompt:\n%s", p)
	}

	if len(s.Shared) != 3 || len(s.Variants) != 1 {
		t.Fatalf("script %+v", s)
	}
	want := ScriptShot{Role: "result_detail", Seconds: 4, Framing: "close_up", Action: "Kulit tampak segar", Dialogue: "Kulit terasa lembap 24 jam.", AudioMode: "voice_over", ClaimIDs: []int64{7}}
	if got := s.Shared[2]; got.Role != want.Role || got.Seconds != want.Seconds || got.Framing != want.Framing || got.Action != want.Action ||
		got.Dialogue != want.Dialogue || got.AudioMode != want.AudioMode || got.SceneVersionID != 0 || !slices.Equal(got.ClaimIDs, want.ClaimIDs) {
		t.Errorf("result detail %+v", got)
	}
	if s.Shared[1].AudioMode != "silent" || s.Shared[0].SceneVersionID != 12 || s.Variants[0].Hook.Dialogue != "Kulit kering terus?" ||
		s.Variants[0].CTA.Role != "cta" || s.Variants[0].Hook.AudioMode != "talking" {
		t.Errorf("shots %+v", s)
	}
	// 1,200 input tokens at US$4 and 900 output tokens at US$20 per million.
	if s.Model != "claude-opus-5-5" || s.CostMicros != 22_800 || s.CostSource != "provider" {
		t.Errorf("model %q, cost %d from %q", s.Model, s.CostMicros, s.CostSource)
	}
	if e := c.EstimateScriptMicros(planRequest()); e < s.CostMicros {
		t.Errorf("estimate %d is below a typical actual cost %d", e, s.CostMicros)
	}
}

// A paid answer that cannot be used (a refusal, a cut-off at max_tokens, text that is not the JSON shape) keeps its cost
// and comes back empty, so the draft check refuses it with the cost on record. A failure that may have reached the
// vendor is ambiguous and a client error is a refusal; neither is retried.
func TestClaudeUnusableAnswersKeepTheirCostAndFailuresAreClassified(t *testing.T) {
	for name, answer := range map[string]string{
		"refusal":    claudeAnswer("refusal", ""),
		"max_tokens": claudeAnswer("max_tokens", `{"shared":[`),
		"not json":   claudeAnswer("end_turn", "Maaf, saya tidak bisa."),
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(answer)) }))
			defer srv.Close()
			s, err := (&Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}).PlanScript(context.Background(), planRequest())
			if err != nil || len(s.Shared) != 0 || len(s.Variants) != 0 || s.CostMicros != 22_800 || s.CostSource != "provider" {
				t.Errorf("%+v, %v", s, err)
			}
		})
	}
	for status, want := range map[int]error{http.StatusInternalServerError: ErrAmbiguous, 529: ErrAmbiguous, http.StatusBadRequest: ErrRejected} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		_, err := (&Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}).PlanScript(context.Background(), planRequest())
		srv.Close()
		if !errors.Is(err, want) {
			t.Errorf("HTTP %d: %v, want %v", status, err, want)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		conn.Close() // the request was sent, then the connection dropped
	}))
	defer srv.Close()
	if _, err := (&Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}).PlanScript(context.Background(), planRequest()); !errors.Is(err, ErrAmbiguous) {
		t.Errorf("dropped connection: %v", err)
	}
}

// A draft whose estimate is above PROVIDER_MAX_CALL_USD is refused before anything is sent (ADR-0015).
func TestClaudeRefusesADraftAboveThePerCallCeilingBeforeSending(t *testing.T) {
	sent := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sent = true }))
	defer srv.Close()
	c := &Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client(), MaxCallMicros: 100_000} // US$0.10
	if _, err := c.PlanScript(context.Background(), planRequest()); !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "PROVIDER_MAX_CALL_USD") || sent {
		t.Errorf("over the ceiling: %v, sent %v", err, sent)
	}
}
