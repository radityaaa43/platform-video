package api_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
)

type characterStudyJSON struct {
	ID              int64  `json:"id"`
	Source          string `json:"source"`
	Status          string `json:"status"`
	FailureReason   string `json:"failureReason"`
	TemplateID      string `json:"templateId"`
	TemplateVersion int    `json:"templateVersion"`
	Model           string `json:"model"`
	Settings        string `json:"settings"`
	Prompt          string `json:"prompt"`
	EstimatedMicros int64  `json:"estimatedMicros"`
	ActualMicros    *int64 `json:"actualMicros"`
	SHA256          string `json:"sha256"`
	Description     string `json:"description"`
	Chosen          bool   `json:"chosen"`
	CreatedBy       string `json:"createdBy"`
}

type characterStudiesJSON struct {
	EstimateMicros *int64               `json:"estimateMicros"`
	Studies        []characterStudyJSON `json:"studies"`
}

// newStudyEnv is an env whose API queues Character Studies on an insert-only Runner and whose worker makes them on the
// fake still Provider.
func newStudyEnv(t *testing.T) (*env, *provider.FakeKeyframes) {
	t.Helper()
	lazy := &lazyStarter{}
	var store storage.Storage
	e := newEnv(t, func(c *api.Config) { c.Production, store = lazy, c.Storage })
	kf := provider.NewFakeKeyframes()
	svc := &production.Service{Pool: e.pool, Storage: store}
	in, err := production.NewInserter(svc, kf, provider.NewFakeActions(), &provider.Fake{}, provider.NewFakeTalking())
	if err != nil {
		t.Fatal(err)
	}
	lazy.r = in
	worker, err := production.NewRunner(svc, kf, provider.NewFakeActions(), &provider.Fake{}, provider.NewFakeTalking(), 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = worker.Stop(ctx)
	})
	return e, kf
}

func (b *browser) studies(path string) (characterStudiesJSON, int) {
	b.e.t.Helper()
	var s characterStudiesJSON
	st := b.do("GET", path+"/studies", nil, &s)
	return s, st
}

func (b *browser) generateStudies(path, source string, count int) (characterStudiesJSON, int) {
	b.e.t.Helper()
	var s characterStudiesJSON
	st := b.do("POST", path+"/studies", map[string]any{"source": source, "count": count}, &s)
	return s, st
}

