package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// pngHeader is enough of a PNG for content sniffing; the vendor test servers never decode it.
var pngHeader = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

const testPreviewText = "Halo, aku Nadia. Ini lipstik favoritku untuk dipakai seharian, warnanya tahan lama dan nyaman sekali di bibir."

// Voice Design sends the description and the preview text to the pinned model and asks for MP3; of the previews it
// answers with, the first is kept with its generated voice ID, and the cost comes from the character-cost header.
func TestElevenLabsDesignsAVoiceWithThePinnedModel(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/text-to-voice/design" || r.URL.Query().Get("output_format") != "mp3_44100_128" ||
			r.Header.Get("xi-api-key") != "test-key" {
			t.Errorf("unexpected request %s %s %v", r.Method, r.URL, r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("character-cost", "110")
		previews := []map[string]any{}
		for i, id := range []string{"genA", "genB", "genC"} {
			previews = append(previews, map[string]any{"audio_base_64": base64.StdEncoding.EncodeToString([]byte{'I', 'D', '3', byte(i)}),
				"generated_voice_id": id, "media_type": "audio/mpeg", "duration_secs": 6.2, "language": "id"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"previews": previews, "text": testPreviewText})
	}))
	defer srv.Close()
	e := &ElevenLabs{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client(), MicrosPerKChars: 300_000, MaxCallMicros: 5_000_000}

	p, err := e.DesignVoice(context.Background(), VoiceDesign{Description: "A warm adult voice.", Text: testPreviewText})
	if err != nil {
		t.Fatal(err)
	}
	if body["model_id"] != "eleven_ttv_v3" || body["voice_description"] != "A warm adult voice." || body["text"] != testPreviewText {
		t.Errorf("request body %v", body)
	}
	if !bytes.Equal(p.Audio, []byte{'I', 'D', '3', 0}) || p.MediaType != "audio/mpeg" || p.GeneratedVoiceID != "genA" ||
		p.CostMicros != 33_000 || p.CostSource != "provider" {
		t.Errorf("preview %+v", p)
	}
}

// A design estimated above PROVIDER_MAX_CALL_USD is refused before anything is sent.
func TestElevenLabsRefusesADesignAboveTheCallCeiling(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("a refused design reached ElevenLabs") }))
	defer srv.Close()
	e := &ElevenLabs{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client(), MicrosPerKChars: 300_000, MaxCallMicros: 1}
	if _, err := e.DesignVoice(context.Background(), VoiceDesign{Description: "A warm adult voice.", Text: testPreviewText}); !errors.Is(err, ErrRejected) {
		t.Fatalf("err %v, want ErrRejected", err)
	}
}

// Voice Design has no idempotency key: a timeout after the request was sent is ambiguous, never retried.
func TestElevenLabsDesignTimeoutIsAmbiguous(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(200 * time.Millisecond) }))
	defer srv.Close()
	e := &ElevenLabs{APIKey: "test-key", BaseURL: srv.URL, HTTP: &http.Client{Timeout: 50 * time.Millisecond}, MicrosPerKChars: 300_000}
	if _, err := e.DesignVoice(context.Background(), VoiceDesign{Description: "A warm adult voice.", Text: testPreviewText}); !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("err %v, want ErrAmbiguous", err)
	}
}

// Creating the voice sends the chosen preview's generated voice ID with a name and description, and returns the voice ID
// speech then uses.
func TestElevenLabsCreatesTheVoiceFromAPreview(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/text-to-voice" || r.Header.Get("xi-api-key") != "test-key" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"voice_id":"VoiceNadia01","name":"Suara Nadia","category":"generated"}`))
	}))
	defer srv.Close()
	e := &ElevenLabs{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}
	id, err := e.CreateVoice(context.Background(), "Suara Nadia", "A warm adult voice.", "genA")
	if err != nil || id != "VoiceNadia01" {
		t.Fatalf("id %q, err %v", id, err)
	}
	if body["voice_name"] != "Suara Nadia" || body["voice_description"] != "A warm adult voice." || body["generated_voice_id"] != "genA" {
		t.Errorf("request body %v", body)
	}
}

// The Step 04 voice prompt goes to the pinned Claude model with the master portrait as an image block before the
// prompt, asks for structured JSON, and costs the reported usage.
func TestClaudeWritesTheVoicePromptFromThePortrait(t *testing.T) {
	var body struct {
		Model    string `json:"model"`
		Messages []struct {
			Content []struct {
				Type   string `json:"type"`
				Text   string `json:"text"`
				Source struct {
					Type      string `json:"type"`
					MediaType string `json:"media_type"`
					Data      string `json:"data"`
				} `json:"source"`
			} `json:"content"`
		} `json:"messages"`
		OutputConfig struct {
			Format struct {
				Type string `json:"type"`
			} `json:"format"`
		} `json:"output_config"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(claudeAnswer("end_turn", `{"voice_prompt":"A warm, clear adult female voice."}`)))
	}))
	defer srv.Close()
	c := &Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client(), MaxCallMicros: 5_000_000}
	d, err := c.WriteVoicePrompt(context.Background(), VoicePrompt{Prompt: "Create a voice prompt.", Image: pngHeader})
	if err != nil {
		t.Fatal(err)
	}
	if d.Text != "A warm, clear adult female voice." || d.CostMicros != 1200*4+900*20 {
		t.Errorf("description %+v", d)
	}
	if body.Model != "claude-opus-5-5" || body.OutputConfig.Format.Type != "json_schema" || len(body.Messages) != 1 || len(body.Messages[0].Content) != 2 {
		t.Fatalf("request %+v", body)
	}
	img, text := body.Messages[0].Content[0], body.Messages[0].Content[1]
	if img.Type != "image" || img.Source.Type != "base64" || img.Source.MediaType != "image/png" || img.Source.Data != base64.StdEncoding.EncodeToString(pngHeader) {
		t.Errorf("image block %+v", img)
	}
	if text.Type != "text" || !strings.HasPrefix(text.Text, "Create a voice prompt.") {
		t.Errorf("text block %+v", text)
	}
}

// A timeout after the voice prompt was sent is ambiguous, never retried.
func TestClaudeVoicePromptTimeoutIsAmbiguous(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(200 * time.Millisecond) }))
	defer srv.Close()
	c := &Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: &http.Client{Timeout: 50 * time.Millisecond}}
	if _, err := c.WriteVoicePrompt(context.Background(), VoicePrompt{Prompt: "Create a voice prompt.", Image: pngHeader}); !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("err %v, want ErrAmbiguous", err)
	}
}
