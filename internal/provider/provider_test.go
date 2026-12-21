package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/storage"
)

func TestWAVDuration(t *testing.T) {
	ms, err := WAVDurationMs(SilentWAV(2500))
	if err != nil || ms != 2500 {
		t.Fatalf("got %d %v", ms, err)
	}
	if _, err := WAVDurationMs([]byte("ID3 mp3")); err == nil {
		t.Fatal("want error for non-WAV")
	}
}

func TestElevenLabsSynthesize(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/text-to-speech/voice-1" || r.URL.Query().Get("output_format") != "wav_24000" ||
			r.Header.Get("xi-api-key") != "k" {
			t.Errorf("unexpected request %s %v", r.URL, r.Header)
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("character-cost", "1000")
		w.Header().Set("request-id", "req-1")
		w.Write(SilentWAV(1200))
	}))
	defer srv.Close()
	e := &ElevenLabs{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client(), MicrosPerKChars: 80_000}
	a, err := e.Synthesize(context.Background(), Speech{VoiceID: "voice-1", Model: "eleven_v3", Language: "id", Text: "Halo"})
	if err != nil {
		t.Fatal(err)
	}
	if got["language_code"] != "id" || got["model_id"] != "eleven_v3" || got["text"] != "Halo" {
		t.Fatalf("body %v", got)
	}
	if a.DurationMs != 1200 || a.CostMicros != 80_000 || a.CostSource != "provider" || a.RequestID != "req-1" {
		t.Fatalf("audio %+v", a)
	}
}

// A request with no model gets the pinned one, whose documentation lists Indonesian; without a character-cost header
// the estimate stays the cost.
func TestElevenLabsPinsTheIndonesianModelAndKeepsTheEstimateWithoutCharacterCost(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/text-to-speech/21m00Tcm4TlvDq8ikWAM" || r.URL.Query().Get("output_format") != "wav_24000" {
			t.Errorf("unexpected request %s", r.URL)
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.Write(SilentWAV(1000))
	}))
	defer srv.Close()
	e := &ElevenLabs{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client(), MicrosPerKChars: 80_000}
	a, err := e.Synthesize(context.Background(), Speech{VoiceID: "21m00Tcm4TlvDq8ikWAM", Language: "id", Text: "Halo semua"})
	if err != nil {
		t.Fatal(err)
	}
	if got["model_id"] != "eleven_v3" || got["language_code"] != "id" {
		t.Fatalf("body %v", got)
	}
	if a.CostMicros != 800 || a.CostSource != "estimate" { // 10 characters at US$0.08 per 1,000
		t.Fatalf("audio %+v", a)
	}
}

func TestElevenLabsErrorClassification(t *testing.T) {
	for code, want := range map[int]error{400: ErrRejected, 429: ErrRejected, 500: ErrAmbiguous} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
		e := &ElevenLabs{BaseURL: srv.URL, HTTP: srv.Client()}
		if _, err := e.Synthesize(context.Background(), Speech{VoiceID: "v"}); !errors.Is(err, want) {
			t.Errorf("HTTP %d: want %v, got %v", code, want, err)
		}
		srv.Close()
	}
	e := &ElevenLabs{BaseURL: "http://127.0.0.1:1", HTTP: http.DefaultClient}
	if _, err := e.Synthesize(context.Background(), Speech{VoiceID: "v"}); !errors.Is(err, ErrAmbiguous) {
		t.Errorf("transport error: want ErrAmbiguous, got %v", err)
	}
}

