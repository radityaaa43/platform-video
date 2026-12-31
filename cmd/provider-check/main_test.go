package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/testdb"
)

// The fal.ai verification run is paid only with --live and a --max-cost of at most 5 USD, and an estimate above that cap
// stops it before anything is sent.
func TestActionIsGuardedByLiveAndMaxCost(t *testing.T) {
	t.Setenv("FAL_KEY", "test")
	t.Setenv("FAL_USD_PER_SECOND", "0.08")
	args := []string{"--route", "image_to_video", "--image-url", "https://storage.test/still.png?sig=x", "--seconds", "5"}
	if err := run(t.Context(), "action", append(args, "--live")); err == nil || !strings.Contains(err.Error(), "--max-cost") {
		t.Errorf("--live without --max-cost: %v", err)
	}
	if err := run(t.Context(), "action", append(args, "--live", "--max-cost", "6")); err == nil || !strings.Contains(err.Error(), "--max-cost") {
		t.Errorf("--max-cost above 5: %v", err)
	}
	// 5 s is 81 frames, US$0.405 at US$0.08 per billed second.
	if err := run(t.Context(), "action", append(args, "--live", "--max-cost", "0.40")); err == nil || !strings.Contains(err.Error(), "nothing was submitted") {
		t.Errorf("estimate above --max-cost: %v", err)
	}
	t.Setenv("FAL_KEY", "")
	if err := run(t.Context(), "action", append(args, "--live", "--max-cost", "1")); err == nil || !strings.Contains(err.Error(), "FAL_KEY") {
		t.Errorf("--live without FAL_KEY: %v", err)
	}
}

// The OpenAI keyframe verification run has no fake: it is paid only with --live and a --max-cost of at most 5 USD, it
// needs OPENAI_API_KEY, and an estimate above the cap stops it before anything is sent.
func TestKeyframeIsGuardedByLiveAndMaxCost(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test")
	args := []string{"--refs", "portrait.png,room.jpg,sku.png", "--prompt", "Image 1 is the identity reference."}
	if err := run(t.Context(), "keyframe", args); err == nil || !strings.Contains(err.Error(), "--live") {
		t.Errorf("without --live: %v", err)
	}
	if err := run(t.Context(), "keyframe", append(args, "--live")); err == nil || !strings.Contains(err.Error(), "--max-cost") {
		t.Errorf("--live without --max-cost: %v", err)
	}
	if err := run(t.Context(), "keyframe", append(args, "--live", "--max-cost", "6")); err == nil || !strings.Contains(err.Error(), "--max-cost") {
		t.Errorf("--max-cost above 5: %v", err)
	}
	// Three references are estimated at about US$0.10: 4,800 image input and 2,100 image output tokens.
	if err := run(t.Context(), "keyframe", append(args, "--live", "--max-cost", "0.05")); err == nil || !strings.Contains(err.Error(), "nothing was submitted") {
		t.Errorf("estimate above --max-cost: %v", err)
	}
	t.Setenv("OPENAI_API_KEY", "")
	if err := run(t.Context(), "keyframe", append(args, "--live", "--max-cost", "1")); err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Errorf("--live without OPENAI_API_KEY: %v", err)
	}
}

// claudeServer answers the Messages API with answer and counts the requests that reached it.
func claudeServer(t *testing.T, answer string) *int {
	t.Helper()
	sent := new(int)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*sent++
		json.NewEncoder(w).Encode(map[string]any{"stop_reason": "end_turn", "content": []map[string]any{{"type": "text", "text": answer}},
			"usage": map[string]any{"input_tokens": 1000, "output_tokens": 500}})
	}))
	t.Cleanup(s.Close)
	anthropicURL = s.URL
	t.Cleanup(func() { anthropicURL = "" })
	t.Setenv("ANTHROPIC_API_KEY", "test")
	t.Setenv("PROVIDER_MAX_CALL_USD", "")
	return sent
}

func stdout(t *testing.T, f func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	out := make(chan []byte)
	go func() { b, _ := io.ReadAll(r); out <- b }()
	err = f()
	w.Close()
	return string(<-out), err
}

