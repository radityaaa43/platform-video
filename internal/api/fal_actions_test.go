package api_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// clip720p is what Wan 2.2 delivers at most: a 720x1280 MP4.
func clip720p(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wan.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=720x1280:rate=16:duration=2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", path).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, out)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The worker runs image-to-video on the fal.ai adapter against a stand-in for the fal queue API. One submit times out
// after fal received it: that job waits in needs_reconciliation and is never sent again until an operator attaches the
// request fal holds (provider-check resolve), and polling resumes from there. fal reports no cost, so each job keeps its
// estimate as its actual cost. Every clip arrives at 720p and assembly scales it into the 1080x1920 master.
func TestFalClipsAt720pAssembleInto1080x1920AndAnUncertainSubmitIsReconciledNotResent(t *testing.T) {
	clip := clip720p(t)
	var mu sync.Mutex
	submits := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case r.Method == http.MethodPost:
			if path != "/fal-ai/wan/v2.2-a14b/image-to-video" || r.Header.Get("X-Fal-Store-IO") != "0" {
				t.Errorf("submit %s, X-Fal-Store-IO %q", path, r.Header.Get("X-Fal-Store-IO"))
			}
			mu.Lock()
			submits++
			n := submits
			mu.Unlock()
			if n == 1 {
				time.Sleep(500 * time.Millisecond) // fal queued it, but the answer comes after the worker stopped waiting
			}
			fmt.Fprintf(w, `{"request_id":"req-%d"}`, n)
		case strings.HasSuffix(path, "/status"):
			w.Write([]byte(`{"status":"COMPLETED"}`))
		case strings.HasPrefix(path, "/fal-ai/wan/requests/"):
			fmt.Fprintf(w, `{"video":{"url":"%s/files/%s.mp4"}}`, srv.URL, strings.TrimPrefix(path, "/fal-ai/wan/requests/"))
		case strings.HasPrefix(path, "/files/"):
			tag := []byte(path) // a "free" box after the clip makes each Take's bytes differ
			w.Write(append(append(append([]byte{}, clip...), append(binary.BigEndian.AppendUint32(nil, uint32(8+len(tag))), "free"...)...), tag...))
		default:
			t.Errorf("unexpected %s %s", r.Method, path)
		}
	}))
	defer srv.Close()
	fal := &provider.Fal{APIKey: "test", BaseURL: srv.URL, HTTP: &http.Client{Timeout: 250 * time.Millisecond}, MicrosPerSecond: 80_000,
		Presign: func(_ context.Context, key string, _ time.Duration) (string, error) {
			return "https://storage.test/" + key + "?sig=x", nil
		}}

	var store storage.Storage
	pf := newIdleProductionFixture(t, nil, func(c *api.Config) { store = c.Storage })
	svc := &production.Service{Pool: pf.e.pool, Storage: store}
	var err error
	if pf.runner, err = production.NewRunner(svc, pf.kf, fal, pf.voice, pf.talking, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	pf.work()

	// The operator: once a job awaits reconciliation, leave the worker to look at it for a while, then attach the request
	// fal shows in its dashboard.
	attached := make(chan struct{})
	go func() {
		defer close(attached)
		var id int64
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if pf.e.pool.QueryRow(context.Background(), `SELECT id FROM render_jobs WHERE status = 'needs_reconciliation'`).Scan(&id) == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Error("no Render Job awaits reconciliation")
				return
			}
		}
		time.Sleep(300 * time.Millisecond)
		if _, err := svc.AttachExternalID(context.Background(), id, "req-1"); err != nil {
			t.Error(err)
		}
	}()
	f := qcFixtureOf(t, pf)
	<-attached

	mu.Lock()
	sent := submits
	mu.Unlock()
	if jobs := f.e.count(`SELECT count(*) FROM render_jobs WHERE step = 'image_to_video'`); jobs == 0 || sent != jobs {
		t.Errorf("%d submits for %d image_to_video jobs: the uncertain one was sent again", sent, jobs)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE step = 'image_to_video' AND (status <> 'succeeded' OR cost_source <> 'estimate'
		OR actual_cost_micros IS DISTINCT FROM estimated_cost_micros)`); n != 0 {
		t.Errorf("%d image_to_video jobs did not succeed at their estimate", n)
	}

	v := f.vs[0]
	takes := f.takesOf(v)
	for i, ids := range takes {
		for _, id := range ids {
			f.pass(id)
		}
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}
	vv := f.waitForVideoVersions(v.ID, 1)[0]
	st, data := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/download", f.brandID, vv.ID))
	if st != http.StatusOK {
		t.Fatalf("download: status %d", st)
	}
	if _, w, h, _ := probeFile(t, data).Stream("video"); w != 1080 || h != 1920 {
		t.Errorf("Video Version is %dx%d, want 1080x1920", w, h)
	}
}

// A Motion Transfer Shot sends its passed keyframe and its licensed motion clip (the video among its source assets) to
// Wan 2.2 Animate move, each as a URL presigned from Storage for at most 15 minutes.
func TestMotionTransferSendsTheKeyframeAndTheMotionClipAsPresignedURLs(t *testing.T) {
	var mu sync.Mutex
	var moves []map[string]any
	var presigned []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Write([]byte(`{"status":"IN_QUEUE"}`)) // the clip never needs to finish here
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		if r.URL.Path == "/fal-ai/wan/v2.2-14b/animate/move" {
			moves = append(moves, body)
		}
		mu.Unlock()
		w.Write([]byte(`{"request_id":"req-1"}`))
	}))
	defer srv.Close()
	fal := &provider.Fal{APIKey: "test", BaseURL: srv.URL, HTTP: srv.Client(), MicrosPerSecond: 80_000,
		Presign: func(_ context.Context, key string, ttl time.Duration) (string, error) {
			if ttl > 15*time.Minute {
				t.Errorf("presigned %s for %s", key, ttl)
			}
			mu.Lock()
			defer mu.Unlock()
			presigned = append(presigned, key)
			return "https://storage.test/" + key + "?sig=x", nil
		}}
	var store storage.Storage
	f := newIdleProductionFixture(t, nil, func(c *api.Config) { store = c.Storage })
	var err error
	if f.runner, err = production.NewRunner(&production.Service{Pool: f.e.pool, Storage: store}, f.kf, fal, f.voice, f.talking, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	f.work()

	// An older clip that is being purged stays among the source assets and must not be the one sent.
	old := video(t, "old", "testsrc=size=320x256:rate=10:duration=3", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart")
	for i, data := range [][]byte{old, goodVideo(t)} {
		if _, st := f.other.importRef(f.brandID, f.skuID, []string{"lama.mp4", "gerakan.mp4"}[i], data); st != http.StatusCreated {
			t.Fatalf("import motion clip: status %d, %s", st, f.other.body)
		}
	}
	var oldID int64
	if err := f.e.pool.QueryRow(context.Background(), `UPDATE reference_files SET purge_state = 'purge_pending' WHERE original_filename = 'lama.mp4' RETURNING id`).Scan(&oldID); err != nil {
		t.Fatal(err)
	}
	var clipID int64
	var clipKey string
	if err := f.e.pool.QueryRow(context.Background(), `SELECT id, object_key FROM reference_files WHERE original_filename = 'gerakan.mp4'`).Scan(&clipID, &clipKey); err != nil {
		t.Fatal(err)
	}
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	for _, s := range v.Shots {
		if s.Role == "demonstration" {
			body := shotBody(f.skuID, imageAsset(v))
			body["durationSeconds"], body["audioMode"], body["productionRoute"], body["sourceAssetIds"] = 6, "voice_over", "motion_transfer", []int64{oldID, clipID}
			if _, st := f.other.editShot(f.brandID, v.ID, s.ID, body); st != http.StatusOK {
				t.Fatalf("edit: status %d, %s", st, f.other.body)
			}
		}
	}
	f.lock(v)
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		f.passKeyframes()
		mu.Lock()
		n := len(moves)
		mu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no Motion Transfer reached fal")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(moves) != 1 || moves[0]["video_url"] != "https://storage.test/"+clipKey+"?sig=x" ||
		!strings.HasPrefix(fmt.Sprint(moves[0]["image_url"]), "https://storage.test/brands/") || moves[0]["resolution"] != "720p" {
		t.Errorf("animate/move bodies %v (presigned %v)", moves, presigned)
	}
}
