package api_test

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// Ticket #309: a Brand Purge also deletes Character Studies, trait reference photos and music tracks. What is left in
// Storage is read from the files themselves, so a file no row records is seen too.

// filesUnder is every object stored under prefix.
func (e *env) filesUnder(prefix string) []string {
	e.t.Helper()
	var out []string
	err := fs.WalkDir(os.DirFS(e.files), ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasPrefix(path, prefix) {
			out = append(out, path)
		}
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func brandPrefix(brandID int64) string { return fmt.Sprintf("brands/%d/", brandID) }

// studied makes a draft Character with an identity, ready to generate Studies, and returns its version path.
func studied(b *browser, brandID int64, name string, seed int) (int64, string) {
	b.e.t.Helper()
	c, st := b.createCharacter(brandID, name, "", "p.png", pngFile(b.e.t, 512, 640, seed))
	if st != http.StatusCreated {
		b.e.t.Fatalf("Character: status %d, %s", st, b.body)
	}
	if _, st := b.setIdentity(brandID, c.ID, "woman", "she_her", "A portrait of an invented adult."); st != http.StatusOK {
		b.e.t.Fatalf("identity: status %d, %s", st, b.body)
	}
	return c.ID, versionPath(brandID, c.ID, 1)
}

func TestPurgingABrandDeletesStudiesReferencePhotosAndMusic(t *testing.T) {
	sent := make(chan traitsRequest, 4)
	claude := traitsServer(t, http.StatusOK, "A portrait of an invented adult.", sent)
	flaky := &deleteFailsOnce{}
	e, _, start := newIdleStudyEnv(t, &provider.Fake{}, func(c *api.Config) {
		c.Planner = &provider.Claude{APIKey: "test-key", BaseURL: claude.URL, HTTP: claude.Client()}
		flaky.Storage, c.Storage = c.Storage, flaky
	})
	start()
	brandID, _, admin, editor, _ := e.catalogWithEditor()
	name := e.text(`SELECT name FROM brands WHERE id = $1`, brandID)

	manager := e.joined(admin, brandID, "am@purge.test", "account_manager")

	// The Brand: an angle Study chosen as an image and as evidence, a lip-sync Study (clip and speech), a reference photo and a track.
	charID, path := studied(editor, brandID, "Nadia", 1)
	voice, _ := editor.createVoice(brandID, "Nadia")
	locked, st := editor.lockVoiceVersion(brandID, voice.ID, "id-ID", "n.wav", wavFile(1))
	if st != http.StatusCreated {
		t.Fatalf("voice version: status %d, %s", st, editor.body)
	}
	if _, st := editor.generateStudies(path, "side_profile", 1); st != http.StatusCreated {
		t.Fatalf("generate: status %d, %s", st, editor.body)
	}
	angle := editor.awaitStudies(path, 1)[0]
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, angle.ID), nil, nil); st != http.StatusOK {
		t.Fatalf("choose: status %d, %s", st, editor.body)
	}
	if _, st := editor.generateLipSync(path, 1, locked.ID, 0); st != http.StatusCreated {
		t.Fatalf("lip-sync: status %d, %s", st, editor.body)
	}
	editor.awaitStudies(path, 2)
	if st := editor.uploadForm(path+"/studies/traits", map[string]string{"licenseNote": licenseNote}, "ref.png", pngFile(t, 600, 800, 7), nil); st != http.StatusCreated {
		t.Fatalf("traits: status %d, %s", st, editor.body)
	}
	if _, st := manager.addMusic(brandID, musicFields("Lisensi fiktif 1", -24*time.Hour, 24*time.Hour), "m.wav", wavFile(9)); st != http.StatusCreated {
		t.Fatalf("music: status %d, %s", st, admin.body)
	}

	// Another Brand and the Agency have the same kinds of file.
	other := e.otherBrand(admin, "Brand Lain")
	outsider := e.joined(admin, other, "editor@lain.test", "editor")
	_, otherPath := studied(outsider, other, "Sari", 2)
	outsider.generateStudies(otherPath, "description", 1)
	outsider.awaitStudies(otherPath, 1)
	otherManager := e.joined(admin, other, "am@lain.test", "account_manager")
	if _, st := otherManager.addMusic(other, musicFields("Lisensi fiktif 2", -24*time.Hour, 24*time.Hour), "m.wav", wavFile(9)); st != http.StatusCreated {
		t.Fatalf("other music: status %d, %s", st, admin.body)
	}
	agency, st := admin.createCharacterAt("/api/v1/agency/characters", "Raka", "", "raka.png", pngFile(t, 512, 640, 3))
	if st != http.StatusCreated {
		t.Fatalf("Agency Character: status %d, %s", st, admin.body)
	}
	agencyPath := agencyVersionPath(agency.ID)
	admin.do("PUT", agencyPath, map[string]string{"subject": "man", "pronouns": "he_him", "physicalDescription": "A portrait of a man."}, nil)
	admin.generateStudies(agencyPath, "description", 1)
	admin.awaitStudies(agencyPath, 1)

	mine, theirs, ours := e.filesUnder(brandPrefix(brandID)), e.filesUnder(brandPrefix(other)), e.filesUnder("agency/")
	if !slices.ContainsFunc(mine, func(k string) bool { return strings.Contains(k, "study-audio-") }) || len(theirs) == 0 || len(ours) == 0 {
		t.Fatalf("fixture: Brand %v, other %v, Agency %v", mine, theirs, ours)
	}
	rows := e.count(`SELECT count(*) FROM character_studies`) + e.count(`SELECT count(*) FROM brand_music_tracks`)

	p, st := admin.previewBrandPurge(brandID)
	if st != http.StatusOK || p.count("character_study") != 3 || p.count("music_track") != 1 {
		t.Fatalf("preview: status %d, %+v, %s", st, p, admin.body)
	}
	flaky.armed.Store(true)
	if st := admin.purgeBrand(brandID, name); st != http.StatusInternalServerError {
		t.Fatalf("a storage failure: status %d, %s, want 500", st, admin.body)
	}
	if st := admin.purgeBrand(brandID, name); st != http.StatusOK {
		t.Fatalf("second run: status %d, %s", st, admin.body)
	}

	if left := e.filesUnder(brandPrefix(brandID)); len(left) != 0 {
		t.Errorf("left in Storage: %v", left)
	}
	if got := e.filesUnder(brandPrefix(other)); !slices.Equal(got, theirs) {
		t.Errorf("the other Brand's files: %v, want %v", got, theirs)
	}
	if got := e.filesUnder("agency/"); !slices.Equal(got, ours) {
		t.Errorf("the Agency's files: %v, want %v", got, ours)
	}
	if n := e.count(`SELECT count(*) FROM character_studies`) + e.count(`SELECT count(*) FROM brand_music_tracks`); n != rows {
		t.Errorf("%d rows after the Purge, %d before", n, rows)
	}
	if n := e.count(`SELECT count(*) FROM character_studies WHERE brand_id IS DISTINCT FROM $1 AND purge_state <> 'available'`, brandID) +
		e.count(`SELECT count(*) FROM brand_music_tracks WHERE brand_id <> $1 AND purge_state <> 'available'`, brandID); n != 0 {
		t.Errorf("%d rows of others were Purged", n)
	}
	// The Study chosen as an angle, the image and the evidence made from it share one object: all are Purged.
	if n := e.count(`SELECT count(*) FROM character_images WHERE sha256 = $1 AND purge_state = 'purged'`, angle.SHA256) +
		e.count(`SELECT count(*) FROM character_checks WHERE sha256 = $1 AND purge_state = 'purged'`, angle.SHA256); n != 2 {
		t.Errorf("%d Purged images and evidence of the chosen Study, want 2", n)
	}

	// Purged files are listed as Purged and are neither served nor chosen.
	list, _ := editor.studies(path)
	for _, s := range list.Studies {
		if s.PurgeState != "purged" {
			t.Errorf("study %d (%s) lists as %q", s.ID, s.Source, s.PurgeState)
		}
	}
	if st := editor.characterBytes(fmt.Sprintf("%s/studies/%d/image", path, angle.ID), ""); st != http.StatusGone {
		t.Errorf("image of a Purged Study: status %d, want 410", st)
	}
	if st := editor.do("POST", versionPath(brandID, charID, 1)+"/studies/"+strconv.FormatInt(angle.ID, 10)+"/choose", nil, nil); st != http.StatusGone {
		t.Errorf("choose a Purged Study: status %d, %s, want 410", st, editor.body)
	}
	var music struct{ Tracks []musicTrackJSON }
	editor.do("GET", musicPath(brandID), nil, &music)
	if len(music.Tracks) != 1 || music.Tracks[0].PurgeState != "purged" {
		t.Errorf("tracks after the Purge: %+v", music.Tracks)
	}
	if st := admin.purgeBrand(brandID, name); st != http.StatusConflict {
		t.Errorf("a third run: status %d, %s, want 409", st, admin.body)
	}
}

