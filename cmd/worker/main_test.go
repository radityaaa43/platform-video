package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

// vendor stands in for the network: it counts every request that leaves the worker and answers with reply.
type vendor struct {
	calls atomic.Int32
	reply func(*http.Request) *http.Response
}

func (v *vendor) RoundTrip(r *http.Request) (*http.Response, error) {
	v.calls.Add(1)
	if v.reply == nil {
		return nil, errors.New("no request may leave in this test")
	}
	return v.reply(r), nil
}

func liveEnv(extra map[string]string) func(string) string {
	m := map[string]string{"APP_ENV": "test", "PROVIDERS_LIVE": "true", "ELEVENLABS_API_KEY": "fake", "HEYGEN_API_KEY": "fake", "FAL_KEY": "fake",
		"ANTHROPIC_API_KEY": "fake", "OPENAI_API_KEY": "fake", "ELEVENLABS_USD_PER_1K_CHARS": "0.08", "HEYGEN_USD_PER_SECOND": "0.10", "FAL_USD_PER_SECOND": "0.08"}
	for k, v := range extra {
		m[k] = v
	}
	return envOf(m)
}

func store(t *testing.T) storage.Storage {
	s, err := storage.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// Fakes are for development and test only: any other environment has no Provider and the worker refuses to start, so
// the jobs a lock queued stay queued instead of being worked by a fake or by a live Provider nobody configured.
func TestFakeProvidersAreAllowedOnlyInDevelopmentAndTest(t *testing.T) {
	for env, ok := range map[string]bool{"development": true, "test": true, "production": false, "staging": false, "": false} {
		kf, act, voice, talking, err := providers(envOf(map[string]string{"APP_ENV": env}), store(t), nil)
		if (err == nil) != ok || (err == nil) != (kf != nil && act != nil && voice != nil && talking != nil) {
			t.Errorf("APP_ENV=%q: err=%v", env, err)
		}
		if ok && (voice.Name() != "fake" || talking.Name() != "fake") {
			t.Errorf("APP_ENV=%q without PROVIDERS_LIVE: %s and %s, want fakes", env, voice.Name(), talking.Name())
		}
	}
}

// A live configuration without a key the worker needs stops it at start, never falling back to a fake (ADR-0015).
func TestLiveProvidersWithoutAKeyStopTheWorkerAtStartNamingTheKey(t *testing.T) {
	env := liveEnv(map[string]string{"HEYGEN_API_KEY": "", "DATABASE_URL": "postgres://nowhere.invalid/platform", "STORAGE_DIR": t.TempDir()})
	err := run(t.Context(), env)
	if err == nil || !strings.Contains(err.Error(), "HEYGEN_API_KEY") || strings.Contains(err.Error(), "ELEVENLABS_API_KEY") {
		t.Fatalf("want a refusal naming HEYGEN_API_KEY only, got %v", err)
	}
}

// With PROVIDERS_LIVE=true and the keys set, speech goes to ElevenLabs and talking video to HeyGen.
func TestLiveProvidersSpeakThroughElevenLabsAndHeyGen(t *testing.T) {
	v := &vendor{reply: func(r *http.Request) *http.Response {
		if r.URL.Host != "api.elevenlabs.io" || r.Header.Get("xi-api-key") != "fake" {
			t.Errorf("unexpected request %s", r.URL)
		}
		h := http.Header{}
		h.Set("character-cost", "4")
		return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(bytes.NewReader(provider.SilentWAV(800)))}
	}}
	_, _, voice, talking, err := providers(liveEnv(nil), store(t), &http.Client{Transport: v})
	if err != nil {
		t.Fatal(err)
	}
	if voice.Name() != "elevenlabs" || talking.Name() != "heygen" {
		t.Fatalf("live Providers %s and %s", voice.Name(), talking.Name())
	}
	a, err := voice.Synthesize(t.Context(), provider.Speech{VoiceID: "voice-1", Language: "id", Text: "Halo"})
	if err != nil || a.DurationMs != 800 || a.CostSource != "provider" || v.calls.Load() != 1 {
		t.Fatalf("audio %+v, err %v, %d requests", a, err, v.calls.Load())
	}
}

