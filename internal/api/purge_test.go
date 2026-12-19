package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// Ticket #168: an Agency Admin Purges one Video Version. Everything is driven through the HTTP API over real PostgreSQL; the deleted files
// are checked through the Storage interface, never the directory.

type purgePreviewJSON struct {
	Name          string `json:"name"`
	PurgeState    string `json:"purgeState"`
	UnsentIntents int    `json:"unsentIntents"`
	Objects       []struct {
		Kind  string `json:"kind"`
		Count int    `json:"count"`
	} `json:"objects"`
}

func (p purgePreviewJSON) count(kind string) int {
	for _, o := range p.Objects {
		if o.Kind == kind {
			return o.Count
		}
	}
	return 0
}

func (b *browser) previewPurge(brandID, videoVersionID int64) (purgePreviewJSON, int) {
	b.e.t.Helper()
	var p purgePreviewJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/purge-preview", brandID, videoVersionID), nil, &p)
	return p, st
}

func (b *browser) purgeVideoVersion(brandID, videoVersionID int64, name string) int {
	b.e.t.Helper()
	return b.do("POST", fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/purge", brandID, videoVersionID), map[string]string{"name": name}, nil)
}

// stored says whether the Storage still holds the object.
func (e *env) stored(key string) bool {
	e.t.Helper()
	st, err := storage.NewFilesystem(e.files)
	if err != nil {
		e.t.Fatal(err)
	}
	defer st.Close()
	r, err := st.Open(context.Background(), key, 0, 1)
	if errors.Is(err, storage.ErrNotFound) {
		return false
	} else if err != nil {
		e.t.Fatal(err)
	}
	r.Close()
	return true
}

func (e *env) text(query string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(e.t.Context(), query, args...).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// ownTakes are the Takes the Video Version's manifest names that the other Video Version's manifest does not.
func ownTakes(vv, other videoVersionJSON) (own, shared []int64) {
	used := map[int64]bool{}
	for _, s := range other.Manifest.Shots {
		used[s.SelectedTakeID] = true
		if s.Audio.TakeID != nil {
			used[*s.Audio.TakeID] = true
		}
	}
	add := func(id int64) {
		if id == 0 || slices.Contains(own, id) || slices.Contains(shared, id) {
			return
		}
		if used[id] {
			shared = append(shared, id)
		} else {
			own = append(own, id)
		}
	}
	for _, s := range vv.Manifest.Shots {
		add(s.SelectedTakeID)
		if s.Audio.TakeID != nil {
			add(*s.Audio.TakeID)
		}
	}
	return own, shared
}

func (f *qcFixture) takeKey(id int64) string {
	return f.e.text(`SELECT uri FROM takes WHERE id = $1`, id)
}

// uniqueKey says whether no other Take holds the same bytes: Takes are stored under their checksum, so two of them can share an object.
func (f *qcFixture) uniqueKey(id int64) bool {
	return f.e.count(`SELECT count(*) FROM takes WHERE uri = $1 AND id <> $2`, f.takeKey(id), id) == 0
}

func TestOnlyAnAgencyAdminPurgesAndABrandOutOfSightIsNotFound(t *testing.T) {
	f := newQCFixture(t)
	vv := f.assembleVersion(f.vs[0])
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "editor")

	for name, who := range map[string]*browser{"Account Manager": f.manager, "Editor": f.other, "QC Reviewer": f.qc, "Client Viewer": f.viewer} {
		if _, st := who.previewPurge(f.brandID, vv.ID); st != http.StatusForbidden {
			t.Errorf("%s previews: status %d, want 403", name, st)
		}
		if st := who.purgeVideoVersion(f.brandID, vv.ID, "Video Version 1"); st != http.StatusForbidden {
			t.Errorf("%s purges: status %d, want 403", name, st)
		}
	}
	if _, st := stranger.previewPurge(f.brandID, vv.ID); st != http.StatusNotFound {
		t.Errorf("a person of another Brand previews: status %d, want 404", st)
	}
	if st := stranger.purgeVideoVersion(f.brandID, vv.ID, "Video Version 1"); st != http.StatusNotFound {
		t.Errorf("a person of another Brand purges: status %d, want 404", st)
	}
	if st := f.admin.purgeVideoVersion(f.brandID, 999999, "Video Version 1"); st != http.StatusNotFound {
		t.Errorf("an unknown Video Version: status %d, want 404", st)
	}
	if st := f.admin.purgeVideoVersion(other.ID, vv.ID, "Video Version 1"); st != http.StatusNotFound {
		t.Errorf("a Video Version of another Brand: status %d, want 404", st)
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE purge_state <> 'available'`); n != 0 {
		t.Fatalf("a refused Purge changed %d Video Versions", n)
	}

	// The Agency Admin holds no assignment on the Brand and still sees the preview.
	p, st := f.admin.previewPurge(f.brandID, vv.ID)
	if st != http.StatusOK || p.Name != "Video Version 1" || p.PurgeState != "available" || p.count("video_version") != 1 || p.count("take") == 0 {
		t.Fatalf("preview: status %d, %+v, %s", st, p, f.admin.body)
	}
	for _, name := range []string{"", "Video Version", "video version 1", " Video Version 1", "Video Version 2"} {
		if st := f.admin.purgeVideoVersion(f.brandID, vv.ID, name); st != http.StatusUnprocessableEntity || !strings.Contains(f.admin.body, "name_mismatch") {
			t.Errorf("name %q: status %d, %s, want 422 name_mismatch", name, st, f.admin.body)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE purge_state <> 'available'`); n != 0 {
		t.Fatalf("a mismatched name changed %d Video Versions", n)
	}
	if !f.e.stored(f.e.text(`SELECT uri FROM video_versions WHERE id = $1`, vv.ID)) {
		t.Fatal("a mismatched name deleted the file")
	}
}

func TestPurgingAVideoVersionDeletesItsFilesKeepsEveryRecordAndHoldsItsUnsentIntent(t *testing.T) {
	f := newPublishFixture(t) // no worker is started: the intent stays scheduled
	v0, v1 := f.vs[0], f.vs[1]
	intent := f.scheduled(v0)
	pkg := f.apiPackage(v0)
	vv0 := f.videoVersion(f.other, v0, f.video(f.other, v0.ID).Video.Versions[0].ID)
	vv1 := f.assembleVersion(v1)
	own, shared := ownTakes(vv0, vv1)
	if len(own) == 0 || len(shared) == 0 {
		t.Fatalf("the Variants should share some Takes and not others: own %v, shared %v", own, shared)
	}
	vvKey := f.e.text(`SELECT uri FROM video_versions WHERE id = $1`, vv0.ID)
	poster := f.e.text(`SELECT poster_uri FROM video_versions WHERE id = $1`, vv0.ID)
	keys := map[int64]string{}
	for _, id := range append(slices.Clone(own), shared...) {
		keys[id] = f.takeKey(id)
	}
	records := map[string]int{}
	for _, table := range []string{"cost_entries", "package_approvals", "publication_intents", "take_reviews", "takes", "video_versions", "video_version_reviews", "selected_takes"} {
		records[table] = f.e.count(`SELECT count(*) FROM ` + table)
	}
	auditBefore := f.e.count(`SELECT count(*) FROM audit_events`)

	p, st := f.admin.previewPurge(f.brandID, vv0.ID)
	if st != http.StatusOK || p.UnsentIntents != 1 || p.count("take") != len(own) {
		t.Fatalf("preview: status %d, %+v (want %d Takes, one unsent intent), %s", st, p, len(own), f.admin.body)
	}
	if st := f.admin.purgeVideoVersion(f.brandID, vv0.ID, p.Name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}

	// The files of the Video Version and of its own Takes are gone; what the other Variant still uses stays.
	if f.e.stored(vvKey) || (poster != "" && f.e.stored(poster)) {
		t.Error("the Video Version's file or poster is still stored")
	}
	for _, id := range own {
		if f.uniqueKey(id) && f.e.stored(keys[id]) {
			t.Errorf("own Take %d is still stored", id)
		}
	}
	for _, id := range shared {
		if !f.e.stored(keys[id]) {
			t.Errorf("Take %d, which the other Variant's Video Version uses, was deleted", id)
		}
		if got := f.e.text(`SELECT purge_state FROM takes WHERE id = $1`, id); got != "available" {
			t.Errorf("shared Take %d is %s", id, got)
		}
	}
	for _, id := range own {
		if got := f.e.text(`SELECT purge_state FROM takes WHERE id = $1`, id); got != "purged" {
			t.Errorf("own Take %d is %s", id, got)
		}
	}

	// The reference file and the Character both Variants use stay while one of them is not Purged.
	for _, table := range []string{"reference_files", "character_images", "voice_versions"} {
		if n := f.e.count(`SELECT count(*) FROM ` + table + ` WHERE purge_state <> 'available'`); n != 0 {
			t.Errorf("%s: %d rows Purged while the other Variant's Video Version uses them", table, n)
		}
	}

	// Every record stays, and the keys and checksums with them.
	for table, n := range records {
		if got := f.e.count(`SELECT count(*) FROM ` + table); got != n {
			t.Errorf("%s: %d rows after the Purge, %d before", table, got, n)
		}
	}
	if got := f.e.text(`SELECT uri FROM video_versions WHERE id = $1`, vv0.ID); got != vvKey {
		t.Errorf("the object key changed to %q", got)
	}
	if got := f.e.text(`SELECT checksum FROM video_versions WHERE id = $1`, vv0.ID); got != vv0.Checksum {
		t.Errorf("the checksum changed to %q", got)
	}

	// The page keeps the Video Version, labelled Purged with the date and the actor, and offers no poster.
	got := f.videoVersion(f.other, v0, vv0.ID)
	if got.PurgeState != "purged" || got.PurgedAt == "" || got.PurgedBy != adminEmail || got.PosterURL != "" || got.Checksum != vv0.Checksum {
		t.Errorf("the page after the Purge: %+v", got)
	}
	if other := f.videoVersion(f.other, v1, vv1.ID); other.PurgeState != "available" {
		t.Errorf("the other Variant's Video Version is %s", other.PurgeState)
	}

	// Play and download answer 410 with a reason; the other Variant still plays.
	base := fmt.Sprintf("/api/v1/brands/%d/video-versions/%d", f.brandID, vv0.ID)
	for _, suffix := range []string{"/stream", "/download", "/subtitles", "/poster"} {
		if st, body := f.get(f.other, base+suffix); st != http.StatusGone || !strings.Contains(string(body), "media_purged") {
			t.Errorf("%s: status %d, %s, want 410 media_purged", suffix, st, body)
		}
	}
	if st, _ := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/stream", f.brandID, vv1.ID)); st != http.StatusOK {
		t.Errorf("the other Variant's Video Version: status %d, want 200", st)
	}
	if st, body := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/takes/%d/stream", f.brandID, own[0])); st != http.StatusGone || !strings.Contains(string(body), "media_purged") {
		t.Errorf("a Purged Take: status %d, %s, want 410", st, body)
	}
	if st, _ := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/takes/%d/stream", f.brandID, shared[0])); st != http.StatusOK {
		t.Errorf("a Take another Video Version uses: status %d, want 200", st)
	}
	if st, body := f.get(f.manager, fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d/video", f.brandID, pkg.ID)); st != http.StatusGone || !strings.Contains(string(body), "media_purged") {
		t.Errorf("the package's video: status %d, %s, want 410", st, body)
	}

	// The unsent intent is held, and a Purged Video Version cannot be scheduled again.
	held := f.intent(intent.ID)
	if held.Status != "held" || !slices.Equal(held.reasons(), []string{"media_purged"}) {
		t.Errorf("the intent after the Purge: %s %v", held.Status, held.reasons())
	}
	if _, st := f.publisher.schedule(f.brandID, pkg.ID, "2026-12-16T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "video_version_purged") {
		t.Errorf("scheduling a Purged Video Version: status %d, %s", st, f.publisher.body)
	}

	// The Purge is audited with its scope, target and outcome; a second one is refused.
	if got := f.e.auditActions(f.brandID, "purge."); !slices.Equal(got, []string{"purge.started", "purge.completed"}) {
		t.Errorf("audit: %v", got)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'purge.completed' AND subject_type = 'video_version' AND subject_id = $1 AND actor_user_id = $2
		AND metadata->>'scope' = 'video_version' AND metadata->>'outcome' = 'purged' AND (metadata->>'objects')::int > 0`, vv0.ID, f.e.userID(adminEmail)); n != 1 {
		t.Errorf("the completed Purge is not audited with its scope, actor and object count: %d rows", n)
	}
	if f.e.count(`SELECT count(*) FROM audit_events`) <= auditBefore {
		t.Error("the Purge wrote no audit entry")
	}
	if st := f.admin.purgeVideoVersion(f.brandID, vv0.ID, p.Name); st != http.StatusConflict || !strings.Contains(f.admin.body, "already_purged") {
		t.Errorf("a second Purge: status %d, %s", st, f.admin.body)
	}
	if _, st := f.admin.previewPurge(f.brandID, vv0.ID); st != http.StatusConflict {
		t.Errorf("a preview of a Purged Video Version: status %d, want 409", st)
	}

	// The last Video Version that uses the shared Takes takes them with it.
	if st := f.admin.purgeVideoVersion(f.brandID, vv1.ID, "Video Version 1"); st != http.StatusOK {
		t.Fatalf("purge of the other: status %d, %s", st, f.admin.body)
	}
	for _, table := range []string{"reference_files", "character_images", "voice_versions"} {
		if n := f.e.count(`SELECT count(*) FROM ` + table + ` WHERE purge_state = 'purged'`); n == 0 {
			t.Errorf("%s: nothing Purged after the last Video Version using them was", table)
		}
	}
	for _, id := range shared {
		if got := f.e.text(`SELECT purge_state FROM takes WHERE id = $1`, id); got != "purged" {
			t.Errorf("shared Take %d is %s after both Video Versions were Purged", id, got)
		}
		if f.uniqueKey(id) && f.e.stored(keys[id]) {
			t.Errorf("shared Take %d is still stored after both Video Versions were Purged", id)
		}
	}
}

// deleteFailsOnce is a Storage whose next Delete fails once armed, the way a storage outage in the middle of a Purge would.
type deleteFailsOnce struct {
	storage.Storage
	armed atomic.Bool
}

func (s *deleteFailsOnce) Delete(ctx context.Context, key string) error {
	if s.armed.CompareAndSwap(true, false) {
		return errors.New("storage unavailable")
	}
	return s.Storage.Delete(ctx, key)
}

func TestAPurgeThatStopsMidwayIsFinishedByRunningItAgain(t *testing.T) {
	flaky := &deleteFailsOnce{}
	f := newQCFixture(t, func(c *api.Config) { flaky.Storage, c.Storage = c.Storage, flaky })
	vv := f.assembleVersion(f.vs[0])
	key := f.e.text(`SELECT uri FROM video_versions WHERE id = $1`, vv.ID)
	flaky.armed.Store(true)

	if st := f.admin.purgeVideoVersion(f.brandID, vv.ID, "Video Version 1"); st != http.StatusInternalServerError {
		t.Fatalf("a storage failure: status %d, %s, want 500", st, f.admin.body)
	}
	if got := f.e.text(`SELECT purge_state FROM video_versions WHERE id = $1`, vv.ID); got != "purge_pending" {
		t.Fatalf("the Video Version is %s after a failed Purge, want purge_pending", got)
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE purge_state = 'purged' AND purged_at IS NULL`) + f.e.count(`SELECT count(*) FROM takes WHERE purge_state = 'purged'`); n != 0 {
		t.Errorf("%d rows are Purged although a file remains", n)
	}
	// A Purge Pending Video Version is no longer offered for play, and the preview says it can be run again.
	if st, _ := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/stream", f.brandID, vv.ID)); st != http.StatusGone {
		t.Errorf("a Purge Pending Video Version streams: status %d, want 410", st)
	}
	if p, st := f.admin.previewPurge(f.brandID, vv.ID); st != http.StatusOK || p.PurgeState != "purge_pending" {
		t.Errorf("preview of a Purge Pending Video Version: status %d, %+v", st, p)
	}

	if st := f.admin.purgeVideoVersion(f.brandID, vv.ID, "Video Version 1"); st != http.StatusOK {
		t.Fatalf("the second run: status %d, %s", st, f.admin.body)
	}
	if got := f.e.text(`SELECT purge_state FROM video_versions WHERE id = $1`, vv.ID); got != "purged" {
		t.Errorf("the Video Version is %s after the second run", got)
	}
	if f.e.stored(key) {
		t.Error("the file is still stored after the second run")
	}
	if got := f.e.auditActions(f.brandID, "purge."); !slices.Equal(got, []string{"purge.started", "purge.started", "purge.completed"}) {
		t.Errorf("audit: %v", got)
	}
}
