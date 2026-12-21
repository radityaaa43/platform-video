package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// presigner stands in for object storage: it hands out a URL per key and records the lifetime asked for.
type presigner struct {
	mu   sync.Mutex
	ttls []time.Duration
}

func (p *presigner) presign(_ context.Context, key string, ttl time.Duration) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ttls = append(p.ttls, ttl)
	return "https://storage.test/" + key + "?sig=secret", nil
}

// falServer is the fal.ai queue API as its documentation describes it: submit returns a request_id; status and result
// live under the app (fal-ai/wan), not the full endpoint ID.
type falServer struct {
	t      *testing.T
	mu     sync.Mutex
	bodies map[string]map[string]any // endpoint path -> last JSON body
	status map[string]string         // request id -> status body
	srv    *httptest.Server
}

func newFalServer(t *testing.T) *falServer {
	f := &falServer{t: t, bodies: map[string]map[string]any{}, status: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdn := strings.HasPrefix(r.URL.Path, "/files/") // the output's CDN host gets no key
		if cdn == (r.Header.Get("Authorization") == "Key k") || !cdn && r.Header.Get("X-Fal-Store-IO") != "0" {
			t.Errorf("%s %s: Authorization %q, X-Fal-Store-IO %q", r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("X-Fal-Store-IO"))
		}
		switch {
		case r.Method == http.MethodPost:
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.bodies[r.URL.Path] = body
			f.mu.Unlock()
			w.Write([]byte(`{"request_id":"req-1","status_url":"x","response_url":"x","cancel_url":"x"}`))
		case strings.HasSuffix(r.URL.Path, "/status"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/fal-ai/wan/requests/"), "/status")
			w.Write([]byte(f.status[id]))
		case r.URL.Path == "/fal-ai/wan/requests/req-done":
			w.Write([]byte(`{"video":{"url":"` + f.srv.URL + `/files/out.mp4","content_type":"video/mp4"}}`))
		case r.URL.Path == "/files/out.mp4":
			w.Write([]byte("mp4 bytes"))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *falServer) fal(p *presigner) *Fal {
	return &Fal{APIKey: "k", BaseURL: f.srv.URL, HTTP: f.srv.Client(), MicrosPerSecond: 80_000, Presign: p.presign}
}

// Image-to-video goes to the Wan 2.2 A14B endpoint with the keyframe as a presigned URL, the prompt, 720p 9:16 and the
// Shot's length in frames at 16 fps; Motion Transfer goes to Animate move (or replace) with the keyframe and the motion
// clip. Every request opts out of fal storage, and no URL handed out lives longer than 15 minutes.
func TestFalSubmitsEachRouteToItsWanEndpointWithPresignedInputs(t *testing.T) {
	srv, p := newFalServer(t), &presigner{}
	f := srv.fal(p)
	ctx := context.Background()
	id, err := f.SubmitAction(ctx, ActionVideo{Route: "image_to_video", Prompt: "holds the lipstick", KeyframeURI: "brands/1/takes/still.png",
		DurationSeconds: 6, IdempotencyKey: "op-1"})
	if err != nil || id != "req-1" {
		t.Fatalf("image_to_video: %q %v", id, err)
	}
	i2v := srv.bodies["/fal-ai/wan/v2.2-a14b/image-to-video"]
	if i2v["image_url"] != "https://storage.test/brands/1/takes/still.png?sig=secret" || i2v["prompt"] != "holds the lipstick" ||
		i2v["resolution"] != "720p" || i2v["aspect_ratio"] != "9:16" || i2v["num_frames"] != float64(97) {
		t.Errorf("image_to_video body %v", i2v)
	}

	motion := ActionVideo{Route: "motion_transfer", Prompt: "ignored", KeyframeURI: "brands/1/takes/still.png", MotionURI: "brands/1/references/move.mp4",
		DurationSeconds: 5, IdempotencyKey: "op-2"}
	if _, err := f.SubmitAction(ctx, motion); err != nil {
		t.Fatal(err)
	}
	move := srv.bodies["/fal-ai/wan/v2.2-14b/animate/move"]
	if move["image_url"] != "https://storage.test/brands/1/takes/still.png?sig=secret" || move["video_url"] != "https://storage.test/brands/1/references/move.mp4?sig=secret" ||
		move["resolution"] != "720p" || move["prompt"] != nil {
		t.Errorf("motion_transfer body %v", move)
	}
	f.Replace = true
	if _, err := f.SubmitAction(ctx, motion); err != nil {
		t.Fatal(err)
	}
	if srv.bodies["/fal-ai/wan/v2.2-14b/animate/replace"] == nil {
		t.Error("replace was not sent to animate/replace")
	}
	if len(p.ttls) != 5 {
		t.Errorf("%d URLs presigned, want 5", len(p.ttls))
	}
	for _, ttl := range p.ttls {
		if ttl <= 0 || ttl > 15*time.Minute {
			t.Errorf("presigned for %s, want at most 15 minutes", ttl)
		}
	}
}

// fal reports no cost, so the estimate is the bill: video seconds counted at 16 frames per second, at 720p's rate.
func TestFalEstimatesBilledVideoSeconds(t *testing.T) {
	f := &Fal{MicrosPerSecond: 80_000}
	if got := f.EstimateActionMicros(ActionVideo{Route: "image_to_video", DurationSeconds: 5}); got != 405_000 { // 81 frames
		t.Errorf("5 s image_to_video: %d", got)
	}
	if got := f.EstimateActionMicros(ActionVideo{Route: "image_to_video", DurationSeconds: 30}); got != 805_000 { // capped at 161 frames
		t.Errorf("30 s image_to_video: %d", got)
	}
	if got := f.EstimateActionMicros(ActionVideo{Route: "motion_transfer", DurationSeconds: 4}); got != 600_000 { // 120 frames at 30 fps
		t.Errorf("4 s motion_transfer: %d", got)
	}
	if got := f.EstimateActionMicros(ActionVideo{Route: "motion_transfer", DurationSeconds: 4, MotionDurationMs: 10_000}); got != 1_500_000 { // the 10 s clip: 300 frames
		t.Errorf("4 s motion_transfer from a 10 s clip: %d", got)
	}
}

func TestFalStatusPollsThenDownloadsTheResult(t *testing.T) {
	srv, p := newFalServer(t), &presigner{}
	srv.status["req-queued"] = `{"status":"IN_QUEUE","queue_position":2}`
	srv.status["req-running"] = `{"status":"IN_PROGRESS"}`
	srv.status["req-done"] = `{"status":"COMPLETED"}`
	srv.status["req-failed"] = `{"status":"COMPLETED","error":"Internal error","error_type":"runner_error"}`
	f, ctx := srv.fal(p), context.Background()
	if st, err := f.Status(ctx, "req-queued"); err != nil || st.State != VideoPending {
		t.Errorf("queued %+v %v", st, err)
	}
	if st, err := f.Status(ctx, "req-running"); err != nil || st.State != VideoProcessing {
		t.Errorf("running %+v %v", st, err)
	}
	if st, err := f.Status(ctx, "req-failed"); err != nil || st.State != VideoFailed || st.FailureCode != "runner_error" || st.FailureMessage != "Internal error" {
		t.Errorf("failed %+v %v", st, err)
	}
	st, err := f.Status(ctx, "req-done")
	if err != nil || st.State != VideoCompleted || st.VideoURL != srv.srv.URL+"/files/out.mp4" || st.CostSource != "" {
		t.Fatalf("done %+v %v: the cost is left to the job's estimate", st, err)
	}
	if b, err := f.Download(ctx, st.VideoURL); err != nil || string(b) != "mp4 bytes" {
		t.Fatalf("download %q %v", b, err)
	}
}

// A submit that times out after it was sent may have queued paid work: it is ambiguous, and fal has no lookup by key, so
// Find never says "not received" (which would submit again); an operator reconciles it from the fal dashboard.
func TestFalTimeoutAfterSendingIsAmbiguousAndNeverResubmitted(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		w.Write([]byte(`{"request_id":"req-late"}`))
	}))
	defer srv.Close()
	defer close(release)
	f := &Fal{APIKey: "k", BaseURL: srv.URL, HTTP: &http.Client{Timeout: 50 * time.Millisecond}, Presign: (&presigner{}).presign}
	_, err := f.SubmitAction(context.Background(), ActionVideo{Route: "image_to_video", KeyframeURI: "brands/1/takes/still.png", DurationSeconds: 5, IdempotencyKey: "op-1"})
	if !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("want ErrAmbiguous, got %v", err)
	}
	if _, found, err := f.Find(context.Background(), "op-1"); found || !errors.Is(err, ErrNoLookup) {
		t.Fatalf("Find: found %v, err %v; want ErrNoLookup", found, err)
	}
}

