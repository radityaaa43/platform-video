package api_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
)

type characterStudyJSON struct {
	SkinEvidence    bool   `json:"skinEvidence"`
	ID              int64  `json:"id"`
	Source          string `json:"source"`
	PurgeState      string `json:"purgeState"`
	Status          string `json:"status"`
	FailureCode     string `json:"failureCode"`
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
	ContentType     string `json:"contentType"`
}

type characterStudiesJSON struct {
	EstimateMicros                    *int64               `json:"estimateMicros"`
	LipSyncEstimateMicros             *int64               `json:"lipSyncEstimateMicros"`
	VoiceDescriptionEstimateMicros    *int64               `json:"voiceDescriptionEstimateMicros"`
	VoiceDesignEstimateMicrosPerKChar *int64               `json:"voiceDesignEstimateMicrosPerKChar"`
	TraitsEstimateMicros              *int64               `json:"traitsEstimateMicros"`
	Studies                           []characterStudyJSON `json:"studies"`
}

// newStudyEnv is an env whose API queues Character Studies on an insert-only Runner and whose worker makes them on the
// fake Providers.
func newStudyEnv(t *testing.T) (*env, *provider.FakeKeyframes) {
	t.Helper()
	return newStudyEnvWith(t, &provider.Fake{})
}

// newStudyEnvWith is newStudyEnv whose worker speaks with voice.
func newStudyEnvWith(t *testing.T, voice *provider.Fake) (*env, *provider.FakeKeyframes) {
	t.Helper()
	e, kf, start := newIdleStudyEnv(t, voice)
	start()
	return e, kf
}

