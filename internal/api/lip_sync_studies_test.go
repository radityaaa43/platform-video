package api_test

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/radityaaa43/platform-video/internal/provider"
)

// The Step 05 test lines of the step05.pilot Prompt Template, by Voice Version language (spec #180 appendix).
const (
	lipSyncLineID = "Ini video uji lip-sync untuk melihat apakah kita sudah memilih suara yang tepat untuk AI influencer ini!"
	lipSyncLineEN = "This is a test lip-sync video to see if we've selected the right voice for this AI influencer!"
)

func (b *browser) generateLipSync(path string, count int, voiceVersionID, sceneCheckID int64) (characterStudiesJSON, int) {
	b.e.t.Helper()
	var s characterStudiesJSON
	st := b.do("POST", path+"/studies", map[string]any{"source": "lip_sync", "count": count, "voiceVersionId": voiceVersionID, "sceneCheckId": sceneCheckID}, &s)
	return s, st
}

// An Editor runs the Step 05 lip-sync test: Studio speaks the test line in the Voice Version's language and animates a
// Scene still (or the master portrait) with it. The clip is a Character Study that plays on the Character page and that
// the Editor chooses as the lip-sync gate evidence. Both paid steps are Render Jobs of the Character Version.
func TestEditorRunsALipSyncStudyAndChoosesItAsEvidence(t *testing.T) {
	e, _ := newStudyEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	portrait := pngFile(t, 512, 640, 1)
	c, st := editor.createCharacter(brandID, "Nadia", "", "nadia.png", portrait)
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	path := versionPath(brandID, c.ID, 1)
	editor.setIdentity(brandID, c.ID, "woman", "she_her", "")
	voice, _ := editor.createVoice(brandID, "Nadia")
	indonesian, st := editor.lockVoiceVersion(brandID, voice.ID, "id-ID", "nadia-id.wav", wavFile(1))
	if st != http.StatusCreated {
		t.Fatalf("voice version: status %d, %s", st, editor.body)
	}
	english, _ := editor.lockVoiceVersion(brandID, voice.ID, "en", "nadia-en.wav", wavFile(2))
	if _, st := editor.createScene(brandID, "Kafe", "kafe.png", pngFile(t, 640, 480, 3)); st != http.StatusCreated {
		t.Fatalf("scene: status %d, %s", st, editor.body)
	}
	still := pngFile(t, 512, 640, 2)
	v, st := editor.recordCheck(brandID, c.ID, "scene_test", map[string]string{"sceneId": strconv.FormatInt(e.sceneID(brandID), 10)}, "kafe.png", still)
	if st != http.StatusCreated {
		t.Fatalf("scene test: status %d, %s", st, editor.body)
	}
	sceneCheck := v.Checks[0].ID

	// The estimate of one lip-sync Study is shown first: the Indonesian line's 104 characters at the fake US$0.08 per 1K,
	// and about 6.9 s of talking video (15 characters a second) at US$0.10 a second.
	before, _ := editor.studies(path)
	if before.LipSyncEstimateMicros == nil || *before.LipSyncEstimateMicros != 8_320+693_300 {
		t.Fatalf("lip-sync estimate %+v", before)
	}

	// A lip-sync Study needs a saved Voice Version with its ElevenLabs voice ID, of the same Brand, and a Scene still of
	// this draft (or none, for the master portrait).
	noID, _ := editor.importVoiceVersion(brandID, voice.ID, map[string]string{"language": "id"}, "lama.wav", wavFile(3))
	other := e.otherBrand(admin, "Brand Lain")
	outsider := e.joined(admin, other, "editor@lain.test", "editor")
	foreignVoice, _ := outsider.createVoice(other, "Lain")
	foreign, st := outsider.lockVoiceVersion(other, foreignVoice.ID, "id", "lain.wav", wavFile(4))
	if st != http.StatusCreated {
		t.Fatalf("another Brand's Voice Version: status %d", st)
	}
	for _, bad := range []struct {
		voice, check int64
		want         int
	}{{0, 0, http.StatusBadRequest}, {noID.ID, 0, http.StatusBadRequest}, {foreign.ID, 0, http.StatusNotFound}, {indonesian.ID, sceneCheck + 999, http.StatusNotFound}} {
		if _, st := editor.generateLipSync(path, 1, bad.voice, bad.check); st != bad.want {
			t.Errorf("voice %d, still %d: status %d, want %d", bad.voice, bad.check, st, bad.want)
		}
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id IS NOT NULL`); n != 0 {
		t.Fatalf("a refused request queued %d Render Jobs", n)
	}

	if _, st := editor.generateLipSync(path, 1, indonesian.ID, sceneCheck); st != http.StatusCreated {
		t.Fatalf("lip-sync from the Scene still: status %d, %s", st, editor.body)
	}
	if _, st := editor.generateLipSync(path, 1, english.ID, 0); st != http.StatusCreated {
		t.Fatalf("lip-sync from the master portrait: status %d, %s", st, editor.body)
	}
	studies := editor.awaitStudies(path, 2)
	en, id := studies[0], studies[1] // newest first
	for _, s := range studies {
		if s.Status != "succeeded" || s.Source != "lip_sync" || s.TemplateID != "step05.pilot" || s.TemplateVersion != 1 || s.SHA256 == "" ||
			s.Model != "ElevenLabs text-to-speech + HeyGen Avatar IV" || s.Chosen {
			t.Errorf("lip-sync study %+v", s)
		}
	}
	// The test line follows the Voice Version's language (id-ID speaks Indonesian), and the Study's cost is its speech and its talking video.
	if id.Prompt != lipSyncLineID || en.Prompt != lipSyncLineEN {
		t.Errorf("test lines %q and %q", id.Prompt, en.Prompt)
	}
	if id.EstimatedMicros != 8_320+693_300 || id.ActualMicros == nil || *id.ActualMicros != 8_320+680_000 {
		t.Errorf("Indonesian Study cost: estimate %d, actual %v", id.EstimatedMicros, id.ActualMicros)
	}
	// ElevenLabs was asked for the line with the Voice Version's voice and language; HeyGen was sent the chosen still.
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id = $1 AND step = 'voice' AND status = 'succeeded'
		AND input->>'text' = $2 AND input->>'language' = 'id' AND input->>'voice_id' = $3`, c.Versions[0].ID, lipSyncLineID, testVoiceID); n != 1 {
		t.Errorf("%d Indonesian voice jobs", n)
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id = $1 AND step = 'talking_video'
		AND input->'references'->0->>'sha256' = $2`, c.Versions[0].ID, sha(still)); n != 1 {
		t.Errorf("%d talking jobs animate the Scene still", n)
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id = $1 AND step = 'talking_video'
		AND input->'references'->0->>'sha256' = $2`, c.Versions[0].ID, sha(portrait)); n != 1 {
		t.Errorf("%d talking jobs animate the master portrait", n)
	}
	// Each paid step has its Cost Entry, attributed to the Brand and the Character Version, never to a Shot.
	if n := e.count(`SELECT count(*) FROM cost_entries WHERE character_version_id = $1 AND brand_id = $2 AND shot_id IS NULL AND actual_micros IS NOT NULL`,
		c.Versions[0].ID, brandID); n != 4 {
		t.Errorf("%d Cost Entries, want 4", n)
	}

	// The clip plays on the Character page.
	clip := fmt.Sprintf("%s/studies/%d/image", path, id.ID)
	if st := editor.characterBytes(clip, ""); st != http.StatusOK || sha(editor.raw) != id.SHA256 || editor.header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("clip: status %d, headers %v", st, editor.header)
	}
	if st := viewer.characterBytes(clip, ""); st != http.StatusForbidden {
		t.Errorf("Client Viewer plays a clip: status %d, want 403", st)
	}

	// Choosing it records it as the lip-sync gate evidence, as an uploaded clip would be.
	var chosen characterVersionJSON
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, id.ID), nil, &chosen); st != http.StatusOK {
		t.Fatalf("choose: status %d, %s", st, editor.body)
	}
	var evidence *characterCheckJSON
	for i, k := range chosen.Checks {
		if k.Check == "lip_sync" {
			evidence = &chosen.Checks[i]
		}
	}
	if evidence == nil || evidence.ContentType != "video/mp4" || evidence.Filename != fmt.Sprintf("study-%d.mp4", id.ID) {
		t.Fatalf("lip-sync evidence %+v", evidence)
	}
	if st := editor.characterBytes(fmt.Sprintf("%s/checks/%d/evidence", path, evidence.ID), ""); st != http.StatusOK || sha(editor.raw) != id.SHA256 {
		t.Fatalf("evidence: status %d", st)
	}
	if chosen.Master == nil || chosen.Master.SHA256 != sha(portrait) {
		t.Errorf("choosing a clip changed the master portrait: %+v", chosen.Master)
	}
	after, _ := editor.studies(path)
	for _, s := range after.Studies {
		if s.Chosen != (s.ID == id.ID) {
			t.Errorf("study %d chosen %v", s.ID, s.Chosen)
		}
	}
}