// awaitStudies polls until no Study of the version is pending.
func (b *browser) awaitStudies(path string, want int) []characterStudyJSON {
	b.e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		s, st := b.studies(path)
		done := st == http.StatusOK && len(s.Studies) == want
		for _, x := range s.Studies {
			done = done && x.Status != "pending"
		}
		if done {
			return s.Studies
		}
		if time.Now().After(deadline) {
			b.e.t.Fatalf("studies still pending: status %d, %+v", st, s)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// An Editor generates master-portrait Studies from the physical description and from the existing portrait, sees the
// estimate first, compares them and chooses one as the master portrait of the draft. Each Study is a Render Job owned by
// the Character Version whose Cost Entry is attributed to the Brand.
func TestEditorGeneratesMasterPortraitStudiesAndChoosesOne(t *testing.T) {
	e, _ := newStudyEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	portrait := pngFile(t, 512, 640, 1)
	c, st := editor.createCharacter(brandID, "Nadia", "", "nadia.png", portrait)
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	path := versionPath(brandID, c.ID, 1)
	const description = "A portrait of a 28-year-old woman in a studio photography setup with flash lighting and a white background."
	if _, st := editor.setIdentity(brandID, c.ID, "woman", "she_her", description); st != http.StatusOK {
		t.Fatalf("identity: status %d", st)
	}

	// The estimate of one Study is shown before anything is generated: the fake rate card's US$0.04 per still.
	before, st := editor.studies(path)
	if st != http.StatusOK || len(before.Studies) != 0 || before.EstimateMicros == nil || *before.EstimateMicros != 40_000 {
		t.Fatalf("before: status %d, %+v", st, before)
	}
	// One action makes 1 to 4 Studies, from a known source.
	for _, bad := range []struct {
		source string
		count  int
	}{{"description", 0}, {"description", 5}, {"selfie", 1}} {
		if _, st := editor.generateStudies(path, bad.source, bad.count); st != http.StatusBadRequest {
			t.Errorf("%s x%d: status %d, want 400", bad.source, bad.count, st)
		}
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id IS NOT NULL`); n != 0 {
		t.Fatalf("a refused request queued %d Render Jobs", n)
	}

	if _, st := editor.generateStudies(path, "description", 2); st != http.StatusCreated {
		t.Fatalf("generate from the description: status %d, %s", st, editor.body)
	}
	if _, st := editor.generateStudies(path, "option4", 1); st != http.StatusCreated {
		t.Fatalf("generate with Option 4: status %d, %s", st, editor.body)
	}
	studies := editor.awaitStudies(path, 3)
	bySource := map[string][]characterStudyJSON{}
	for _, s := range studies {
		if s.Status != "succeeded" || s.SHA256 == "" || s.ActualMicros == nil || *s.ActualMicros != 40_000 || s.EstimatedMicros != 40_000 ||
			s.Model != "gpt-image-2.6-sunburst" || s.Settings == "" || s.CreatedBy != "editor@mitra.test" || s.Chosen {
			t.Errorf("study %+v", s)
		}
		bySource[s.Source] = append(bySource[s.Source], s)
	}
	if d := bySource["description"]; len(d) != 2 || d[0].Prompt != description || d[0].TemplateID != "" {
		t.Errorf("description Studies %+v", d)
	}
	if o := bySource["option4"]; len(o) != 1 || o[0].TemplateID != "step01.option4" || o[0].TemplateVersion != 1 ||
		!bytes.Contains([]byte(o[0].Prompt), []byte("of a woman with human-like skin")) || !bytes.Contains([]byte(o[0].Prompt), []byte("in her room")) {
		t.Errorf("Option 4 Study %+v", o)
	}
	// The Option 4 Study was sent the draft's master portrait as image 1, as its render log records.
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE step = 'master_portrait' AND input->>'template_id' = 'step01.option4'
		AND input->'references'->0->>'sha256' = $1`, sha(portrait)); n != 1 {
		t.Errorf("%d Option 4 jobs carry the master portrait", n)
	}

	// Each Study is a Render Job of the Character Version, never of a Shot, with one Cost Entry attributed to the Brand.
	if n := e.count(`SELECT count(*) FROM render_jobs j JOIN cost_entries ce ON ce.render_job_id = j.id
		WHERE j.character_version_id = $1 AND j.shot_id IS NULL AND j.campaign_id IS NULL AND j.brand_id = $2
		  AND ce.character_version_id = $1 AND ce.brand_id = $2 AND ce.shot_id IS NULL AND ce.campaign_id IS NULL
		  AND ce.actual_micros = 40000`, c.Versions[0].ID, brandID); n != 3 {
		t.Errorf("%d Character Version-owned jobs with a Brand Cost Entry, want 3", n)
	}
	if n := e.count(`SELECT COALESCE(sum(actual_micros), 0)::int FROM cost_ledger WHERE brand_id = $1`, brandID); n != 120_000 {
		t.Errorf("the Brand's cost is %d micros, want 120000", n)
	}

	// The Studies are compared side by side: each image is served to Agency staff.
	chosen := bySource["option4"][0]
	if st := editor.characterBytes(fmt.Sprintf("%s/studies/%d/image", path, chosen.ID), ""); st != http.StatusOK || sha(editor.raw) != chosen.SHA256 ||
		editor.header.Get("Content-Type") != "image/png" {
		t.Fatalf("study image: status %d, headers %v", st, editor.header)
	}
	// Choosing a Study makes it the master portrait of the draft.
	var v characterVersionJSON
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, chosen.ID), nil, &v); st != http.StatusOK || v.Master == nil || v.Master.SHA256 != chosen.SHA256 {
		t.Fatalf("choose: status %d, %+v", st, v)
	}
	if st := editor.characterBytes(imagePath(brandID, c.ID, v.Master.ID), ""); st != http.StatusOK || sha(editor.raw) != chosen.SHA256 {
		t.Fatalf("the chosen master portrait: status %d", st)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.study_chosen' AND subject_id = $1`, c.Versions[0].ID); n != 1 {
		t.Errorf("%d audit entries for the choice, want 1", n)
	}
	after, _ := editor.studies(path)
	for _, s := range after.Studies {
		if s.Chosen != (s.ID == chosen.ID) {
			t.Errorf("study %d chosen %v", s.ID, s.Chosen)
		}
	}

	// Client roles never see Studies; nor can they generate or choose one.
	if _, st := viewer.studies(path); st != http.StatusForbidden {
		t.Errorf("Client Viewer lists Studies: status %d, want 403", st)
	}
	if st := viewer.characterBytes(fmt.Sprintf("%s/studies/%d/image", path, chosen.ID), ""); st != http.StatusForbidden {
		t.Errorf("Client Viewer reads a Study image: status %d, want 403", st)
	}
	if _, st := viewer.generateStudies(path, "description", 1); st != http.StatusForbidden {
		t.Errorf("Client Viewer generates: status %d, want 403", st)
	}
	// Someone of another Brand gets 404 for every Study request, and a Study is not reachable under another Brand.
	other := e.otherBrand(admin, "Brand Lain")
	outsider := e.joined(admin, other, "editor@lain.test", "editor")
	if _, st := outsider.studies(path); st != http.StatusNotFound {
		t.Errorf("outsider lists: status %d, want 404", st)
	}
	if _, st := outsider.generateStudies(path, "description", 1); st != http.StatusNotFound {
		t.Errorf("outsider generates: status %d, want 404", st)
	}
	if st := outsider.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, chosen.ID), nil, nil); st != http.StatusNotFound {
		t.Errorf("outsider chooses: status %d, want 404", st)
	}
	foreign := versionPath(other, c.ID, 1)
	if st := outsider.characterBytes(fmt.Sprintf("%s/studies/%d/image", foreign, chosen.ID), ""); st != http.StatusNotFound {
		t.Errorf("a Study under another Brand: status %d, want 404", st)
	}
}