// A Study job still running when the Brand is Purged ends after it: the next Purge deletes what it made.
func TestAStudyThatFinishesAfterABrandPurgeIsPurgedByTheNextOne(t *testing.T) {
	e, _, start := newIdleStudyEnv(t, &provider.Fake{})
	brandID, _, admin, editor, _ := e.catalogWithEditor()
	name := e.text(`SELECT name FROM brands WHERE id = $1`, brandID)
	_, path := studied(editor, brandID, "Nadia", 1)
	voice, _ := editor.createVoice(brandID, "Nadia")
	locked, _ := editor.lockVoiceVersion(brandID, voice.ID, "id-ID", "n.wav", wavFile(1))
	if _, st := editor.generateLipSync(path, 1, locked.ID, 0); st != http.StatusCreated {
		t.Fatalf("lip-sync: status %d, %s", st, editor.body)
	}
	if _, st := editor.generateStudies(path, "description", 1); st != http.StatusCreated {
		t.Fatalf("generate: status %d, %s", st, editor.body)
	}
	if st := admin.purgeBrand(brandID, name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, admin.body)
	}
	start()
	editor.awaitStudies(path, 2)
	if len(e.filesUnder(brandPrefix(brandID))) == 0 {
		t.Fatal("the late jobs made no file: the test proves nothing")
	}
	if st := admin.purgeBrand(brandID, name); st != http.StatusOK {
		t.Fatalf("second purge: status %d, %s", st, admin.body)
	}
	if left := e.filesUnder(brandPrefix(brandID)); len(left) != 0 {
		t.Errorf("left in Storage: %v", left)
	}
}