// PROVIDER_MAX_CALL_USD (default 5) refuses one call whose estimate is above it before any request leaves, as a refusal
// the Runner records on the Render Job and never retries.
func TestACallAboveTheCeilingIsRefusedBeforeAnyRequestLeaves(t *testing.T) {
	v := &vendor{}
	_, _, voice, _, err := providers(liveEnv(map[string]string{"PROVIDER_MAX_CALL_USD": "0.05"}), store(t), &http.Client{Transport: v})
	if err != nil {
		t.Fatal(err)
	}
	_, err = voice.Synthesize(t.Context(), provider.Speech{VoiceID: "voice-1", Text: strings.Repeat("x", 1000)}) // US$0.08
	if !errors.Is(err, provider.ErrRejected) || !strings.Contains(err.Error(), "PROVIDER_MAX_CALL_USD") {
		t.Errorf("speech over the ceiling: %v", err)
	}

	_, _, _, talking, err := providers(liveEnv(nil), store(t), &http.Client{Transport: v})
	if err != nil {
		t.Fatal(err)
	}
	_, err = talking.Submit(t.Context(), provider.TalkingVideo{ImagePath: "brands/1/still.png", AudioPath: "brands/1/audio.wav",
		AudioDurationMs: 60_000, IdempotencyKey: "op-1"}) // US$6 against the default US$5
	if !errors.Is(err, provider.ErrRejected) || !strings.Contains(err.Error(), "PROVIDER_MAX_CALL_USD") {
		t.Errorf("talking video over the default ceiling: %v", err)
	}
	if n := v.calls.Load(); n != 0 {
		t.Errorf("%d requests left the worker", n)
	}
}

// Actions go to fal.ai when live: without FAL_KEY the worker does not start, and a live action job is held under the
// ceiling and refused, before any request leaves, while no Storage can presign the keyframe's URL.
func TestLiveActionsNeedTheFalKeyAndAPresignedInput(t *testing.T) {
	err := run(t.Context(), liveEnv(map[string]string{"FAL_KEY": "", "DATABASE_URL": "postgres://nowhere.invalid/platform", "STORAGE_DIR": t.TempDir()}))
	if err == nil || !strings.Contains(err.Error(), "FAL_KEY") {
		t.Fatalf("want a refusal naming FAL_KEY, got %v", err)
	}
	if _, err := provider.LiveFromEnv(liveEnv(map[string]string{"FAL_USD_PER_SECOND": ""}), nil); err == nil || !strings.Contains(err.Error(), "FAL_USD_PER_SECOND") {
		t.Errorf("want a refusal naming FAL_USD_PER_SECOND, got %v", err)
	}
	v := &vendor{}
	_, act, _, _, err := providers(liveEnv(nil), store(t), &http.Client{Transport: v})
	if err != nil {
		t.Fatal(err)
	}
	if act.Name() != "fal" {
		t.Fatalf("live actions on %s", act.Name())
	}
	a := provider.ActionVideo{Route: "image_to_video", KeyframeURI: "brands/1/takes/still.png", DurationSeconds: 6, IdempotencyKey: "op-1"}
	if _, err := act.SubmitAction(t.Context(), a); !errors.Is(err, provider.ErrRejected) || !strings.Contains(err.Error(), "presign") {
		t.Errorf("action without a presigner: %v", err)
	}
	_, act, _, _, _ = providers(liveEnv(map[string]string{"PROVIDER_MAX_CALL_USD": "0.10"}), store(t), &http.Client{Transport: v})
	if _, err := act.SubmitAction(t.Context(), a); !errors.Is(err, provider.ErrRejected) || !strings.Contains(err.Error(), "PROVIDER_MAX_CALL_USD") {
		t.Errorf("action over the ceiling: %v", err)
	}
	if n := v.calls.Load(); n != 0 {
		t.Errorf("%d requests left the worker", n)
	}
}

// Stills go to OpenAI when live: without OPENAI_API_KEY the worker does not start; a still reads its references from the
// worker's Storage, and one estimated above the ceiling is refused before any request leaves.
func TestLiveStillsNeedTheOpenAIKeyAndReadTheirReferencesFromStorage(t *testing.T) {
	err := run(t.Context(), liveEnv(map[string]string{"OPENAI_API_KEY": "", "DATABASE_URL": "postgres://nowhere.invalid/platform", "STORAGE_DIR": t.TempDir()}))
	if err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("want a refusal naming OPENAI_API_KEY, got %v", err)
	}
	s := store(t)
	portrait := []byte("\x89PNG\r\n\x1a\nportrait")
	if _, err := s.Put(t.Context(), "brands/1/characters/portrait.png", bytes.NewReader(portrait)); err != nil {
		t.Fatal(err)
	}
	v := &vendor{reply: func(r *http.Request) *http.Response {
		body, _ := io.ReadAll(r.Body)
		if r.URL.String() != "https://api.openai.com/v1/images/edits" || r.Header.Get("Authorization") != "Bearer fake" || !bytes.Contains(body, portrait) {
			t.Errorf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(
			`{"data":[{"b64_json":"c3RpbGw="}],"usage":{"input_tokens":10,"output_tokens":10}}`))}
	}}
	k := provider.Keyframe{Prompt: "p", References: []string{"brands/1/characters/portrait.png"}, IdempotencyKey: "op-1"}
	kf, _, _, _, err := providers(liveEnv(nil), s, &http.Client{Transport: v})
	if err != nil {
		t.Fatal(err)
	}
	stills, ok := kf.(production.StillMaker)
	if !ok || kf.Name() != "openai" {
		t.Fatalf("live stills on %s", kf.Name())
	}
	if got, err := stills.MakeKeyframe(t.Context(), k); err != nil || string(got.PNG) != "still" || got.CostMicros != 10*8+10*30 {
		t.Fatalf("still %+v, err %v", got, err)
	}
	kf, _, _, _, _ = providers(liveEnv(map[string]string{"PROVIDER_MAX_CALL_USD": "0.01"}), s, &http.Client{Transport: v})
	if _, err := kf.(production.StillMaker).MakeKeyframe(t.Context(), k); !errors.Is(err, provider.ErrRejected) || !strings.Contains(err.Error(), "PROVIDER_MAX_CALL_USD") {
		t.Errorf("still over the ceiling: %v", err)
	}
	if n := v.calls.Load(); n != 1 {
		t.Errorf("%d requests left the worker, want 1", n)
	}
}