// A Study the Provider refuses ends at no cost and says why in Indonesian, so the Editor knows to change the input.
func TestARefusedStudyShowsItsReasonInIndonesian(t *testing.T) {
	e, kf := newStudyEnv(t)
	brandID, _, _, editor, _ := e.catalogWithEditor()
	c, _ := editor.createCharacter(brandID, "Nadia", "", "nadia.png", pngFile(t, 512, 640, 1))
	path := versionPath(brandID, c.ID, 1)
	editor.setIdentity(brandID, c.ID, "woman", "she_her", "A portrait of a woman.")
	kf.SetMode(provider.FakeReject)
	if _, st := editor.generateStudies(path, "description", 1); st != http.StatusCreated {
		t.Fatalf("generate: status %d", st)
	}
	s := editor.awaitStudies(path, 1)[0]
	if s.Status != "failed" || s.FailureReason != "Provider menolak permintaan ini. Ubah deskripsi fisik atau potret, lalu buat ulang." ||
		s.ActualMicros == nil || *s.ActualMicros != 0 || s.SHA256 != "" {
		t.Fatalf("refused study %+v", s)
	}
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, s.ID), nil, nil); st != http.StatusConflict {
		t.Errorf("choosing a refused Study: status %d, want 409", st)
	}
}

// A Study of an Agency-owned Character is Agency Overhead: its Cost Entry names no Brand.
func TestAnAgencyCharacterStudyIsAgencyOverhead(t *testing.T) {
	e, _ := newStudyEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	c, st := admin.createCharacterAt("/api/v1/agency/characters", "Raka", "", "raka.png", pngFile(t, 512, 640, 1))
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	// The Agency library has no identity form yet; the description is set as the draft's own.
	if _, err := e.pool.Exec(t.Context(), `UPDATE character_versions SET physical_description = 'A portrait of a man.' WHERE id = $1`, c.Versions[0].ID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/agency/characters/%d/versions/1", c.ID)
	if _, st := admin.generateStudies(path, "description", 1); st != http.StatusCreated {
		t.Fatalf("generate: status %d, %s", st, admin.body)
	}
	admin.awaitStudies(path, 1)
	if n := e.count(`SELECT count(*) FROM cost_entries WHERE character_version_id = $1 AND brand_id IS NULL AND actual_micros = 40000`, c.Versions[0].ID); n != 1 {
		t.Errorf("%d Agency Overhead Cost Entries, want 1", n)
	}
	if n := e.count(`SELECT COALESCE(sum(actual_micros), 0)::int FROM cost_ledger WHERE brand_id IS NULL`); n != 40_000 {
		t.Errorf("Agency Overhead is %d micros, want 40000 (counted once)", n)
	}
}