func TestHeyGenSubmitUsesExternalAudio(t *testing.T) {
	dir := t.TempDir()
	img, aud := filepath.Join(dir, "c.png"), filepath.Join(dir, "a.wav")
	os.WriteFile(img, []byte("png"), 0o600)
	os.WriteFile(aud, SilentWAV(1000), 0o600)

	var created map[string]any
	var idem string
	uploads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "k" {
			t.Errorf("missing api key on %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/v3/assets":
			uploads++
			f, _, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
			} else {
				io.ReadAll(f)
			}
			w.Write([]byte(`{"data":{"asset_id":"asset-` + string(rune('0'+uploads)) + `"}}`))
		case "/v3/videos":
			idem = r.Header.Get("Idempotency-Key")
			json.NewDecoder(r.Body).Decode(&created)
			w.Write([]byte(`{"data":{"video_id":"vid-1","status":"waiting"}}`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	h := &HeyGen{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client(), MicrosPerSecond: 100_000}
	id, err := h.Submit(context.Background(), TalkingVideo{ImagePath: img, AudioPath: aud, AudioDurationMs: 1000, IdempotencyKey: "op-1",
		Expressiveness: "high", MotionPrompt: "relaxed eye contact"})
	if err != nil || id != "vid-1" {
		t.Fatalf("id %q err %v", id, err)
	}
	if idem != "op-1" || created["audio_asset_id"] != "asset-2" {
		t.Fatalf("idempotency %q body %v", idem, created)
	}
	if engine, _ := created["engine"].(map[string]any); engine["type"] != "avatar_iv" {
		t.Fatalf("engine not pinned: %v", created["engine"])
	}
	if created["resolution"] != "1080p" || created["aspect_ratio"] != "9:16" {
		t.Fatalf("want 9:16 1080p, got %v %v", created["aspect_ratio"], created["resolution"])
	}
	if created["expressiveness"] != "high" || created["motion_prompt"] != "relaxed eye contact" {
		t.Fatalf("talking settings not sent: expressiveness %v motion_prompt %v", created["expressiveness"], created["motion_prompt"])
	}
	if _, ok := created["voice_id"]; ok || created["script"] != nil {
		t.Fatal("must not use a HeyGen voice")
	}
}

func TestHeyGenSubmitConflictIsAmbiguous(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "c.png")
	os.WriteFile(img, []byte("png"), 0o600)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v3/assets" {
			w.Write([]byte(`{"data":{"asset_id":"a"}}`))
			return
		}
		w.WriteHeader(http.StatusConflict)
		w.Write([]byte(`{"error":{"code":"request_in_progress"}}`))
	}))
	defer srv.Close()
	h := &HeyGen{BaseURL: srv.URL, HTTP: srv.Client()}
	if _, err := h.Submit(context.Background(), TalkingVideo{ImagePath: img, AudioPath: img, IdempotencyKey: "op"}); !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("want ErrAmbiguous, got %v", err)
	}
}

// In the worker a Take's still and audio are Storage keys, not files.
func TestHeyGenUploadsTheStillAndAudioFromStorage(t *testing.T) {
	store, err := storage.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	store.Put(context.Background(), "brands/1/takes/still.png", strings.NewReader("png bytes"))
	store.Put(context.Background(), "brands/1/takes/audio.wav", bytes.NewReader(SilentWAV(1000)))
	var uploaded []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v3/assets" {
			f, _, _ := r.FormFile("file")
			b, _ := io.ReadAll(f)
			uploaded = append(uploaded, string(b[:4]))
			w.Write([]byte(`{"data":{"asset_id":"a"}}`))
			return
		}
		w.Write([]byte(`{"data":{"video_id":"vid-1"}}`))
	}))
	defer srv.Close()
	h := &HeyGen{BaseURL: srv.URL, HTTP: srv.Client(), Storage: store}
	if _, err := h.Submit(context.Background(), TalkingVideo{ImagePath: "brands/1/takes/still.png", AudioPath: "brands/1/takes/audio.wav", IdempotencyKey: "op"}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(uploaded, ",") != "png ,RIFF" {
		t.Fatalf("uploaded %q", uploaded)
	}
}