// Every Claude command sends once, only with --live and a --max-cost that, like PROVIDER_MAX_CALL_USD, covers its
// estimate, and prints model, estimate, the cost Anthropic's usage gives and the result.
func TestClaudeCommands(t *testing.T) {
	img := filepath.Join(t.TempDir(), "still.jpg")
	if err := os.WriteFile(img, []byte("\xff\xd8\xff\xe0 fictitious"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cmd, answer, want string
		args              []string
	}{
		{"plan", `{"shared":[{"role":"demonstration","seconds":5,"dialogue":"Teksturnya ringan"}],"variants":[]}`,
			"Teksturnya ringan", []string{"--message", "Ringan di kulit"}},
		{"auto-qc", `{"identity":{"result":"PASS","reason":"Konsisten"}}`, "identity=PASS Konsisten",
			[]string{"--frames", img, "--portrait", img, "--aspects", "identity"}},
		{"auto-qc", `{"sku_colour_logo":{"result":"PASS","reason":"Sesuai"}}`, "sku_colour_logo=held for a QC Reviewer", // no --product
			[]string{"--frames", img, "--aspects", "sku_colour_logo"}},
		{"traits", `{"description":"A portrait of a 27-year-old woman"}`, "A portrait of a 27-year-old woman", []string{"--image", img}},
		{"voice-prompt", `{"voice_prompt":"A warm young voice"}`, "A warm young voice", []string{"--image", img}},
	} {
		t.Run(c.cmd, func(t *testing.T) {
			sent := claudeServer(t, c.answer)
			try := func(extra ...string) error { return run(t.Context(), c.cmd, append(slices.Clone(c.args), extra...)) }
			if err := try("--live"); err == nil || !strings.Contains(err.Error(), "--max-cost") {
				t.Errorf("--live without --max-cost: %v", err)
			}
			if err := try("--live", "--max-cost", "0.01"); err == nil || !strings.Contains(err.Error(), "nothing was submitted") {
				t.Errorf("estimate above --max-cost: %v", err)
			}
			t.Setenv("PROVIDER_MAX_CALL_USD", "0.01")
			if err := try("--live", "--max-cost", "1"); err == nil || !strings.Contains(err.Error(), "nothing was submitted") {
				t.Errorf("estimate above PROVIDER_MAX_CALL_USD: %v", err)
			}
			t.Setenv("PROVIDER_MAX_CALL_USD", "")
			if *sent != 0 {
				t.Fatalf("%d requests sent by refused runs", *sent)
			}
			out, err := stdout(t, func() error { return try("--live", "--max-cost", "1") })
			if err != nil || *sent != 1 {
				t.Fatalf("live run: %d sent, %v", *sent, err)
			}
			// 1,000 input tokens at US$4 and 500 output tokens at US$20 per million.
			for _, want := range []string{provider.ClaudeModel, "estimate=$0.3", "cost=$0.0140 (provider)", c.want} {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
			// Only plan has a Fake; the others are paid or nothing.
			_, err = stdout(t, func() error { return try() })
			if refused := err != nil && strings.Contains(err.Error(), "--live"); *sent != 1 || refused == (c.cmd == "plan") {
				t.Errorf("without --live: %d sent, %v", *sent, err)
			}
		})
	}
}

func TestErrorsHideKeysAndSignedURLs(t *testing.T) {
	t.Setenv("FAL_KEY", "sample-key")
	got := redact(`Get "https://cdn.test/v.mp4?X-Amz-Signature=abc&x=1": key sample-key refused`)
	if want := `Get "https://cdn.test/v.mp4?<redacted>": key <redacted> refused`; got != want {
		t.Errorf("got %s", got)
	}
}

// A voice job queued under a higher --max-cost is not sent by a rerun with a lower one.
func TestQueuedJobAboveTheCeilingIsRefused(t *testing.T) {
	job := db.RenderJob{Status: "queued", EstimatedCostMicros: 2_000_000, MaxCostMicros: 5_000_000}
	if err := refuseOverCap(job, 1_000_000); err == nil || !strings.Contains(err.Error(), "nothing was submitted") {
		t.Errorf("queued job above the ceiling: %v", err)
	}
}

func TestAutoQCRefusesAMixOfTakeAndFinalAspects(t *testing.T) {
	sent := claudeServer(t, `{}`)
	err := run(t.Context(), "auto-qc", []string{"--aspects", "identity,cta", "--live", "--max-cost", "1"})
	if *sent != 0 || err == nil || !strings.Contains(err.Error(), "--aspects") {
		t.Errorf("%d sent: %v", *sent, err)
	}
}

// An answer that may have been paid is reported with where to check it, and sent once.
func TestUncertainClaudeCallIsNotRetried(t *testing.T) {
	sent := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sent++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(s.Close)
	anthropicURL = s.URL
	t.Cleanup(func() { anthropicURL = "" })
	t.Setenv("ANTHROPIC_API_KEY", "test")
	err := run(t.Context(), "plan", []string{"--message", "Ringan", "--live", "--max-cost", "1"})
	if sent != 1 || err == nil || !strings.Contains(err.Error(), "usage console") || !strings.Contains(err.Error(), "Do not resend") {
		t.Errorf("%d sent: %v", sent, err)
	}
}

// A talking run sends HeyGen what production sends, expressiveness high and the Step 10 motion prompt, and only when the
// estimate is under both ceilings.
func TestTalkingSendsTheProductionSettings(t *testing.T) {
	url := testdb.URL(t, "platform_test_providercheck")
	testdb.Pool(t, "platform_test_providercheck", "take_qc_checks, takes, render_job_attempts, render_jobs")
	t.Setenv("DATABASE_URL", url)
	t.Setenv("MEDIA_DIR", t.TempDir())
	var body map[string]any
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v3/assets":
			io.WriteString(w, `{"data":{"asset_id":"asset-1"}}`)
		case r.Method == http.MethodPost:
			json.NewDecoder(r.Body).Decode(&body)
			io.WriteString(w, `{"data":{"video_id":"video-1"}}`)
		case r.URL.Path == "/v3/videos/video-1":
			io.WriteString(w, `{"data":{"status":"completed","duration":2,"video_url":"`+s.URL+`/clip.mp4?sig=secret"}}`)
		default:
			io.WriteString(w, "clip")
		}
	}))
	t.Cleanup(s.Close)
	heygenURL = s.URL
	t.Cleanup(func() { heygenURL = "" })
	for k, v := range map[string]string{"ELEVENLABS_API_KEY": "test", "HEYGEN_API_KEY": "test", "ELEVENLABS_USD_PER_1K_CHARS": "0.1",
		"HEYGEN_USD_PER_SECOND": "0.1", "PROVIDER_MAX_CALL_USD": ""} {
		t.Setenv(k, v)
	}

	voice, err := stdout(t, func() error {
		return run(t.Context(), "voice", []string{"--op", "voice-1", "--voice-id", "v", "--text", "Halo, lipstik ini ringan dan tahan lama."})
	})
	m := regexp.MustCompile(`take (\d+) audio`).FindStringSubmatch(voice)
	if err != nil || m == nil {
		t.Fatalf("voice: %v\n%s", err, voice)
	}
	if _, err := stdout(t, func() error {
		return run(t.Context(), "qc", []string{"--take", m[1], "--aspect", "pronunciation", "--result", "PASS", "--reviewer", "QC"})
	}); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(t.TempDir(), "character.png")
	if err := os.WriteFile(image, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--audio-take", m[1], "--image", image, "--live"}

	if err := run(t.Context(), "talking", append(args, "--op", "talk-over", "--max-cost", "0.001")); err == nil || !strings.Contains(err.Error(), "nothing was submitted") {
		t.Errorf("above --max-cost: %v", err)
	}
	t.Setenv("PROVIDER_MAX_CALL_USD", "0.001")
	if err := run(t.Context(), "talking", append(args, "--op", "talk-over-call", "--max-cost", "1")); err == nil || !strings.Contains(err.Error(), "nothing was submitted") {
		t.Errorf("above PROVIDER_MAX_CALL_USD: %v", err)
	}
	t.Setenv("PROVIDER_MAX_CALL_USD", "")
	if body != nil {
		t.Fatalf("a refused run sent %v", body)
	}

	out, err := stdout(t, func() error { return run(t.Context(), "talking", append(args, "--op", "talk-1", "--max-cost", "1")) })
	if err != nil {
		t.Fatalf("talking: %v\n%s", err, out)
	}
	if prompt, _ := body["motion_prompt"].(string); body["expressiveness"] != "high" || !strings.Contains(prompt, "Natural handheld smartphone") {
		t.Errorf("sent %v", body)
	}
	for _, want := range []string{"model=avatar_iv", "estimate=$", "actual=$0.2000 (estimate)", "status=succeeded"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "secret") {
		t.Errorf("output shows the signed URL:\n%s", out)
	}
}
