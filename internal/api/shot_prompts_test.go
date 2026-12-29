package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// Ticket #188: Shot Render Jobs are filled from the Step 08 and Step 09 Prompt Templates, a Shot has a Product State
// that is part of its creative specification, and every job input is the SOP's render log.

func TestProductStateIsSetOnAShotAndChangingItOnAUsedShotForksIt(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))
	first, second := vs[0], vs[1]
	shared := first.Shots[1] // the product reveal both Variants list
	asset := first.Options.SKUs[0].Assets[0].ID
	body := shotBody(f.skuID, asset)
	body["durationSeconds"], body["action"], body["dialogue"] = 6, "Aksi product_reveal", "Dialog product_reveal"

	body["productState"] = "broken"
	if _, st := f.other.editShot(f.brandID, first.ID, shared.ID, body); st != http.StatusBadRequest || !strings.Contains(f.other.body, `"productState"`) {
		t.Fatalf("unknown Product State: status %d, %s", st, f.other.body)
	}
	body["productState"] = "open"
	if got, st := f.other.editShot(f.brandID, first.ID, shared.ID, body); st != http.StatusOK || got.ID != shared.ID || got.ProductState == nil || *got.ProductState != "open" {
		t.Fatalf("set on a draft: status %d, %+v", st, got)
	}
	if _, st := f.other.lockStoryboard(f.brandID, first.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d, %s", st, f.other.body)
	}

	// The same Product State is no change; another one forks the used Shot, and the locked version keeps the original.
	if got, st := f.other.editShot(f.brandID, second.ID, shared.ID, body); st != http.StatusOK || got.ID != shared.ID {
		t.Fatalf("unchanged edit: status %d, %+v", st, got)
	}
	body["productState"] = "in_use"
	fork, st := f.other.editShot(f.brandID, second.ID, shared.ID, body)
	if st != http.StatusCreated || fork.ID == shared.ID || fork.ParentShotID == nil || *fork.ParentShotID != shared.ID || fork.ProductState == nil || *fork.ProductState != "in_use" {
		t.Fatalf("fork: status %d, %+v", st, fork)
	}
	if locked, _ := f.other.storyboard(f.brandID, first.ID); locked.Shots[1].ID != shared.ID || locked.Shots[1].ProductState == nil || *locked.Shots[1].ProductState != "open" {
		t.Errorf("the locked version changed: %+v", locked.Shots[1])
	}
	// No Product State is a choice too: clearing it edits the draft's own fork in place.
	body["productState"] = nil
	if got, st := f.other.editShot(f.brandID, second.ID, fork.ID, body); st != http.StatusOK || got.ID != fork.ID || got.ProductState != nil {
		t.Errorf("clear: status %d, %+v", st, got)
	}
}

// recordingKeyframes is the fake still Provider that keeps what each submit sent.
type recordingKeyframes struct {
	*provider.FakeKeyframes
	mu   sync.Mutex
	sent map[int64][]string // Shot ID -> prompts
}

func (r *recordingKeyframes) SubmitKeyframe(ctx context.Context, k provider.Keyframe) (string, error) {
	var shot int64
	if _, err := fmt.Sscanf(k.IdempotencyKey, "shot-%d-", &shot); err != nil {
		return "", err
	}
	r.mu.Lock()
	r.sent[shot] = append(r.sent[shot], k.Prompt)
	r.mu.Unlock()
	return r.FakeKeyframes.SubmitKeyframe(ctx, k)
}

func (r *recordingKeyframes) prompts(shotID int64) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sent[shotID]
}

type renderLogJSON struct {
	Prompt          string `json:"prompt"`
	TemplateID      string `json:"template_id"`
	TemplateVersion int    `json:"template_version"`
	Model           string `json:"model"`
	Settings        string `json:"settings"`
	References      []struct {
		Kind   string `json:"kind"`
		ID     int64  `json:"id"`
		SHA256 string `json:"sha256"`
	} `json:"references"`
}

