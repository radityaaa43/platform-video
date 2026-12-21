package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/api"
)

// Ticket #171: an Agency Admin Purges a whole Brand. Driven through the HTTP API over real PostgreSQL; deleted files are checked
// through the Storage interface.

func (b *browser) previewBrandPurge(brandID int64) (purgePreviewJSON, int) {
	b.e.t.Helper()
	var p purgePreviewJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/purge-preview", brandID), nil, &p)
	return p, st
}

func (b *browser) purgeBrand(brandID int64, name string) int {
	b.e.t.Helper()
	return b.do("POST", fmt.Sprintf("/api/v1/brands/%d/purge", brandID), map[string]string{"name": name}, nil)
}

// brandMedia gives the Brand a Character with a Gate check file, a Voice with a saved version, and the Agency one of each.
// It returns the Brand's own object keys and the Agency's.
func (f *publishFixture) brandMedia() (brandKeys, agencyKeys []string) {
	f.e.t.Helper()
	t := f.e.t
	char, st := f.other.createCharacter(f.brandID, "Purge Tester", "", "p.png", pngFile(t, 512, 512, 41))
	if st != http.StatusCreated {
		t.Fatalf("Brand Character: status %d, %s", st, f.other.body)
	}
	if _, st := f.other.recordCheck(f.brandID, char.ID, "skin_texture", nil, "skin.png", pngFile(t, 400, 400, 42)); st != http.StatusOK && st != http.StatusCreated {
		t.Fatalf("Gate check: status %d, %s", st, f.other.body)
	}
	voice, _ := f.other.createVoice(f.brandID, "Purge Voice")
	if _, st := f.other.lockVoiceVersion(f.brandID, voice.ID, "id-ID", "v.wav", wavFile(43)); st != http.StatusCreated {
		t.Fatalf("Brand Voice version: status %d, %s", st, f.other.body)
	}
	if _, st := f.admin.createCharacterAt("/api/v1/agency/characters", "Agency Purge Face", "", "a.png", pngFile(t, 300, 300, 44)); st != http.StatusCreated {
		t.Fatalf("Agency Character: status %d, %s", st, f.admin.body)
	}
	av, _ := f.admin.createVoiceAt("/api/v1/agency/voices", "Agency Purge Voice")
	data := wavFile(45)
	key := f.e.seedObject("agency/voices/"+sha(data), data)
	f.e.exec(`INSERT INTO voice_versions (brand_id, voice_id, version, language, object_key, original_filename, content_type, size_bytes, sha256, created_by)
		VALUES (NULL, $1, 1, 'id-ID', $2, 'a.wav', 'audio/wave', $3, $4, (SELECT id FROM users LIMIT 1))`, av.ID, key, len(data), sha(data))

	own := func(brand string) []string {
		return f.e.keysOf(`SELECT k FROM (
			SELECT unnest(ARRAY[uri, subtitles_uri, poster_uri, srt_uri]) k FROM video_versions WHERE ` + brand + `
			UNION ALL SELECT unnest(ARRAY[uri, poster_uri]) FROM takes WHERE ` + brand + `
			UNION ALL SELECT object_key FROM reference_files WHERE ` + brand + ` UNION ALL SELECT object_key FROM scene_versions WHERE ` + brand + `
			UNION ALL SELECT object_key FROM voice_versions WHERE ` + brand + ` UNION ALL SELECT object_key FROM character_images WHERE ` + brand + `
			UNION ALL SELECT object_key FROM character_checks WHERE ` + brand + `) m WHERE k <> '' ORDER BY k`)
	}
	return slices.Compact(own(fmt.Sprintf("brand_id = %d", f.brandID))), slices.Compact(own("brand_id IS NULL"))
}

