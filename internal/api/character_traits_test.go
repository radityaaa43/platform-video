package api_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// traitsRequest is the part of an Anthropic Messages request that Step 02 fills: the reference photo, then the prompt.
type traitsRequest struct {
	Messages []struct {
		Content []struct {
			Type   string `json:"type"`
			Text   string `json:"text"`
			Source struct {
				MediaType string `json:"media_type"`
				Data      string `json:"data"`
			} `json:"source"`
		} `json:"content"`
	} `json:"messages"`
}

// traitsServer plays the Anthropic Messages API for Step 02: it passes on each request it was sent and answers with
// description for 2,000 input and 300 output tokens, or with an error when status is not 200.
func traitsServer(t *testing.T, status int, description string, sent chan<- traitsRequest) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body traitsRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) != 1 {
			t.Errorf("request: %v %+v", err, body)
		}
		sent <- body
		if status != http.StatusOK {
			w.WriteHeader(status)
			w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"refused"}}`))
			return
		}
		text, _ := json.Marshal(map[string]string{"description": description})
		answer, _ := json.Marshal(map[string]any{"type": "message", "role": "assistant", "model": "claude-opus-5-5", "stop_reason": "end_turn",
			"content": []map[string]any{{"type": "text", "text": string(text)}}, "usage": map[string]any{"input_tokens": 2000, "output_tokens": 300}})
		w.Write(answer)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newTraitsEnv is an env whose Claude adapter talks to srv.
func newTraitsEnv(t *testing.T, srv *httptest.Server) *env {
	return newEnv(t, func(c *api.Config) {
		c.Planner = &provider.Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}
	})
}

const licenseNote = "Foto stok berlisensi no. 4411, izin pakai untuk riset Character."

// An Editor uploads a reference photo with its licence note; Studio sends it to Claude with the Step 02 Prompt Template,
// which asks for a new fictional adult, and the answer stays on the Study until the Editor saves it. The upload and its note
// are audited, and the extraction is a Character Study with its cost, attributed to the Brand. Without a note nothing is
// stored, sent or charged.
func TestEditorExtractsTraitsFromALicensedReferencePhotoIntoTheDraft(t *testing.T) {
	const description = "A portrait of a 31-year-old woman in a studio photography setup with flash lighting and a white background, " +
		"high-realism, 8K, shallow depth of field. Warm olive skin with visible pores, almond brown eyes, shoulder-length wavy black hair."
	sent := make(chan traitsRequest, 4)
	e := newTraitsEnv(t, traitsServer(t, http.StatusOK, description, sent))
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	c, st := editor.createCharacter(brandID, "Nadia", "", "nadia.png", pngFile(t, 512, 640, 1))
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	path := versionPath(brandID, c.ID, 1) + "/studies/traits"
	photo := pngFile(t, 600, 800, 7)
	// Step 02 names the draft's subject, so a draft without subject and pronouns cannot run it.
	if st := editor.uploadForm(path, map[string]string{"licenseNote": licenseNote}, "ref.png", photo, nil); st != http.StatusBadRequest {
		t.Errorf("without a subject: status %d, want 400", st)
	}
	if _, st := editor.setIdentity(brandID, c.ID, "woman", "she_her", ""); st != http.StatusOK {
		t.Fatalf("identity: status %d", st)
	}
	for _, fields := range []map[string]string{{}, {"licenseNote": "   "}} {
		if st := editor.uploadForm(path, fields, "ref.png", photo, nil); st != http.StatusBadRequest {
			t.Errorf("note %q: status %d, want 400", fields["licenseNote"], st)
		}
	}
	if st := viewer.uploadForm(path, map[string]string{"licenseNote": licenseNote}, "ref.png", photo, nil); st != http.StatusForbidden {
		t.Errorf("Client Viewer: status %d, want 403", st)
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id IS NOT NULL`); n != 0 || len(sent) != 0 {
		t.Fatalf("a refused upload made %d Render Jobs and %d Claude calls", n, len(sent))
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.reference_photo_uploaded'`); n != 0 {
		t.Fatalf("a refused upload was audited %d times", n)
	}

	// The estimate is shown before the upload.
	before, st := editor.studies(versionPath(brandID, c.ID, 1))
	if st != http.StatusOK || before.TraitsEstimateMicros == nil || *before.TraitsEstimateMicros <= 0 {
		t.Fatalf("before: status %d, traits estimate %v", st, before.TraitsEstimateMicros)
	}
	// Someone of another Brand gets 404, and the photo is neither stored nor sent.
	outsider := e.joined(admin, e.otherBrand(admin, "Brand Lain"), "editor@lain.test", "editor")
	if st := outsider.uploadForm(path, map[string]string{"licenseNote": licenseNote}, "ref.png", photo, nil); st != http.StatusNotFound {
		t.Errorf("another Brand: status %d, want 404", st)
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id IS NOT NULL`); n != 0 || len(sent) != 0 {
		t.Fatalf("another Brand made %d Render Jobs and %d Claude calls", n, len(sent))
	}

	var out characterStudiesJSON
	if st := editor.uploadForm(path, map[string]string{"licenseNote": licenseNote}, "ref.png", photo, &out); st != http.StatusCreated {
		t.Fatalf("extract: status %d, %s", st, editor.body)
	}
	req := <-sent
	blocks := req.Messages[0].Content
	if len(blocks) != 2 || blocks[0].Type != "image" || blocks[0].Source.MediaType != "image/png" ||
		blocks[0].Source.Data != base64.StdEncoding.EncodeToString(photo) || blocks[1].Type != "text" {
		t.Fatalf("Claude was not sent the photo, then the prompt: %+v", blocks)
	}
	for _, want := range []string{
		"Please analyze the image and extract realistic, grounded physical traits",
		"The result describes a new fictional adult, not a likeness of the person in the photo.",
		`"A portrait of a [apparent age]-year-old woman in a studio photography setup`,
	} {
		if !strings.Contains(blocks[1].Text, want) {
			t.Errorf("prompt lacks %q:\n%s", want, blocks[1].Text)
		}
	}

	// The draft keeps its description: the Editor reviews the extraction and saves it.
	if list, _ := editor.characters(brandID); *list.Characters[0].Versions[0].PhysicalDescription != "" {
		t.Errorf("physical description %q", *list.Characters[0].Versions[0].PhysicalDescription)
	}
	// 2,000 input tokens at US$4 and 300 output tokens at US$20 per million.
	if len(out.Studies) != 1 {
		t.Fatalf("studies %+v", out.Studies)
	}
	s := out.Studies[0]
	if s.Source != "traits" || s.Status != "succeeded" || s.TemplateID != "step02.traits" || s.TemplateVersion != 1 || s.Model != "Claude (vision)" ||
		!strings.Contains(s.Prompt, "new fictional adult") || s.ActualMicros == nil || *s.ActualMicros != 14_000 || s.Description != description ||
		s.CreatedBy != "editor@mitra.test" || s.EstimatedMicros != *before.TraitsEstimateMicros {
		t.Errorf("study %+v", s)
	}
	if n := e.count(`SELECT count(*) FROM render_jobs j JOIN cost_entries ce ON ce.render_job_id = j.id
		WHERE j.step = 'trait_extraction' AND j.status = 'succeeded' AND j.provider = 'claude' AND j.character_version_id = $1 AND j.brand_id = $2
		  AND ce.character_version_id = $1 AND ce.brand_id = $2 AND ce.shot_id IS NULL AND ce.actual_micros = 14000
		  AND j.input->'references'->0->>'sha256' = $3`, c.Versions[0].ID, brandID, sha(photo)); n != 1 {
		t.Errorf("%d trait-extraction jobs with their Cost Entry and photo, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.reference_photo_uploaded' AND actor_user_id IS NOT NULL
		AND subject_id = $1 AND metadata->>'license_note' = $2 AND metadata->>'sha256' = $3`, c.Versions[0].ID, licenseNote, sha(photo)); n != 1 {
		t.Errorf("%d audited uploads with the note, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.traits_extracted' AND subject_id = $1`, c.Versions[0].ID); n != 1 {
		t.Errorf("%d audited extractions, want 1", n)
	}
}

