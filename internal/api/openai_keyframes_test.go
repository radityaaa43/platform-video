package api_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
)

func sha256Of(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// The worker makes keyframe stills on the OpenAI adapter against a stand-in for the Images edit endpoint. Each edit sends
// the files of the job's render log, read from Storage, in the order the log lists them; the still it answers with is
// stored at once as the job's keyframe Take, at the actual cost of the usage OpenAI reported.
func TestOpenAIStillsAreStoredAsKeyframeTakesAtTheReportedCost(t *testing.T) {
	var mu sync.Mutex
	var sentRefs, stills []string // per edit: the checksums of its images, joined; the checksum of the still answered
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mr, err := r.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}
		var refs []string
		for p, err := mr.NextPart(); err == nil; p, err = mr.NextPart() {
			if b, _ := io.ReadAll(p); p.FormName() == "image[]" {
				refs = append(refs, sha256Of(b))
			}
		}
		mu.Lock()
		defer mu.Unlock()
		img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		img.Set(0, 0, color.NRGBA{R: uint8(len(stills)), A: 255}) // every still differs
		var still bytes.Buffer
		png.Encode(&still, img)
		sentRefs, stills = append(sentRefs, strings.Join(refs, ",")), append(stills, sha256Of(still.Bytes()))
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}],"usage":{"input_tokens":4200,"input_tokens_details":{"image_tokens":4000,"text_tokens":200},"output_tokens":2000}}`,
			base64.StdEncoding.EncodeToString(still.Bytes()))
	}))
	defer srv.Close()

	var store storage.Storage
	f := newProductionFixture(t, func(*provider.FakeKeyframes) production.KeyframeProvider {
		return &provider.OpenAI{APIKey: "test", BaseURL: srv.URL, HTTP: srv.Client(), Storage: store}
	}, func(c *api.Config) { store = c.Storage })
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v)
	p := f.await(v.ID, 22)

	// 200 text input tokens at US$5, 4,000 image input tokens at US$8 and 2,000 image output tokens at US$30 per million.
	const cost = 93_000
	stillJobs := map[int64]bool{}
	for _, j := range p.Production.RenderJobs {
		if j.Step == "keyframe" {
			stillJobs[j.ID] = true
			if j.Status != "succeeded" || j.ActualMicros == nil || *j.ActualMicros != cost || j.TakeID == nil {
				t.Errorf("keyframe job %+v, want succeeded at %d micros with a Take", j, cost)
			}
		}
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE step = 'keyframe' AND cost_source <> 'provider'`); len(stillJobs) != 10 || n != 0 {
		t.Errorf("%d keyframe jobs, %d without the provider's cost", len(stillJobs), n)
	}
	mu.Lock()
	defer mu.Unlock()
	takes := 0
	for _, tk := range p.Production.Takes {
		if tk.RenderJobID != nil && stillJobs[*tk.RenderJobID] {
			takes++
			if tk.Kind != "image" {
				t.Errorf("keyframe Take %+v is not an image", tk)
			}
		}
	}
	if n := f.e.count(`SELECT count(*) FROM takes t JOIN render_jobs j ON j.id = t.render_job_id WHERE j.step = 'keyframe' AND t.checksum = ANY($1)`, stills); takes != 10 || n != 10 {
		t.Errorf("%d keyframe Takes, %d of them the stills OpenAI answered with", takes, n)
	}

	// Every edit sent the files of a job's render log, in its order; none was sent twice.
	rows, err := f.e.pool.Query(t.Context(), `SELECT input FROM render_jobs WHERE step = 'keyframe'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	unsent := map[string]int{}
	for _, s := range sentRefs {
		unsent[s]++
	}
	for rows.Next() {
		var raw []byte
		var in renderLogJSON
		if err := rows.Scan(&raw); err != nil || json.Unmarshal(raw, &in) != nil {
			t.Fatal(err)
		}
		var refs []string
		for _, r := range in.References {
			refs = append(refs, r.SHA256)
		}
		if key := strings.Join(refs, ","); len(refs) < 3 || unsent[key] == 0 {
			t.Errorf("no edit sent the render log's references %v; sent %q", refs, sentRefs)
		} else {
			unsent[key]--
		}
	}
	if len(sentRefs) != 10 {
		t.Errorf("%d edits for 10 keyframe jobs", len(sentRefs))
	}
}