// jobInput reads the input of the Shot's first Render Job of step.
func (f *productionFixture) jobInput(shotID int64, step string) renderLogJSON {
	f.e.t.Helper()
	var raw []byte
	if err := f.e.pool.QueryRow(f.e.t.Context(), `SELECT input FROM render_jobs WHERE shot_id = $1 AND step = $2 ORDER BY id LIMIT 1`, shotID, step).Scan(&raw); err != nil {
		f.e.t.Fatalf("%s job of Shot %d: %v", step, shotID, err)
	}
	var out renderLogJSON
	if err := json.Unmarshal(raw, &out); err != nil {
		f.e.t.Fatal(err)
	}
	return out
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// referenceKinds lists the kinds of the logged references, and fails on one without its file ID or checksum.
func referenceKinds(t *testing.T, l renderLogJSON) []string {
	t.Helper()
	var kinds []string
	for _, r := range l.References {
		if r.ID <= 0 || !sha256Hex.MatchString(r.SHA256) {
			t.Errorf("reference %+v has no file ID or checksum", r)
		}
		kinds = append(kinds, r.Kind)
	}
	return kinds
}

func TestShotRenderJobsAreFilledFromThePromptTemplatesAndLogTheRender(t *testing.T) {
	var rec *recordingKeyframes
	f := newProductionFixture(t, func(kf *provider.FakeKeyframes) production.KeyframeProvider {
		rec = &recordingKeyframes{FakeKeyframes: kf, sent: map[int64][]string{}}
		return rec
	})
	f.e.exec(`UPDATE character_versions SET subject = 'man', pronouns = 'he_him' WHERE id = $1`, f.version)
	// A second angle beside the master and the first one, so the keyframe sends three identity images (#231).
	f.e.exec(`INSERT INTO character_images (brand_id, character_version_id, kind, object_key, original_filename, content_type, size_bytes, sha256, width, height, created_by)
		SELECT brand_id, character_version_id, 'angle', object_key, 'side.png', content_type, size_bytes, sha256, width, height, created_by
		FROM character_images WHERE character_version_id = $1 AND kind = 'angle' LIMIT 1`, f.version)
	ad := f.ad(f.other, "Pesan", 1)
	v := f.shotsForProduction(ad, nil)[0]
	asset := v.Options.SKUs[0].Assets[0].ID
	scene := v.Options.Scenes[0].Versions[0].VersionID

	if _, st := f.other.importRef(f.brandID, f.skuID, "gerakan.mp4", goodVideo(t)); st != http.StatusCreated {
		t.Fatalf("video reference: status %d, %s", st, f.other.body)
	}
	var clip int64
	if err := f.e.pool.QueryRow(context.Background(), `SELECT id FROM reference_files WHERE kind = 'video'`).Scan(&clip); err != nil {
		t.Fatal(err)
	}

	// The product reveal has a Scene and an open product; the demonstration moves as its licensed source asset does.
	reveal, demo, detail := v.Shots[1], v.Shots[2], v.Shots[3]
	body := shotBody(f.skuID, asset)
	body["durationSeconds"], body["audioMode"], body["dialogue"] = 6, "voice_over", "Dialog product_reveal"
	body["action"], body["sceneVersionId"], body["productState"] = "holds the serum bottle up to the camera", scene, "open"
	body["productionRoute"] = "hybrid" // the hand on the product would suggest Real Footage
	if _, st := f.other.editShot(f.brandID, v.ID, reveal.ID, body); st != http.StatusOK {
		t.Fatalf("edit reveal: status %d, %s", st, f.other.body)
	}
	body = shotBody(f.skuID, asset)
	body["durationSeconds"], body["audioMode"], body["dialogue"], body["framing"] = 6, "voice_over", "Dialog demonstration", "close_up"
	body["action"], body["productionRoute"], body["sourceAssetIds"] = "presses the pump twice", "motion_transfer", []int64{clip}
	if _, st := f.other.editShot(f.brandID, v.ID, demo.ID, body); st != http.StatusOK {
		t.Fatalf("edit demonstration: status %d, %s", st, f.other.body)
	}
	f.lock(v)
	f.await(v.ID, 22)

	// Step 08: the he/him Character is "the man"; the master and two angles are images 1-3, as the render log lists them,
	// so the Scene and the SKU reference are images 4 and 5.
	want := "Images 1–3 are the identity references, image 4 is the room and lighting reference, image 5 is the exact Seed product reference. " +
		"Preserve the same fictional adult character, natural unretouched skin, hairstyle and wardrobe. " +
		"Create a vertical smartphone medium frame: the man holds the serum bottle up to the camera, natural wrist angle, realistic fingers, correct product scale and orientation. " +
		"Preserve the exact packaging, open and visible logo. Soft window light, eye-level camera, no beauty filter. Do not invent text or alter the product colour."
	if got := rec.prompts(reveal.ID); len(got) != 2 || got[0] != want || got[1] != want {
		t.Errorf("stills of the product reveal sent %q, want twice %q", got, want)
	}
	kf := f.jobInput(reveal.ID, "keyframe")
	if kf.TemplateID != "step08.composition" || kf.TemplateVersion != 2 || kf.Prompt != want || kf.Model != "gpt-image-2.6-sunburst" || kf.Settings == "" {
		t.Errorf("keyframe render log: %+v", kf)
	}
	if got := referenceKinds(t, kf); strings.Join(got, ",") != "character_image,character_image,character_image,scene_version,sku_asset" {
		t.Errorf("keyframe references: %v", got)
	}

	// Without a Scene its sentence is dropped and the SKU reference becomes image 4; no Product State names none.
	plain := f.jobInput(detail.ID, "keyframe")
	if !strings.HasPrefix(plain.Prompt, "Images 1–3 are the identity references, image 4 is the exact Seed product reference. ") ||
		!strings.Contains(plain.Prompt, "the man Aksi result_detail,") || !strings.Contains(plain.Prompt, "Preserve the exact packaging and visible logo.") {
		t.Errorf("keyframe without a Scene: %q", plain.Prompt)
	}
	if got := referenceKinds(t, plain); strings.Join(got, ",") != "character_image,character_image,character_image,sku_asset" {
		t.Errorf("references without a Scene: %v", got)
	}

	// Step 09: image-to-video says "his" face; Motion Transfer has its own template and logs its source asset.
	i2v := f.jobInput(reveal.ID, "image_to_video")
	if i2v.TemplateID != "step09.i2v" || i2v.TemplateVersion != 1 || i2v.Model == "" || i2v.Settings == "" ||
		i2v.Prompt != "A single continuous smartphone shot. The man holds the serum bottle up to the camera, then holds still. Preserve his face, natural skin, fingers and the exact product geometry. No sudden movement, no camera zoom, no object morphing. Keep natural lighting and realistic grip." {
		t.Errorf("image-to-video render log: %+v", i2v)
	}
	if got := referenceKinds(t, i2v); strings.Join(got, ",") != "keyframe_take" {
		t.Errorf("image-to-video references: %v", got)
	}
	mt := f.jobInput(demo.ID, "motion_transfer")
	if mt.TemplateID != "step09.motion" || mt.TemplateVersion != 1 || mt.Model == "" ||
		mt.Prompt != "A single fixed smartphone close-up. The adult model presses the pump twice. Preserve the product geometry, product colour, hand anatomy, facial identity, and natural lighting. No camera zoom or object morphing." {
		t.Errorf("Motion Transfer render log: %+v", mt)
	}
	if got := referenceKinds(t, mt); strings.Join(got, ",") != "keyframe_take,source_asset" {
		t.Errorf("Motion Transfer references: %v", got)
	}
}