// A refusal from Claude is a failed Study that says why in Indonesian, with the physical description untouched.
// Nothing retries the paid call.
func TestRefusedTraitExtractionIsAFailedStudyAndKeepsTheDescription(t *testing.T) {
	sent := make(chan traitsRequest, 4)
	e := newTraitsEnv(t, traitsServer(t, http.StatusBadRequest, "", sent))
	brandID, _, _, editor, _ := e.catalogWithEditor()
	c, st := editor.createCharacter(brandID, "Nadia", "", "nadia.png", pngFile(t, 512, 640, 1))
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	if _, st := editor.setIdentity(brandID, c.ID, "woman", "she_her", "Deskripsi lama"); st != http.StatusOK {
		t.Fatalf("identity: status %d", st)
	}
	var out characterStudiesJSON
	if st := editor.uploadForm(versionPath(brandID, c.ID, 1)+"/studies/traits", map[string]string{"licenseNote": licenseNote}, "ref.png", pngFile(t, 600, 800, 7), &out); st != http.StatusCreated {
		t.Fatalf("extract: status %d, %s", st, editor.body)
	}
	if len(out.Studies) != 1 || out.Studies[0].Status != "failed" || out.Studies[0].FailureCode != "rejected" || out.Studies[0].Description != "" {
		t.Errorf("studies %+v", out.Studies)
	}
	if list, _ := editor.characters(brandID); *list.Characters[0].Versions[0].PhysicalDescription != "Deskripsi lama" {
		t.Errorf("physical description %q", *list.Characters[0].Versions[0].PhysicalDescription)
	}
	if len(sent) != 1 {
		t.Errorf("%d Claude calls, want 1", len(sent))
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE step = 'trait_extraction' AND status = 'failed' AND failure_code = 'rejected'`); n != 1 {
		t.Errorf("%d failed trait-extraction jobs, want 1", n)
	}
}