// newIdleStudyEnv is newStudyEnvWith whose queued Studies wait until start is called.
func newIdleStudyEnv(t *testing.T, voice *provider.Fake, opts ...func(*api.Config)) (*env, *provider.FakeKeyframes, func()) {
	t.Helper()
	lazy := &lazyStarter{}
	var store storage.Storage
	e := newEnv(t, append([]func(*api.Config){func(c *api.Config) { c.Production, store = lazy, c.Storage }}, opts...)...)
	kf := provider.NewFakeKeyframes()
	svc := &production.Service{Pool: e.pool, Storage: store}
	in, err := production.NewInserter(svc, kf, provider.NewFakeActions(), &provider.Fake{}, provider.NewFakeTalking())
	if err != nil {
		t.Fatal(err)
	}
	lazy.r = in
	worker, err := production.NewRunner(svc, kf, provider.NewFakeActions(), voice, provider.NewFakeTalking(), 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	in.Prompter, worker.Prompter = &provider.Fake{}, &provider.Fake{}
	return e, kf, func() {
		if err := worker.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = worker.Stop(ctx)
		})
	}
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
	// A Study is Studio's own picture, so it needs no answer from anyone: it shows no real person.
	if p := v.Master.ShowsRealPerson; p == nil || *p || v.Master.LicenseNote != "" {
		t.Errorf("chosen Study as master: %+v", v.Master)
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
func TestARefusedStudySaysWhy(t *testing.T) {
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
	if s.Status != "failed" || s.FailureCode != "rejected" ||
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
	path := agencyVersionPath(c.ID)
	if st := admin.do("PUT", path, map[string]string{"subject": "man", "pronouns": "he_him", "physicalDescription": "A portrait of a man."}, nil); st != http.StatusOK {
		t.Fatalf("identity: status %d", st)
	}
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

// From the chosen master an Editor generates the three reference angles, the Step 01 cross-scene test and Scene placements
// with the Step 03 templates. Each is sent the master portrait as image 1 and, for a placement, the Brand Scene as image 2.
// A chosen angle Study becomes an angle reference and the reference-angle evidence; chosen placements in two Scenes pass
// the Scene test. A cross-scene Study is only compared.
func TestEditorGeneratesAngleAndSceneStudiesAndChoosesThem(t *testing.T) {
	e, _ := newStudyEnv(t)
	brandID, _, admin, editor, _ := e.catalogWithEditor()
	portrait := pngFile(t, 512, 640, 1)
	c, _ := editor.createCharacter(brandID, "Nadia", "", "nadia.png", portrait)
	path := versionPath(brandID, c.ID, 1)
	editor.setIdentity(brandID, c.ID, "woman", "she_her", "")
	cafe, room := pngFile(t, 360, 640, 2), pngFile(t, 360, 640, 3)
	sceneA, st := editor.createScene(brandID, "Kafe", "kafe.png", cafe)
	if st != http.StatusCreated {
		t.Fatalf("scene: status %d, %s", st, editor.body)
	}
	sceneB, _ := editor.createScene(brandID, "Kamar", "kamar.png", room)
	other := e.otherBrand(admin, "Brand Lain")
	outsider := e.joined(admin, other, "editor@lain.test", "editor")
	foreign, st := outsider.createScene(other, "Asing", "asing.png", pngFile(t, 360, 640, 4))
	if st != http.StatusCreated {
		t.Fatalf("foreign scene: status %d, %s", st, outsider.body)
	}

	generate := func(body map[string]any) int {
		t.Helper()
		body["count"] = 1
		return editor.do("POST", path+"/studies", body, nil)
	}
	// A placement names a Scene of the Brand, and place and street their setting; nothing else takes either.
	for _, bad := range []map[string]any{
		{"source": "recreate"},
		{"source": "place", "sceneId": sceneA.ID},
		{"source": "street", "sceneId": sceneA.ID, "setting": "   "},
		{"source": "recreate", "sceneId": sceneA.ID, "setting": "podcast"},
		{"source": "cafe", "sceneId": sceneA.ID},
		{"source": "side_profile", "setting": "podcast"},
	} {
		if st := generate(bad); st != http.StatusBadRequest {
			t.Errorf("%v: status %d, want 400", bad, st)
		}
	}
	if st := generate(map[string]any{"source": "recreate", "sceneId": foreign.ID}); st != http.StatusNotFound {
		t.Errorf("a Scene of another Brand: status %d, want 404", st)
	}

	actions := []map[string]any{
		{"source": "side_profile"}, {"source": "genuine_smile"}, {"source": "waist_up"}, {"source": "cafe"}, {"source": "beach"},
		{"source": "recreate", "sceneId": sceneA.ID}, {"source": "place", "sceneId": sceneB.ID, "setting": "podcast"},
		{"source": "street", "sceneId": sceneA.ID, "setting": "new york street"},
	}
	for _, a := range actions {
		if st := generate(a); st != http.StatusCreated {
			t.Fatalf("%v: status %d, %s", a, st, editor.body)
		}
	}
	bySource := map[string]characterStudyJSON{}
	for _, s := range editor.awaitStudies(path, len(actions)) {
		if s.Status != "succeeded" || s.Chosen {
			t.Errorf("study %+v", s)
		}
		bySource[s.Source] = s
	}
	want := map[string]struct{ template, prompt, scene string }{
		"side_profile":  {"step01.angle", "Hyper-realistic photo of the model from image 1, side profile.", ""},
		"genuine_smile": {"step01.angle", "Hyper-realistic photo of the model from image 1, genuine smile.", ""},
		"waist_up":      {"step01.angle", "Hyper-realistic photo of the model from image 1, waist-up shot.", ""},
		"cafe":          {"step01.cafe", "hyper-realistic photo of a model from image 1 sitting in a modern coffee with minimalist design", ""},
		"beach":         {"step01.beach", "hyper-realistic photo of a model from image 1 walking on beach in Malibu in daylight", ""},
		"recreate":      {"step03.recreate", "Recreate image 2 with model from image 1", sha(cafe)},
		"place":         {"step03.place", "Add a model from image 1 to a podcast setting as in image 2", sha(room)},
		"street":        {"step03.street", "Hyper-realistic photo taken on iPhone 14 Pro of a model from image 1 standing in a new york street, full body visible", sha(cafe)},
	}
	for source, w := range want {
		s := bySource[source]
		if s.TemplateID != w.template || !strings.HasPrefix(s.Prompt, w.prompt) {
			t.Errorf("%s Study %+v", source, s)
		}
		// What the job sends: the master portrait as image 1 and, for a placement, the Scene as image 2, and nothing else.
		refs := 1
		if w.scene != "" {
			refs = 2
		}
		if n := e.count(`SELECT count(*) FROM character_studies st JOIN render_jobs j ON j.id = st.render_job_id
			WHERE st.id = $1 AND j.input->>'template_id' = $2 AND jsonb_array_length(j.input->'references') = $3
			  AND j.input->'references'->0->>'sha256' = $4 AND COALESCE(j.input->'references'->1->>'sha256', '') = $5`,
			s.ID, w.template, refs, sha(portrait), w.scene); n != 1 {
			t.Errorf("%s Study was not sent the master portrait and its Scene", source)
		}
	}

	var v characterVersionJSON
	choose := func(source string) int {
		t.Helper()
		return editor.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, bySource[source].ID), nil, &v)
	}
	// A cross-scene Study is only compared: it is no angle, and the cafe is no Scene of the Brand.
	if st := choose("cafe"); st != http.StatusBadRequest {
		t.Errorf("choosing a cross-scene Study: status %d, want 400", st)
	}
	if st := choose("side_profile"); st != http.StatusOK {
		t.Fatalf("choose the side profile: status %d, %s", st, editor.body)
	}
	if len(v.Angles) != 1 || v.Angles[0].SHA256 != bySource["side_profile"].SHA256 || v.Master == nil || v.Master.SHA256 != sha(portrait) {
		t.Errorf("after the angle: angles %+v, master %+v", v.Angles, v.Master)
	}
	if st := choose("recreate"); st != http.StatusOK {
		t.Fatalf("choose the recreated Scene: status %d, %s", st, editor.body)
	}
	if st := choose("place"); st != http.StatusOK {
		t.Fatalf("choose the placement: status %d, %s", st, editor.body)
	}
	scenes := map[int64]bool{}
	for _, ch := range v.Checks {
		if ch.Check == "scene_test" {
			scenes[ch.SceneID] = true
		}
	}
	if !scenes[sceneA.ID] || !scenes[sceneB.ID] {
		t.Errorf("Scene checks %+v", v.Checks)
	}
	for _, m := range v.Missing {
		if m.Check == "reference_angles" || m.Check == "scene_test" {
			t.Errorf("still missing %s", m.Check)
		}
	}
	after, _ := editor.studies(path)
	for _, s := range after.Studies {
		if wantChosen := s.Source == "side_profile" || s.Source == "recreate" || s.Source == "place"; s.Chosen != wantChosen {
			t.Errorf("%s Study chosen %v", s.Source, s.Chosen)
		}
	}
}