// A Brand past retention that holds only a music track is listed, and no longer once Purged.
func TestTheRetentionEndedListCountsMusicAndStudies(t *testing.T) {
	e, _, start := newIdleStudyEnv(t, &provider.Fake{})
	start()
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	c := admin.createClient("Kopi Fiktif")
	if st := admin.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", c.ID), map[string]any{"contractEndDate": "2020-01-01", "retentionMonths": 1}, nil); st != http.StatusOK {
		t.Fatalf("retention: status %d, %s", st, admin.body)
	}
	br := admin.createBrand(c.ID, "Merek Musik")
	manager := e.joined(admin, br.ID, "am@musik.test", "account_manager")
	if _, st := manager.addMusic(br.ID, musicFields("Lisensi fiktif", -24*time.Hour, 24*time.Hour), "m.wav", wavFile(9)); st != http.StatusCreated {
		t.Fatalf("music: status %d, %s", st, manager.body)
	}
	if r, _ := admin.purgeReady(); len(r.Brands) != 1 || r.Brands[0].BrandID != br.ID {
		t.Fatalf("listed %+v, want the Brand", r.Brands)
	}
	if st := admin.purgeBrand(br.ID, br.Name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, admin.body)
	}
	if r, _ := admin.purgeReady(); len(r.Brands) != 0 {
		t.Errorf("listed after the Purge: %+v", r.Brands)
	}
}
