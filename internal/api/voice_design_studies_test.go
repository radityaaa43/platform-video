package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// previewText is a fictitious Indonesian preview line of 100 to 1000 characters, as ElevenLabs Voice Design asks.
var previewText = strings.TrimSpace(strings.Repeat("Halo, aku Nadia. Ini lipstik favoritku untuk dipakai seharian. ", 3))

func (b *browser) designVoices(path string, body map[string]any) (characterStudiesJSON, int) {
	b.e.t.Helper()
	var s characterStudiesJSON
	st := b.do("POST", path+"/studies", body, &s)
	return s, st
}

// An Editor runs SOP Step 04 in Studio: Studio writes a voice description from the master portrait with the Step 04
// Prompt Template, designs voice previews from it, and the Editor saves the preview they chose as a Voice Version with its
// ElevenLabs voice ID, which also records the Voice Version gate check. The description and each preview are Character
// Studies with their cost, attributed to the Brand.
func TestEditorDesignsAVoiceFromTheMasterPortraitAndSavesIt(t *testing.T) {
	e, _ := newStudyEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	portrait := pngFile(t, 512, 640, 1)
	c, st := editor.createCharacter(brandID, "Nadia", "", "nadia.png", portrait)
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	path := versionPath(brandID, c.ID, 1)

	// Both voice dialogs get their estimate before any action: a description per call, a design per 1,000 preview characters.
	if s, _ := editor.studies(path); s.VoiceDescriptionEstimateMicros == nil || *s.VoiceDescriptionEstimateMicros != 10_000 ||
		s.VoiceDesignEstimateMicrosPerKChar == nil || *s.VoiceDesignEstimateMicrosPerKChar != 80_000 {
		t.Fatalf("voice estimates %+v", s)
	}
	if _, st := viewer.studies(path); st != http.StatusForbidden || strings.Contains(string(viewer.body), "Estimate") {
		t.Errorf("client viewer: status %d, %s", st, viewer.body)
	}

	if _, st := editor.generateStudies(path, "voice_description", 1); st != http.StatusCreated {
		t.Fatalf("voice description: status %d, %s", st, editor.body)
	}
	desc := editor.awaitStudies(path, 1)[0]
	if desc.Source != "voice_description" || desc.Status != "succeeded" || desc.TemplateID != "step04.voice" || desc.TemplateVersion != 1 ||
		!strings.Contains(desc.Prompt, `Prompt for the ElevenLabs "Design Voice" feature.`) || desc.Description == "" ||
		desc.EstimatedMicros != 10_000 || desc.ActualMicros == nil || *desc.ActualMicros != 10_000 || desc.SHA256 != "" {
		t.Fatalf("voice description Study %+v", desc)
	}
	// It was sent the draft's master portrait, as its render log records.
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE step = 'voice_description' AND input->'references'->0->>'sha256' = $1`, sha(portrait)); n != 1 {
		t.Errorf("%d voice description jobs carry the master portrait", n)
	}

	// A design names a succeeded voice description and a preview text of 100 to 1000 characters.
	design := map[string]any{"source": "voice_design", "count": 2, "studyId": desc.ID, "language": "id", "previewText": previewText}
	for name, bad := range map[string]map[string]any{
		"short preview":    {"source": "voice_design", "count": 1, "studyId": desc.ID, "language": "id", "previewText": "Halo."},
		"no description":   {"source": "voice_design", "count": 1, "studyId": 0, "language": "id", "previewText": previewText},
		"bad language":     {"source": "voice_design", "count": 1, "studyId": desc.ID, "language": "Bahasa!", "previewText": previewText},
		"too many at once": {"source": "voice_design", "count": 5, "studyId": desc.ID, "language": "id", "previewText": previewText},
	} {
		if _, st := editor.designVoices(path, bad); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if _, st := editor.designVoices(path, design); st != http.StatusCreated {
		t.Fatalf("design: status %d, %s", st, editor.body)
	}
	studies := editor.awaitStudies(path, 3)
	var previews []characterStudyJSON
	for _, s := range studies {
		if s.Source == "voice_design" {
			previews = append(previews, s)
		}
	}
	// The fake rate card charges US$0.08 per 1,000 preview characters.
	wantMicros := int64(len([]rune(previewText))) * 80
	if len(previews) != 2 {
		t.Fatalf("previews %+v", studies)
	}
	for _, p := range previews {
		if p.Status != "succeeded" || p.Prompt != desc.Description || p.ContentType != "audio/wave" || p.SHA256 == "" ||
			p.EstimatedMicros != wantMicros || p.ActualMicros == nil || *p.ActualMicros != wantMicros || p.Chosen {
			t.Errorf("preview %+v, want %d micros", p, wantMicros)
		}
	}
	// Each Study is a Render Job of the Character Version with one Cost Entry attributed to the Brand.
	if n := e.count(`SELECT count(*) FROM render_jobs j JOIN cost_entries ce ON ce.render_job_id = j.id
		WHERE j.character_version_id = $1 AND j.step IN ('voice_description', 'voice_design') AND ce.brand_id = $2 AND ce.shot_id IS NULL
		  AND ce.actual_micros IS NOT NULL`, c.Versions[0].ID, brandID); n != 3 {
		t.Errorf("%d voice Studies with a Brand Cost Entry, want 3", n)
	}

	// The Editor listens to each preview.
	chosen := previews[0]
	if st := editor.characterBytes(fmt.Sprintf("%s/studies/%d/image", path, chosen.ID), ""); st != http.StatusOK || sha(editor.raw) != chosen.SHA256 ||
		editor.header.Get("Content-Type") != "audio/wave" {
		t.Fatalf("preview audio: status %d, headers %v", st, editor.header)
	}

	// A voice description has no preview to save; Client roles cannot save; another Brand sees nothing.
	voicePath := func(id int64) string { return fmt.Sprintf("%s/studies/%d/voice", path, id) }
	if st := editor.do("POST", voicePath(desc.ID), map[string]any{"name": "Suara Nadia"}, nil); st != http.StatusConflict {
		t.Errorf("saving a voice description: status %d, want 409", st)
	}
	if st := viewer.do("POST", voicePath(chosen.ID), map[string]any{"name": "Suara Nadia"}, nil); st != http.StatusForbidden {
		t.Errorf("Client Viewer saves: status %d, want 403", st)
	}
	outsider := e.joined(admin, e.otherBrand(admin, "Brand Lain"), "editor@lain.test", "editor")
	if st := outsider.do("POST", voicePath(chosen.ID), map[string]any{"name": "Suara Nadia"}, nil); st != http.StatusNotFound {
		t.Errorf("outsider saves: status %d, want 404", st)
	}

	// Saving creates the vendor voice and a Voice Version carrying its voice ID, and records the Voice Version check.
	var v characterVersionJSON
	if st := editor.do("POST", voicePath(chosen.ID), map[string]any{"name": "Suara Nadia"}, &v); st != http.StatusOK {
		t.Fatalf("save: status %d, %s", st, editor.body)
	}
	// Saving it again makes no second vendor voice.
	if st := editor.do("POST", voicePath(chosen.ID), map[string]any{"name": "Suara Nadia 2"}, nil); st != http.StatusConflict {
		t.Errorf("saving a saved preview again: status %d, want 409", st)
	}
	lib, _ := editor.voices(brandID)
	if len(lib.Voices) != 1 || lib.Voices[0].Name != "Suara Nadia" || len(lib.Voices[0].Versions) != 1 {
		t.Fatalf("voice library %+v", lib)
	}
	vv := lib.Voices[0].Versions[0]
	if vv.Provider != "elevenlabs" || !strings.HasPrefix(vv.ProviderVoiceID, "fakevoice-") || vv.Language != "id" ||
		vv.SHA256 != chosen.SHA256 || vv.ContentType != "audio/wave" {
		t.Errorf("Voice Version %+v", vv)
	}
	var check *characterCheckJSON
	for i := range v.Checks {
		if v.Checks[i].Check == "voice_version" {
			check = &v.Checks[i]
		}
	}
	if check == nil || check.VoiceVersionID != vv.ID || check.VoiceName != "Suara Nadia" {
		t.Errorf("voice check %+v in %+v", check, v.Checks)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.study_voice_saved' AND subject_id = $1`, c.Versions[0].ID); n != 1 {
		t.Errorf("%d audit entries for the save, want 1", n)
	}
	after, _ := editor.studies(path)
	for _, s := range after.Studies {
		if s.Chosen != (s.ID == chosen.ID) {
			t.Errorf("study %d (%s) chosen %v", s.ID, s.Source, s.Chosen)
		}
	}
}
