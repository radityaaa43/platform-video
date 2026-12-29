package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// licence adds a Brand Kit track valid over [2026-12-01, until) and names it in the manifest of the package's video, as the
// render worker does for an assembled one; this fixture does not run that worker.
func (f *publishFixture) licence(packageID int64, until string) (trackID int64) {
	f.e.t.Helper()
	fields := map[string]string{"license": "Lisensi stok #1", "validFrom": "2026-12-01T00:00:00Z", "validUntil": until}
	m, st := f.manager.addMusic(f.brandID, fields, "latar.wav", toneFile(f.e.t, 1000, 1))
	if st != http.StatusCreated {
		f.e.t.Fatalf("add music: status %d, %s", st, f.manager.body)
	}
	if n := f.e.exec(`UPDATE video_versions SET manifest = jsonb_set(manifest, '{music}', jsonb_build_object('trackId', $2::bigint, 'validFrom', '2026-12-01T00:00:00Z', 'validUntil', $3::text))
		WHERE id = (SELECT video_version_id FROM publication_packages WHERE id = $1)`, packageID, m.ID, until); n != 1 {
		f.e.t.Fatalf("%d Video Versions got music", n)
	}
	return m.ID
}

// shorten moves the end of a track's stored licence period; the manifest keeps the period it was assembled under.
func (f *publishFixture) shorten(trackID int64, until string) {
	f.e.t.Helper()
	if n := f.e.exec(`UPDATE brand_music_tracks SET valid_until = $2::text::timestamptz WHERE id = $1`, trackID, until); n != 1 {
		f.e.t.Fatalf("%d tracks shortened", n)
	}
}

func TestSchedulingIsRefusedWhenTheMusicLicenceDoesNotCoverThePublishTime(t *testing.T) {
	f := newPublishFixture(t)
	p := f.approved(f.vs[0])
	f.licence(p.ID, "2026-12-15T03:00:00Z") // 10:00 in Jakarta, the first moment no longer covered

	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "music_license_expired") {
		t.Fatalf("after the licence: status %d, %s", st, f.publisher.body)
	}
	i, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T09:59", "Asia/Jakarta")
	if st != http.StatusCreated {
		t.Fatalf("within the licence: status %d, %s", st, f.publisher.body)
	}
	if _, st := f.publisher.reschedule(f.brandID, i.ID, "2026-12-16T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "music_license_expired") {
		t.Errorf("moved past the licence: status %d, %s", st, f.publisher.body)
	}
}

func TestAMusicLicenceThatLapsesBeforeSendingHoldsTheIntentAndSendsNothing(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	track := f.licence(i.PackageID, "2030-01-01T00:00:00Z")
	f.shorten(track, "2026-12-14T09:30:00Z") // now it ends before the send
	f.startWorker()

	got := f.waitFor(i.ID, "held")
	if !slices.Equal(got.reasons(), []string{"music_license_expired"}) {
		t.Errorf("hold reasons %v, want [music_license_expired]", got.reasons())
	}
	if f.reels.Total() != 0 || len(got.Attempts) != 0 {
		t.Errorf("a held intent was sent: %d posts, %d attempts", f.reels.Total(), len(got.Attempts))
	}
}

func TestAPostSentWithinItsMusicLicenceGetsNoTakedownTaskWhenTheLicenceEndsLater(t *testing.T) {
	f := newPublishFixture(t)
	p := f.approved(f.vs[0])
	f.licence(p.ID, "2030-01-01T00:00:00Z")
	i, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-14T17:00", "Asia/Jakarta")
	if st != http.StatusCreated {
		t.Fatalf("within the licence: status %d, %s", st, f.publisher.body)
	}
	f.startWorker()
	f.waitFor(i.ID, "published")

	f.clock.set(time.Date(2030, 6, 1, 0, 0, 0, 0, time.UTC))
	time.Sleep(300 * time.Millisecond) // several sweeps
	for _, task := range f.intent(i.ID).Takedowns {
		if slices.Contains(task.Reasons, "music_license_expired") {
			t.Errorf("a Takedown Task for music: %+v", task)
		}
	}
}

func TestAMusicLicenceThatEndsAfterUploadReadyHoldsThePackage(t *testing.T) {
	f := newPublishFixture(t)
	i := f.tiktokScheduled(f.vs[0])
	f.startWorker()
	f.waitFor(i.ID, "upload_ready")
	f.shorten(f.licence(i.PackageID, "2030-01-01T00:00:00Z"), "2026-12-14T09:30:00Z")

	held := f.waitFor(i.ID, "held")
	if r := held.reasons(); !slices.Equal(r, []string{"music_license_expired"}) || len(held.Takedowns) != 0 {
		t.Errorf("after the licence ended: %+v", held)
	}
}

func TestATrackThatCannotBeFoundIsJudgedByThePeriodInTheManifest(t *testing.T) {
	f := newPublishFixture(t)
	p := f.approved(f.vs[0])
	track := f.licence(p.ID, "2026-12-15T03:00:00Z")
	if n := f.e.exec(`DELETE FROM brand_music_tracks WHERE id = $1`, track); n != 1 {
		t.Fatalf("%d tracks removed", n)
	}
	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-16T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "music_license_expired") {
		t.Fatalf("after the manifest period: status %d, %s", st, f.publisher.body)
	}
	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T09:00", "Asia/Jakarta"); st != http.StatusCreated {
		t.Errorf("within the manifest period: status %d, %s", st, f.publisher.body)
	}
}