func TestACharacterCreatedFromADescriptionLocksOnceAStudyIsItsMasterPortrait(t *testing.T) {
	e, _ := newStudyEnv(t)
	brandID, _, admin, editor, _ := e.catalogWithEditor()
	f := &gateFixture{e: e, brandID: brandID, admin: admin, editor: editor, frame: pngFile(t, 400, 400, 9), clip: goodVideo(t)}
	f.character, _ = editor.createCharacter(brandID, "Nadia", "Presenter ramah.", "", nil)
	a, _ := editor.createScene(brandID, "Dapur", "kitchen.png", pngFile(t, 300, 300, 2))
	b, _ := editor.createScene(brandID, "Kafe", "cafe.png", pngFile(t, 300, 300, 3))
	f.voice, _ = editor.createVoice(brandID, "Nadia ID")
	vv, _ := editor.lockVoiceVersion(brandID, f.voice.ID, "id-ID", "nadia.wav", wavFile(1))
	f.voiceVersionID = vv.ID
	path := versionPath(brandID, f.character.ID, 1)
	if _, st := editor.setIdentity(brandID, f.character.ID, "woman", "she_her", "A woman in a studio."); st != http.StatusOK {
		t.Fatalf("identity: status %d", st)
	}
	for _, check := range []string{"skin_texture", "reference_angles", "voice_version", "lip_sync"} {
		if _, st := f.record(editor, check); st != http.StatusCreated {
			t.Fatalf("%s: status %d", check, st)
		}
	}
	for _, scene := range []int64{a.ID, b.ID} {
		if _, st := f.scene(editor, scene); st != http.StatusCreated {
			t.Fatalf("scene test: status %d", st)
		}
	}

	// Everything but the portrait is recorded: the lock is refused, and so is a Study that would send the portrait.
	if _, missing, st := editor.lockCharacter(brandID, f.character.ID); st != http.StatusConflict || len(missing) != 1 || missing[0].Check != "master_portrait" {
		t.Fatalf("lock without a master portrait: status %d, missing %v", st, missing)
	}
	if _, st := editor.generateStudies(path, "option4", 1); st != http.StatusBadRequest {
		t.Fatalf("Option 4 without a master portrait: status %d, want 400", st)
	}
	if _, st := editor.generateStudies(path, "description", 1); st != http.StatusCreated {
		t.Fatalf("generate from the description: status %d, %s", st, editor.body)
	}
	study := editor.awaitStudies(path, 1)[0]
	var v characterVersionJSON
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, study.ID), nil, &v); st != http.StatusOK || v.Master == nil || v.Master.SHA256 != study.SHA256 {
		t.Fatalf("choose: status %d, %+v", st, v)
	}
	if v, missing, st := editor.lockCharacter(brandID, f.character.ID); st != http.StatusOK || !v.Locked {
		t.Fatalf("lock: status %d, missing %v", st, missing)
	}
}