// When ElevenLabs refuses the test line there is no audio to animate: the clip is never sent to HeyGen, the Study fails
// at no cost and says why in Indonesian.
func TestALipSyncStudyWithoutAudioFailsAtNoCost(t *testing.T) {
	e, _ := newStudyEnvWith(t, &provider.Fake{Mode: provider.FakeReject})
	brandID, _, _, editor, _ := e.catalogWithEditor()
	c, _ := editor.createCharacter(brandID, "Nadia", "", "nadia.png", pngFile(t, 512, 640, 1))
	path := versionPath(brandID, c.ID, 1)
	voice, _ := editor.createVoice(brandID, "Nadia")
	vv, _ := editor.lockVoiceVersion(brandID, voice.ID, "en", "nadia.wav", wavFile(1))
	if _, st := editor.generateLipSync(path, 1, vv.ID, 0); st != http.StatusCreated {
		t.Fatalf("generate: status %d, %s", st, editor.body)
	}
	s := editor.awaitStudies(path, 1)[0]
	if s.Status != "failed" || s.FailureReason != "Suara kalimat uji gagal dibuat, jadi klip lip-sync tidak dibuat. Coba buat ulang nanti." ||
		s.ActualMicros == nil || *s.ActualMicros != 0 || s.SHA256 != "" {
		t.Fatalf("study %+v", s)
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id = $1 AND step = 'talking_video' AND status = 'cancelled'
		AND submitted_at IS NULL`, c.Versions[0].ID); n != 1 {
		t.Errorf("%d talking jobs cancelled before any submit, want 1", n)
	}
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, s.ID), nil, nil); st != http.StatusConflict {
		t.Errorf("choosing a failed Study: status %d, want 409", st)
	}
}

// When the test line's audio is uncertain (it may have been charged) the clip waits, never sent to HeyGen, and the Study
// says in Indonesian that an operator reconciles it first.
func TestALipSyncStudyWaitsForUncertainAudio(t *testing.T) {
	e, _ := newStudyEnvWith(t, &provider.Fake{Mode: provider.FakeAmbiguous})
	brandID, _, _, editor, _ := e.catalogWithEditor()
	c, _ := editor.createCharacter(brandID, "Nadia", "", "nadia.png", pngFile(t, 512, 640, 1))
	path := versionPath(brandID, c.ID, 1)
	voice, _ := editor.createVoice(brandID, "Nadia")
	vv, _ := editor.lockVoiceVersion(brandID, voice.ID, "en", "nadia.wav", wavFile(1))
	if _, st := editor.generateLipSync(path, 1, vv.ID, 0); st != http.StatusCreated {
		t.Fatalf("generate: status %d, %s", st, editor.body)
	}
	s := editor.awaitStudies(path, 1)[0]
	if s.Status != "failed" || s.FailureReason != "Hasil dari Provider belum pasti. Operator mencocokkannya dulu agar tidak dibayar dua kali; jangan buat ulang sekarang." {
		t.Fatalf("study %+v", s)
	}
	if n := e.count(`SELECT count(*) FROM render_jobs WHERE character_version_id = $1 AND step = 'talking_video' AND status = 'queued'`, c.Versions[0].ID); n != 1 {
		t.Errorf("%d talking jobs still waiting, want 1", n)
	}
}