// S3 Storage is all or nothing: some S3_ variables without the rest stop the worker at start, naming what is missing.
func TestPartlySetS3StorageStopsTheWorkerAtStartNamingTheMissingVariable(t *testing.T) {
	err := run(t.Context(), envOf(map[string]string{"APP_ENV": "test", "DATABASE_URL": "postgres://nowhere.invalid/platform", "STORAGE_DIR": t.TempDir(),
		"S3_ENDPOINT": "http://127.0.0.1:9000", "S3_BUCKET": "platform", "S3_ACCESS_KEY_ID": "platform"}))
	if err == nil || !strings.Contains(err.Error(), "S3_SECRET_ACCESS_KEY") || strings.Contains(err.Error(), "S3_BUCKET") {
		t.Fatalf("want a refusal naming S3_SECRET_ACCESS_KEY only, got %v", err)
	}
}

// With S3 Storage the worker hands its presign to fal: a live action job sends a presigned URL that reads the keyframe
// from the private bucket for 15 minutes, instead of being refused. Needs MinIO (TEST_S3_*), as in internal/storage.
func TestWithS3StorageALiveActionJobSendsPresignedURLsToFal(t *testing.T) {
	if os.Getenv("TEST_S3_ENDPOINT") == "" {
		t.Skip("TEST_S3_ENDPOINT is unset: no MinIO to test against")
	}
	s3, err := storage.S3FromEnv(func(k string) string { return os.Getenv("TEST_" + k) })
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	key := "worker-test/still.png"
	if _, err := s3.Put(ctx, key, strings.NewReader("keyframe bytes")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s3.Delete(context.WithoutCancel(ctx), key) })

	var sent struct {
		ImageURL string `json:"image_url"`
	}
	fal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fal-ai/wan/v2.2-a14b/image-to-video" || r.Header.Get("Authorization") != "Key fake" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		_, _ = io.WriteString(w, `{"request_id":"req-1"}`)
	}))
	defer fal.Close()
	toFal := &vendor{reply: func(r *http.Request) *http.Response { // what the worker sends to queue.fal.run reaches fal above
		r.URL.Scheme, r.URL.Host = "http", fal.Listener.Addr().String()
		res, err := http.DefaultTransport.RoundTrip(r)
		if err != nil {
			t.Error(err)
			return &http.Response{StatusCode: http.StatusBadGateway, Body: http.NoBody}
		}
		return res
	}}
	_, act, _, _, err := providers(liveEnv(nil), s3, &http.Client{Transport: toFal})
	if err != nil {
		t.Fatal(err)
	}
	id, err := act.SubmitAction(ctx, provider.ActionVideo{Route: "image_to_video", KeyframeURI: key, DurationSeconds: 6, IdempotencyKey: "op-1"})
	if err != nil || id != "req-1" || toFal.calls.Load() != 1 {
		t.Fatalf("submit: %q, %v, %d requests", id, err, toFal.calls.Load())
	}
	u, err := url.Parse(sent.ImageURL)
	if err != nil || u.Query().Get("X-Amz-Signature") == "" || u.Query().Get("X-Amz-Expires") != "900" {
		t.Fatalf("image_url %q is not a 15-minute presigned URL", sent.ImageURL)
	}
	res, err := http.Get(sent.ImageURL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK || string(b) != "keyframe bytes" {
		t.Fatalf("reading the presigned URL: %d %q", res.StatusCode, b)
	}
}

// Automated QC is Claude vision only with PROVIDERS_LIVE=true, under the per-call ceiling; otherwise the Fake judges.
func TestAutomatedQCIsClaudeOnlyWhenLive(t *testing.T) {
	if r, err := reviewer(envOf(map[string]string{"APP_ENV": "test"}), nil); err != nil || r.Name() != "fake" {
		t.Errorf("without PROVIDERS_LIVE: %v, %v", r, err)
	}
	r, err := reviewer(liveEnv(map[string]string{"PROVIDER_MAX_CALL_USD": "0.10"}), &http.Client{Transport: &vendor{}})
	if err != nil || r.Name() != "claude" {
		t.Fatalf("live: %v, %v", r, err)
	}
	if c, ok := r.(provider.ClaudeQC); !ok || c.APIKey != "fake" || c.MaxCallMicros != 100_000 {
		t.Errorf("live Automated QC %+v", r)
	}
}