// HeyGen has no lookup by idempotency key, so Submit titles the video with it and Find lists videos by that title: an
// uncertain submit is reconciled, never sent twice. The title filter matches substrings, so only an exact title counts.
func TestHeyGenFindsAnUncertainSubmitByItsTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/v3/videos" || r.Header.Get("x-api-key") != "k" {
			t.Errorf("unexpected %s", r.URL)
		}
		switch {
		case q.Get("title") == "op-1" && q.Get("token") == "":
			w.Write([]byte(`{"data":[{"id":"vid-10","title":"op-10"}],"has_more":true,"next_token":"p2"}`))
		case q.Get("title") == "op-1" && q.Get("token") == "p2":
			w.Write([]byte(`{"data":[{"id":"vid-7","title":"op-1"}],"has_more":false,"next_token":null}`))
		default:
			w.Write([]byte(`{"data":[],"has_more":false,"next_token":null}`))
		}
	}))
	defer srv.Close()
	h := &HeyGen{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client()}
	if id, found, err := h.Find(context.Background(), "op-1"); err != nil || !found || id != "vid-7" {
		t.Fatalf("op-1: %q %v %v", id, found, err)
	}
	if id, found, err := h.Find(context.Background(), "op-2"); err != nil || found {
		t.Fatalf("op-2 was never received: %q %v %v", id, found, err)
	}
}

func TestHeyGenStatus(t *testing.T) {
	body := map[string]string{
		"vid-done": `{"data":{"status":"completed","video_url":"https://x/v.mp4","duration":4.5}}`,
		"vid-fail": `{"data":{"status":"failed","failure_code":"moderation_rejected","failure_message":"no"}}`,
		"vid-wait": `{"data":{"status":"waiting"}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body[strings.TrimPrefix(r.URL.Path, "/v3/videos/")]))
	}))
	defer srv.Close()
	h := &HeyGen{BaseURL: srv.URL, HTTP: srv.Client(), MicrosPerSecond: 100_000}
	ctx := context.Background()
	if st, _ := h.Status(ctx, "vid-done"); st.State != VideoCompleted || st.DurationMs != 4500 || st.CostMicros != 450_000 {
		t.Fatalf("done %+v", st)
	}
	if st, _ := h.Status(ctx, "vid-fail"); st.State != VideoFailed || st.FailureCode != "moderation_rejected" {
		t.Fatalf("fail %+v", st)
	}
	if st, _ := h.Status(ctx, "vid-wait"); st.State != VideoPending {
		t.Fatalf("wait %+v", st)
	}
}

func TestFakePlanScriptDraftsDistinctHooksAndCTAsAndSharedShots(t *testing.T) {
	f := &Fake{}
	req := ScriptRequest{CoreMessage: "Serum lembap", Variants: 3, CTA: "Beli sekarang", Claims: []ScriptClaim{{ID: 7, Text: "Lembap 24 jam"}}}
	sc, err := f.PlanScript(context.Background(), req)
	if err != nil || len(sc.Variants) != 3 || len(sc.Shared) != 3 || sc.Shared[2].ClaimIDs[0] != 7 {
		t.Fatalf("%+v %v", sc, err)
	}
	if sc.Variants[0].Hook.Dialogue == sc.Variants[1].Hook.Dialogue || sc.Variants[0].CTA.Dialogue == sc.Variants[2].CTA.Dialogue {
		t.Error("hooks or CTAs repeat across Variants")
	}
	if sc.CostMicros != f.EstimateScriptMicros(req) || f.Calls() != 1 {
		t.Errorf("cost %d, calls %d", sc.CostMicros, f.Calls())
	}
	if _, err := (&Fake{Mode: FakeReject}).PlanScript(context.Background(), req); !errors.Is(err, ErrRejected) {
		t.Errorf("reject mode: %v", err)
	}
	if _, err := (&Fake{Mode: FakeAmbiguous}).PlanScript(context.Background(), req); !errors.Is(err, ErrAmbiguous) {
		t.Errorf("ambiguous mode: %v", err)
	}
}