// A refusal is definitive and costs nothing; its reason is stored on the Render Job, so a presigned URL fal echoes back
// is cut out of it. Without a presigner, or a motion clip for Motion Transfer, nothing is sent.
func TestFalRefusalsKeepNoPresignedURL(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(w).Encode(map[string]any{"detail": []map[string]any{{"msg": "image too small", "input": body["image_url"]}}})
	}))
	defer srv.Close()
	f := &Fal{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client(), Presign: (&presigner{}).presign}
	_, err := f.SubmitAction(context.Background(), ActionVideo{Route: "image_to_video", KeyframeURI: "brands/1/takes/still.png", DurationSeconds: 5})
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "image too small") || strings.Contains(err.Error(), "sig=secret") {
		t.Fatalf("422: %v", err)
	}
	if _, err := f.SubmitAction(context.Background(), ActionVideo{Route: "motion_transfer", KeyframeURI: "brands/1/takes/still.png", DurationSeconds: 5}); !errors.Is(err, ErrRejected) {
		t.Errorf("motion_transfer without a motion clip: %v", err)
	}
	f.Presign = nil
	if _, err := f.SubmitAction(context.Background(), ActionVideo{Route: "image_to_video", KeyframeURI: "brands/1/takes/still.png", DurationSeconds: 5}); !errors.Is(err, ErrRejected) {
		t.Errorf("without a presigner: %v", err)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("%d requests reached fal, want only the first", n)
	}
}