func TestOnlyAnAgencyAdminPurgesABrandAndNeedsItsExactName(t *testing.T) {
	f := newQCFixture(t)
	f.assembleVersion(f.vs[0])
	name := f.e.text(`SELECT name FROM brands WHERE id = $1`, f.brandID)
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "editor")

	for who, b := range map[string]*browser{"Account Manager": f.manager, "Editor": f.other, "QC Reviewer": f.qc, "Client Viewer": f.viewer} {
		if _, st := b.previewBrandPurge(f.brandID); st != http.StatusForbidden {
			t.Errorf("%s previews: status %d, want 403", who, st)
		}
		if st := b.purgeBrand(f.brandID, name); st != http.StatusForbidden {
			t.Errorf("%s purges: status %d, want 403", who, st)
		}
	}
	if _, st := stranger.previewBrandPurge(f.brandID); st != http.StatusNotFound {
		t.Errorf("a person of another Brand previews: status %d, want 404", st)
	}
	if st := stranger.purgeBrand(f.brandID, name); st != http.StatusNotFound {
		t.Errorf("a person of another Brand purges: status %d, want 404", st)
	}
	if st := f.admin.purgeBrand(999999, name); st != http.StatusNotFound {
		t.Errorf("an unknown Brand: status %d, want 404", st)
	}
	// The Agency Admin holds no assignment on the Brand and still previews it.
	p, st := f.admin.previewBrandPurge(f.brandID)
	if st != http.StatusOK || p.Name != name || p.PurgeState != "available" || p.count("video_version") != 1 || p.count("take") == 0 {
		t.Fatalf("preview: status %d, %+v, %s", st, p, f.admin.body)
	}
	for _, typed := range []string{"", strings.ToLower(name), " " + name, name + " ", "Teh Pagi"} {
		if st := f.admin.purgeBrand(f.brandID, typed); st != http.StatusUnprocessableEntity || !strings.Contains(f.admin.body, "name_mismatch") {
			t.Errorf("name %q: status %d, %s, want 422 name_mismatch", typed, st, f.admin.body)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM takes WHERE purge_state <> 'available'`); n != 0 {
		t.Fatalf("refused Purges changed %d Takes", n)
	}
}

func TestPurgingABrandDeletesEveryItsFilesKeepsAgencyAssetsAndEveryRecord(t *testing.T) {
	f := newPublishFixture(t) // no worker is started: the intent stays scheduled
	intent := f.scheduled(f.vs[0])
	vv := f.videoVersion(f.other, f.vs[0], f.video(f.other, f.vs[0].ID).Video.Versions[0].ID)
	brandKeys, agencyKeys := f.brandMedia()
	if len(brandKeys) == 0 || len(agencyKeys) == 0 {
		t.Fatalf("the fixture has %d Brand files and %d Agency files", len(brandKeys), len(agencyKeys))
	}
	name := f.e.text(`SELECT name FROM brands WHERE id = $1`, f.brandID)
	records := map[string]int{}
	tables := []string{"video_versions", "takes", "reference_files", "scene_versions", "voice_versions", "character_images", "character_checks", "cost_entries", "publication_intents", "package_approvals"}
	for _, table := range tables {
		records[table] = f.e.count(`SELECT count(*) FROM ` + table)
	}

	p, st := f.admin.previewBrandPurge(f.brandID)
	if st != http.StatusOK || p.UnsentIntents != 1 || p.count("video_version") == 0 || p.count("character_check") == 0 || p.count("voice_version") == 0 {
		t.Fatalf("preview: status %d, %+v, %s", st, p, f.admin.body)
	}
	if st := f.admin.purgeBrand(f.brandID, name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}

	// Every file of the Brand is gone from Storage; the Agency's Characters and Voices keep theirs and stay Available.
	for _, k := range brandKeys {
		if f.e.stored(k) {
			t.Errorf("%s is still stored", k)
		}
	}
	for _, k := range agencyKeys {
		if !f.e.stored(k) {
			t.Errorf("the Agency's %s was deleted", k)
		}
	}
	for _, table := range []string{"video_versions", "takes", "reference_files", "scene_versions", "voice_versions", "character_images"} {
		if n := f.e.count(`SELECT count(*) FROM `+table+` WHERE brand_id = $1 AND purge_state <> 'purged'`, f.brandID); n != 0 {
			t.Errorf("%s: %d rows of the Brand are not Purged", table, n)
		}
	}
	for _, table := range []string{"video_versions", "takes", "reference_files", "scene_versions", "voice_versions", "character_images", "character_checks"} {
		if n := f.e.count(`SELECT count(*) FROM ` + table + ` WHERE brand_id IS NULL AND purge_state <> 'available'`); n != 0 {
			t.Errorf("%s: %d Agency rows were Purged", table, n)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM character_checks WHERE brand_id = $1 AND object_key IS NOT NULL AND purge_state <> 'purged'`, f.brandID); n != 0 {
		t.Errorf("%d evidence files of the Brand are not Purged", n)
	}
	for table, n := range records {
		if got := f.e.count(`SELECT count(*) FROM ` + table); got != n {
			t.Errorf("%s: %d rows after the Purge, %d before", table, got, n)
		}
	}

	// Purged media is gone from play and download, and the Video Version shows as Purged.
	if got := f.videoVersion(f.other, f.vs[0], vv.ID); got.PurgeState != "purged" || got.PurgedBy != adminEmail {
		t.Errorf("the Video Version after the Purge: %+v", got)
	}
	if st, _ := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/stream", f.brandID, vv.ID)); st != http.StatusGone {
		t.Errorf("stream: status %d, want 410", st)
	}
	if held := f.intent(intent.ID); held.Status != "held" || !slices.Equal(held.reasons(), []string{"media_purged"}) {
		t.Errorf("the intent after the Purge: %s %v", held.Status, held.reasons())
	}

	// Every media item of the Brand lists as Purged and cannot be previewed; the Agency's Characters and Voices list as Available.
	skuID := f.e.count(`SELECT sku_id FROM reference_files LIMIT 1`)
	for _, path := range []string{"/characters", "/voices", "/scenes", fmt.Sprintf("/skus/%d/references", skuID)} {
		st, body := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d%s", f.brandID, path))
		if st != http.StatusOK || strings.Count(string(body), `"purgeState":"purged"`) == 0 || strings.Count(string(body), `"purgeState":"available"`) != 0 && !strings.Contains(path, "characters") {
			t.Errorf("%s after the Purge: status %d, %s", path, st, body)
		}
	}
	for _, path := range []string{"/api/v1/agency/characters", "/api/v1/agency/voices"} {
		if st, body := f.get(f.admin, path); st != http.StatusOK || strings.Contains(string(body), "purged") {
			t.Errorf("%s after the Purge: status %d, %s", path, st, body)
		}
	}

	// One audit entry records the scope and the count of objects removed.
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'purge.completed' AND subject_type = 'brand' AND subject_id = $1 AND actor_user_id = $2
		AND metadata->>'scope' = 'brand' AND metadata->>'outcome' = 'purged' AND (metadata->>'objects')::int = $3`, f.brandID, f.e.userID(adminEmail), len(brandKeys)); n != 1 {
		t.Errorf("the completed Purge is not audited with its scope and object count: %d rows", n)
	}
	if st := f.admin.purgeBrand(f.brandID, name); st != http.StatusConflict || !strings.Contains(f.admin.body, "already_purged") {
		t.Errorf("a second Purge: status %d, %s, want 409 already_purged", st, f.admin.body)
	}
}

func TestABrandPurgeThatStopsMidwayIsFinishedByRunningItAgain(t *testing.T) {
	flaky := &deleteFailsOnce{}
	f := newQCFixture(t, func(c *api.Config) { flaky.Storage, c.Storage = c.Storage, flaky })
	f.assembleVersion(f.vs[0])
	name := f.e.text(`SELECT name FROM brands WHERE id = $1`, f.brandID)
	flaky.armed.Store(true)

	if st := f.admin.purgeBrand(f.brandID, name); st != http.StatusInternalServerError {
		t.Fatalf("a storage failure: status %d, %s, want 500", st, f.admin.body)
	}
	if n := f.e.count(`SELECT count(*) FROM takes WHERE purge_state = 'purged'`) + f.e.count(`SELECT count(*) FROM video_versions WHERE purge_state = 'purged'`); n != 0 {
		t.Errorf("%d rows are Purged although a file remains", n)
	}
	if p, st := f.admin.previewBrandPurge(f.brandID); st != http.StatusOK || p.PurgeState != "purge_pending" {
		t.Errorf("preview after the failure: status %d, %+v", st, p)
	}
	if st := f.admin.purgeBrand(f.brandID, name); st != http.StatusOK {
		t.Fatalf("the second run: status %d, %s", st, f.admin.body)
	}
	if n := f.e.count(`SELECT count(*) FROM takes WHERE purge_state <> 'purged'`) + f.e.count(`SELECT count(*) FROM video_versions WHERE purge_state <> 'purged'`); n != 0 {
		t.Errorf("%d rows are not Purged after the second run", n)
	}
	if got := f.e.auditActions(f.brandID, "purge."); !slices.Equal(got, []string{"purge.started", "purge.started", "purge.completed"}) {
		t.Errorf("audit: %v", got)
	}
}
