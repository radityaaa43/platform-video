package provider

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/storage"
)

// Reference images as their first bytes make them: a PNG, a JPEG and a PNG.
var (
	refPortrait = []byte("\x89PNG\r\n\x1a\nportrait")
	refScene    = []byte("\xff\xd8\xff\xe0scene")
	refSKU      = []byte("\x89PNG\r\n\x1a\nsku")
)

// referenceStore holds the three references under Storage keys, as the worker's Storage does.
func referenceStore(t *testing.T) (storage.Storage, []string) {
	t.Helper()
	store, err := storage.NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	keys := []string{"brands/1/characters/portrait.png", "brands/1/scenes/room.jpg", "brands/1/references/sku.png"}
	for i, b := range [][]byte{refPortrait, refScene, refSKU} {
		if _, err := store.Put(t.Context(), keys[i], bytes.NewReader(b)); err != nil {
			t.Fatal(err)
		}
	}
	return store, keys
}

// An edit sends the pinned dated snapshot, 9:16 at 2K, quality medium, the prompt and every reference image as an
// image[] part in Prompt Template order with its own content type, and no input_fidelity (GPT Image 2 and later refuse a
// change to it). The cost is the usage OpenAI reports at the gpt-image-2.6 list prices.
func TestKeyframeEditSendsThePinnedModelSizeQualityAndReferencesInOrderAndPricesTheReportedUsage(t *testing.T) {
	still := []byte("\x89PNG\r\n\x1a\nstill")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/images/edits" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("%s %s, Authorization %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		mr, err := r.MultipartReader()
		if err != nil {
			t.Fatal(err)
		}
		fields := map[string]string{}
		var images [][]byte
		var types []string
		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(p)
			if p.FormName() == "image[]" {
				images, types = append(images, b), append(types, p.Header.Get("Content-Type"))
				continue
			}
			fields[p.FormName()] = string(b)
		}
		want := map[string]string{"model": "gpt-image-2.6-sunburst", "size": "1152x2048", "quality": "medium", "prompt": "Image 1 is the identity reference."}
		for k, v := range want {
			if fields[k] != v {
				t.Errorf("%s = %q, want %q", k, fields[k], v)
			}
		}
		if _, ok := fields["input_fidelity"]; ok {
			t.Error("input_fidelity was sent")
		}
		if len(images) != 3 || !bytes.Equal(images[0], refPortrait) || !bytes.Equal(images[1], refScene) || !bytes.Equal(images[2], refSKU) {
			t.Errorf("images %q, want portrait, scene, SKU", images)
		}
		if strings.Join(types, ",") != "image/png,image/jpeg,image/png" {
			t.Errorf("image content types %v", types)
		}
		w.Header().Set("x-request-id", "req_1")
		w.Write([]byte(`{"created":1,"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(still) + `"}],` +
			`"usage":{"input_tokens":4200,"input_tokens_details":{"image_tokens":4000,"text_tokens":200},"output_tokens":2000,"total_tokens":6200}}`))
	}))
	defer srv.Close()
	store, keys := referenceStore(t)
	o := &OpenAI{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client(), Storage: store}

	got, err := o.MakeKeyframe(t.Context(), Keyframe{Prompt: "Image 1 is the identity reference.", References: keys, IdempotencyKey: "shot-1-keyframe-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.PNG, still) {
		t.Errorf("still %q", got.PNG)
	}
	// 200 text input tokens at US$5, 4,000 image input tokens at US$8 and 2,000 image output tokens at US$30 per million.
	if got.CostMicros != 1_000+32_000+60_000 {
		t.Errorf("cost %d micros, want 93000", got.CostMicros)
	}
}

