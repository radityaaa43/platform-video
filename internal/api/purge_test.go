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
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// Ticket #168: an Agency Admin Purges one Video Version. Everything is driven through the HTTP API over real PostgreSQL; the deleted files
// are checked through the Storage interface, never the directory.

type purgePreviewJSON struct {
	Name          string `json:"name"`
	PurgeState    string `json:"purgeState"`
	UnsentIntents int    `json:"unsentIntents"`
	LivePosts     []struct {
		IntentID    int64  `json:"intentId"`
		Channel     string `json:"channel"`
		Handle      string `json:"handle"`
		PublishedAt string `json:"publishedAt"`
		Takedown    *struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"takedownTask"`
	} `json:"livePosts"`
	Objects []struct {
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

func (e *env) keysOf(query string) []string {
	e.t.Helper()
	rows, err := e.pool.Query(e.t.Context(), query)
	if err != nil {
		e.t.Fatal(err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	return keys
}

func (e *env) text(query string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(e.t.Context(), query, args...).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// manifestTakes are the Takes the Video Version's manifest names.
func manifestTakes(vv videoVersionJSON) (ids []int64) {
	for _, s := range vv.Manifest.Shots {
		ids = append(ids, s.SelectedTakeID)
		if s.Audio.TakeID != nil {
			ids = append(ids, *s.Audio.TakeID)
		}
	}
	return ids
}

// storedKeys are the object keys of every media row of the database that Storage still holds.
func (e *env) storedKeys() (keys []string) {
	e.t.Helper()
	rows, err := e.pool.Query(e.t.Context(), `SELECT DISTINCT k FROM (
		SELECT unnest(ARRAY[uri, subtitles_uri, poster_uri, srt_uri]) k FROM video_versions UNION ALL SELECT unnest(ARRAY[uri, poster_uri]) FROM takes
		UNION ALL SELECT object_key FROM reference_files UNION ALL SELECT object_key FROM scene_versions
		UNION ALL SELECT object_key FROM voice_versions UNION ALL SELECT object_key FROM character_images) m WHERE k <> '' ORDER BY k`)
	if err != nil {
		e.t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		e.t.Fatal(err)
	}
	for _, k := range all {
		if e.stored(k) {
			keys = append(keys, k)
		}
	}
	return keys
}

// onlyVideoVersionsPurged fails when a Purge touched anything but Video Versions: the other media rows stay Available.
func (e *env) onlyVideoVersionsPurged() {
	e.t.Helper()
	for _, table := range []string{"takes", "reference_files", "scene_versions", "voice_versions", "character_images"} {
		if n := e.count(`SELECT count(*) FROM ` + table + ` WHERE purge_state <> 'available'`); n != 0 {
			e.t.Errorf("%s: %d rows Purged or Pending by a Video Version Purge", table, n)
		}
	}
}

func (f *qcFixture) takeKey(id int64) string {
	return f.e.text(`SELECT uri FROM takes WHERE id = $1`, id)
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
	if st != http.StatusOK || p.Name != "Video Version 1" || p.PurgeState != "available" || len(p.Objects) != 1 || p.count("video_version") != 1 {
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
	takes := manifestTakes(vv0)
	if len(takes) == 0 {
		t.Fatal("the Video Version names no Takes")
	}
	vvKeys := f.e.text(`SELECT concat_ws(',', uri, NULLIF(subtitles_uri, ''), NULLIF(poster_uri, ''), NULLIF(srt_uri, '')) FROM video_versions WHERE id = $1`, vv0.ID)
	vvKey := f.e.text(`SELECT uri FROM video_versions WHERE id = $1`, vv0.ID)
	kept := slices.DeleteFunc(f.e.storedKeys(), func(k string) bool { return strings.Contains(","+vvKeys+",", ","+k+",") })
	if len(kept) == 0 {
		t.Fatal("no Take or asset file is stored")
	}
	records := map[string]int{}
	for _, table := range []string{"cost_entries", "package_approvals", "publication_intents", "take_reviews", "takes", "video_versions", "video_version_reviews", "selected_takes"} {
		records[table] = f.e.count(`SELECT count(*) FROM ` + table)
	}
	auditBefore := f.e.count(`SELECT count(*) FROM audit_events`)

	p, st := f.admin.previewPurge(f.brandID, vv0.ID)
	if st != http.StatusOK || p.UnsentIntents != 1 || len(p.Objects) != 1 {
		t.Fatalf("preview: status %d, %+v (want only the Video Version and one unsent intent), %s", st, p, f.admin.body)
	}
	if st := f.admin.purgeVideoVersion(f.brandID, vv0.ID, p.Name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}

	// Only the Video Version's own file goes: every Take and asset file stays stored and Available, for the next Campaign.
	if f.e.stored(vvKey) {
		t.Error("the Video Version's file is still stored")
	}
	for _, k := range kept {
		if !f.e.stored(k) {
			t.Errorf("%s was deleted by a Video Version Purge", k)
		}
	}
	f.e.onlyVideoVersionsPurged()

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
	if st, _ := f.get(f.other, fmt.Sprintf("/api/v1/brands/%d/takes/%d/stream", f.brandID, takes[0])); st != http.StatusOK {
		t.Errorf("a Take of a Purged Video Version: status %d, want 200", st)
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

	// Purging the other Video Version as well still leaves every Take and asset.
	if st := f.admin.purgeVideoVersion(f.brandID, vv1.ID, "Video Version 1"); st != http.StatusOK {
		t.Fatalf("purge of the other: status %d, %s", st, f.admin.body)
	}
	f.e.onlyVideoVersionsPurged()
}

func TestAVideoVersionPurgeLeavesItsTakesAndSKUReferenceFilesStored(t *testing.T) {
	f := newQCFixture(t)
	vv := f.assembleVersion(f.vs[0]) // the only Video Version
	keys := map[string][]string{
		"takes":           f.e.keysOf(`SELECT uri FROM takes WHERE purge_state = 'available' AND uri <> ''`),
		"reference_files": f.e.keysOf(`SELECT object_key FROM reference_files`),
	}
	for table, ks := range keys {
		if len(ks) == 0 {
			t.Fatalf("the fixture has no %s", table)
		}
	}
	if st := f.admin.purgeVideoVersion(f.brandID, vv.ID, "Video Version 1"); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}
	for table, ks := range keys {
		for _, k := range ks {
			if !f.e.stored(k) {
				t.Errorf("a file of %s was deleted with the only Video Version using it", table)
			}
		}
	}
	f.e.onlyVideoVersionsPurged()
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

func (b *browser) openPurgeTakedown(brandID, intentID int64) int {
	b.e.t.Helper()
	return b.do("POST", fmt.Sprintf("/api/v1/brands/%d/publication-intents/%d/takedown-tasks", brandID, intentID), nil, nil)
}

// Ticket #169: a live Post never blocks a Purge, but the preview lists it and the Agency Admin may open a Takedown Task for it.
func TestThePurgePreviewListsLivePostsAndAnAdminOpensATakedownTaskForOne(t *testing.T) {
	f := newPublishFixture(t)
	v0 := f.vs[0]
	i := f.scheduled(v0)
	vv0 := f.videoVersion(f.other, v0, f.video(f.other, v0.ID).Video.Versions[0].ID)
	if p, st := f.admin.previewPurge(f.brandID, vv0.ID); st != http.StatusOK || len(p.LivePosts) != 0 {
		t.Fatalf("before the Post is live: status %d, %+v", st, p.LivePosts)
	}
	f.startWorker()
	f.waitFor(i.ID, "published")
	p, st := f.admin.previewPurge(f.brandID, vv0.ID)
	if st != http.StatusOK || len(p.LivePosts) != 1 {
		t.Fatalf("preview: status %d, %s", st, f.admin.body)
	}
	post := p.LivePosts[0]
	at, err := time.Parse(time.RFC3339, post.PublishedAt)
	if err != nil || !at.Equal(sendTime) {
		t.Errorf("published at %q (%v), want %s", post.PublishedAt, err, sendTime)
	}
	if post.IntentID != i.ID || post.Channel != "instagram" || post.Handle != f.account.Handle || post.Takedown != nil {
		t.Fatalf("the live Post: %+v, want intent %d on instagram %s", post, i.ID, f.account.Handle)
	}
	// Only an Agency Admin opens it, and only for a Brand it can see.
	if st := f.publisher.openPurgeTakedown(f.brandID, i.ID); st != http.StatusForbidden {
		t.Errorf("a Publisher opens it: status %d, want 403", st)
	}
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "publisher")
	if st := stranger.openPurgeTakedown(f.brandID, i.ID); st != http.StatusNotFound {
		t.Errorf("a person of another Brand opens it: status %d, want 404", st)
	}
	if st := f.admin.openPurgeTakedown(f.brandID, 999999); st != http.StatusNotFound {
		t.Errorf("an unknown intent: status %d, want 404", st)
	}
	if st := f.admin.openPurgeTakedown(f.brandID, i.ID); st != http.StatusCreated {
		t.Fatalf("open: status %d, %s", st, f.admin.body)
	}
	if st := f.admin.openPurgeTakedown(f.brandID, i.ID); st != http.StatusConflict {
		t.Errorf("opened twice: status %d, want 409", st)
	}
	// The task is the existing one: the Publisher sees it on the intent and the preview shows it instead of the action.
	got := f.intent(i.ID)
	if len(got.Takedowns) != 1 || got.Takedowns[0].Status != "open" || !slices.Contains(got.Takedowns[0].Reasons, "media_purged") || got.Status != "published" {
		t.Fatalf("the intent after: %+v, status %s", got.Takedowns, got.Status)
	}
	if p, _ := f.admin.previewPurge(f.brandID, vv0.ID); len(p.LivePosts) != 1 || p.LivePosts[0].Takedown == nil || p.LivePosts[0].Takedown.ID != got.Takedowns[0].ID || p.LivePosts[0].Takedown.Status != "open" {
		t.Errorf("preview after: %+v", p.LivePosts)
	}
	if a := f.e.auditActions(f.brandID, "takedown_task.created"); len(a) != 1 {
		t.Errorf("opening is audited: %v", a)
	}
	// A Takedown Task, opened or not, never blocks the Purge, and the Post stays live.
	if st := f.admin.purgeVideoVersion(f.brandID, vv0.ID, p.Name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}
	if got := f.intent(i.ID); got.Status != "published" || len(got.Takedowns) != 1 {
		t.Errorf("after the Purge: %s, %+v", got.Status, got.Takedowns)
	}
}

func TestAPurgeProceedsWithALivePostAndNoTakedownTask(t *testing.T) {
	f := newPublishFixture(t)
	v0 := f.vs[0]
	i := f.scheduled(v0)
	vv0 := f.videoVersion(f.other, v0, f.video(f.other, v0.ID).Video.Versions[0].ID)
	f.startWorker()
	f.waitFor(i.ID, "published")
	if st := f.admin.purgeVideoVersion(f.brandID, vv0.ID, "Video Version 1"); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}
	if got := f.intent(i.ID); got.Status != "published" || len(got.Takedowns) != 0 {
		t.Errorf("after the Purge: %s, %+v", got.Status, got.Takedowns)
	}
	// The Post is still live after the Purge, so a task may still be opened for it.
	if st := f.admin.openPurgeTakedown(f.brandID, i.ID); st != http.StatusCreated {
		t.Errorf("open after the Purge: status %d, %s", st, f.admin.body)
	}
}