// A master-portrait or angle Study serves as the skin-texture evidence only when the Editor says so.
func TestEditorChoosesAStudyAsSkinTextureEvidence(t *testing.T) {
	e, kf := newStudyEnv(t)
	brandID, _, _, editor, _ := e.catalogWithEditor()
	c, st := editor.createCharacter(brandID, "Nadia", "", "nadia.png", pngFile(t, 512, 640, 1))
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	path := versionPath(brandID, c.ID, 1)
	editor.setIdentity(brandID, c.ID, "woman", "she_her", "A portrait of a woman.")
	for _, source := range []string{"description", "side_profile", "cafe"} {
		if _, st := editor.generateStudies(path, source, 1); st != http.StatusCreated {
			t.Fatalf("generate %s: status %d, %s", source, st, editor.body)
		}
	}
	bySource := map[string]characterStudyJSON{}
	for _, s := range editor.awaitStudies(path, 3) {
		bySource[s.Source] = s
	}
	choose := func(source, query string, v *characterVersionJSON) int {
		return editor.do("POST", fmt.Sprintf("%s/studies/%d/choose%s", path, bySource[source].ID, query), nil, v)
	}
	skin := func(v characterVersionJSON) (n int) {
		for _, k := range v.Checks {
			if k.Check == "skin_texture" {
				n++
			}
		}
		return n
	}

	// Choosing a master portrait records no skin-texture check.
	var v characterVersionJSON
	if st := choose("description", "", &v); st != http.StatusOK || skin(v) != 0 {
		t.Fatalf("choose master: status %d, %+v", st, v)
	}
	for _, source := range []string{"description", "side_profile"} {
		var got characterVersionJSON
		if st := choose(source, "?as=skin_texture", &got); st != http.StatusOK || skin(got) != 1 || got.Master == nil || got.Master.SHA256 != bySource["description"].SHA256 || len(got.Angles) != 0 {
			t.Fatalf("%s as skin evidence: status %d, %+v", source, st, got)
		}
	}
	// The recorded evidence is served as the Study's image.
	var cited characterVersionJSON
	choose("side_profile", "?as=skin_texture", &cited)
	for _, k := range cited.Checks {
		if k.Check == "skin_texture" {
			if st := editor.characterBytes(fmt.Sprintf("%s/checks/%d/evidence", path, k.ID), ""); st != http.StatusOK || sha(editor.raw) != bySource["side_profile"].SHA256 {
				t.Errorf("evidence: status %d", st)
			}
		}
	}
	// Another Character's Study is not reachable, and a Study without an image is not evidence.
	other, _ := editor.createCharacter(brandID, "Rina", "", "rina.png", pngFile(t, 512, 640, 2))
	otherPath := versionPath(brandID, other.ID, 1)
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose?as=skin_texture", otherPath, bySource["description"].ID), nil, nil); st != http.StatusNotFound {
		t.Errorf("another Character's Study: status %d, want 404", st)
	}
	editor.setIdentity(brandID, other.ID, "woman", "she_her", "A portrait of a woman.")
	kf.SetMode(provider.FakeReject)
	editor.generateStudies(otherPath, "description", 1)
	failed := editor.awaitStudies(otherPath, 1)[0]
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose?as=skin_texture", otherPath, failed.ID), nil, nil); st != http.StatusConflict {
		t.Errorf("a failed Study: status %d, want 409", st)
	}
	after, _ := editor.studies(path)
	for _, s := range after.Studies {
		if s.SkinEvidence != (s.Source == "side_profile") || s.Chosen != (s.Source == "description") {
			t.Errorf("%s: skinEvidence %v, chosen %v", s.Source, s.SkinEvidence, s.Chosen)
		}
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.study_chosen' AND metadata->>'as' = 'skin_texture' AND subject_id = $1`, c.Versions[0].ID); n != 3 {
		t.Errorf("%d audit entries for skin evidence, want 3", n)
	}
	// Only a master-portrait or angle Study, and only for this check.
	if st := choose("cafe", "?as=skin_texture", nil); st != http.StatusBadRequest {
		t.Errorf("cross-scene Study as skin evidence: status %d, want 400", st)
	}
	if st := choose("description", "?as=lip_sync", nil); st != http.StatusBadRequest {
		t.Errorf("unknown check: status %d, want 400", st)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE character_versions SET locked_by = created_by, locked_at = now() WHERE character_id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	if st := choose("description", "?as=skin_texture", nil); st != http.StatusConflict {
		t.Errorf("locked version: status %d, want 409", st)
	}
}