// No idempotency key exists, so a send that may have reached OpenAI is ambiguous: a timeout after sending, or a 5xx.
// A 4xx, and a Shot whose references an edit cannot take, are refusals; the latter sends nothing.
func TestKeyframeOutcomesATimeoutAfterSendingIsAmbiguous(t *testing.T) {
	var sent, status atomic.Int32
	status.Store(http.StatusOK)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		if status.Load() == http.StatusOK {
			time.Sleep(300 * time.Millisecond) // OpenAI is generating, but the answer comes after the client stopped waiting
		}
		w.WriteHeader(int(status.Load()))
		w.Write([]byte(`{"error":{"message":"x"}}`))
	}))
	defer srv.Close()
	store, keys := referenceStore(t)
	o := &OpenAI{APIKey: "k", BaseURL: srv.URL, HTTP: &http.Client{Timeout: 100 * time.Millisecond}, Storage: store}
	k := Keyframe{Prompt: "p", References: keys}

	if _, err := o.MakeKeyframe(t.Context(), k); !errors.Is(err, ErrAmbiguous) {
		t.Errorf("timeout after sending: %v, want ErrAmbiguous", err)
	}
	o.HTTP = srv.Client()
	for st, want := range map[int]error{http.StatusInternalServerError: ErrAmbiguous, http.StatusBadRequest: ErrRejected} {
		status.Store(int32(st))
		if _, err := o.MakeKeyframe(t.Context(), k); !errors.Is(err, want) {
			t.Errorf("HTTP %d: %v, want %v", st, err, want)
		}
	}
	before := sent.Load()
	for _, refs := range [][]string{nil, make([]string, 17), {"brands/1/missing.png"}} {
		if _, err := o.MakeKeyframe(t.Context(), Keyframe{Prompt: "p", References: refs}); !errors.Is(err, ErrRejected) {
			t.Errorf("%d references: %v, want ErrRejected", len(refs), err)
		}
	}
	if n := sent.Load() - before; n != 0 {
		t.Errorf("%d requests sent for references an edit cannot take", n)
	}
	if _, _, err := o.Find(t.Context(), "shot-1-keyframe-1"); !errors.Is(err, ErrNoLookup) {
		t.Errorf("Find: %v, want ErrNoLookup", err)
	}
}

func TestAnAngleStillIsEditedAtThePortraitSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/edits" || r.FormValue("size") != "1536x2048" {
			t.Errorf("%s size %q", r.URL.Path, r.FormValue("size"))
		}
		w.Write([]byte(`{"data":[{"b64_json":"c3RpbGw="}]}`))
	}))
	defer srv.Close()
	store, keys := referenceStore(t)
	o := &OpenAI{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client(), Storage: store}
	if _, err := o.MakeKeyframe(t.Context(), Keyframe{Prompt: "p", Size: PortraitStillSize, References: keys[:1]}); err != nil {
		t.Fatal(err)
	}
}

// A master portrait from a description has no reference image: it goes to the generation endpoint with the same model
// pin and quality, at its 3:4 size, and its estimate counts no image input and the larger output.
func TestAStillWithoutReferencesIsGeneratedAtThePortraitSize(t *testing.T) {
	still := []byte("\x89PNG\r\n\x1a\nstill")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/images/generations" || r.Header.Get("Authorization") != "Bearer k" ||
			r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s %s %v", r.Method, r.URL.Path, r.Header)
		}
		var got map[string]any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"model": "gpt-image-2.6-sunburst", "size": "1536x2048", "quality": "medium", "prompt": "p"}
		if !maps.Equal(got, want) {
			t.Errorf("body %v, want %v", got, want)
		}
		w.Write([]byte(`{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(still) + `"}],` +
			`"usage":{"input_tokens":200,"input_tokens_details":{"text_tokens":200},"output_tokens":2800}}`))
	}))
	defer srv.Close()
	o := &OpenAI{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client()}
	k := Keyframe{Prompt: "p", Size: PortraitStillSize, TextToImage: true}

	// 1 prompt byte at US$5 and 2,800 image output tokens at US$30 per million.
	if est := o.EstimateKeyframeMicros(k); est != 5+84_000 {
		t.Errorf("estimate %d micros, want 84005", est)
	}
	got, err := o.MakeKeyframe(t.Context(), k)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.PNG, still) || got.CostMicros != 1_000+84_000 {
		t.Errorf("still %q, cost %d micros, want 85000", got.PNG, got.CostMicros)
	}
}
