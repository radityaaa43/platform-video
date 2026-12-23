package api_test

import (
	"fmt"
	"net/http"
	"testing"
)

type boardVideoJSON struct {
	ID          int64  `json:"id"`
	Version     int    `json:"version"`
	PosterURL   string `json:"posterUrl"`
	QC          string `json:"qc"`
	Approval    string `json:"approval"`
	Publication string `json:"publication"`
}

type boardVariantJSON struct {
	State string          `json:"state"`
	Video *boardVideoJSON `json:"video"`
}

func (f *storyboardFixture) board(who *browser) []boardVariantJSON {
	f.e.t.Helper()
	var list struct {
		Ads []struct {
			Variants []boardVariantJSON `json:"variants"`
		} `json:"ads"`
	}
	if st := who.do("GET", adsPath(f.brandID, f.campaignID), nil, &list); st != http.StatusOK || len(list.Ads) != 1 {
		f.e.t.Fatalf("list: status %d, %s", st, who.body)
	}
	return list.Ads[0].Variants
}

func TestTheAdListGivesEachVariantTheStateOfItsNewestVideoVersion(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 4))
	for _, v := range vs[:3] {
		if _, st := f.other.lockStoryboard(f.brandID, v.ID); st != http.StatusOK {
			t.Fatalf("lock: status %d, %s", st, f.other.body)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.e.pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	video := func(versionID int64, n int, poster string) (id int64) {
		t.Helper()
		err := f.e.pool.QueryRow(t.Context(), `INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest, poster_uri)
			VALUES ($1, $2, $3, $4, 'u', 's', 'c', 1, 1, '{}', $5) RETURNING id`, f.brandID, versionID, n, fmt.Sprintf("k%d-%d", versionID, n), poster).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	review := func(videoID int64, result string) {
		exec(`INSERT INTO video_version_reviews (video_version_id, brand_id, kind, result, reviewer_id, mandate_version_id, notes)
			VALUES ($1, $2, 'human', $3, (SELECT id FROM users ORDER BY id LIMIT 1), (SELECT max(id) FROM brand_mandate_versions WHERE brand_id = $2), 'Audio jernih')`, videoID, f.brandID, result)
	}
	var accountID int64
	if err := f.e.pool.QueryRow(t.Context(), `INSERT INTO brand_accounts (brand_id, channel, handle, created_by) VALUES ($1, 'instagram', 'serum', (SELECT id FROM users ORDER BY id LIMIT 1)) RETURNING id`, f.brandID).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	// A package submitted under the current mandate; returns its version id.
	submitted := func(videoID int64) (versionID int64) {
		t.Helper()
		var packageID int64
		if err := f.e.pool.QueryRow(t.Context(), `INSERT INTO publication_packages (brand_id, video_version_id, account_id) VALUES ($1, $2, $3) RETURNING id`, f.brandID, videoID, accountID).Scan(&packageID); err != nil {
			t.Fatal(err)
		}
		err := f.e.pool.QueryRow(t.Context(), `INSERT INTO publication_package_versions (brand_id, package_id, version, status, created_by, submitted_by, submitted_at, mandate_id)
			VALUES ($1, $2, 1, 'submitted', (SELECT id FROM users ORDER BY id LIMIT 1), (SELECT id FROM users ORDER BY id LIMIT 1), now(), (SELECT max(id) FROM brand_mandate_versions WHERE brand_id = $1)) RETURNING id`, f.brandID, packageID).Scan(&versionID)
		if err != nil {
			t.Fatal(err)
		}
		return versionID
	}

	// Variant 1: reviewed PASS, its package waits for the Brand Approver.
	v1 := video(vs[0].ID, 1, "")
	review(v1, "PASS")
	submitted(v1)
	// Variant 2: an older Video Version failed; the newest passed, was approved and published.
	review(video(vs[1].ID, 1, ""), "FAIL")
	v2 := video(vs[1].ID, 2, "posters/v2.jpg")
	review(v2, "PASS")
	pv := submitted(v2)
	exec(`INSERT INTO package_approvals (brand_id, package_version_id, approver_id, mandate_id, decision, completes)
		VALUES ($1, $2, (SELECT id FROM users ORDER BY id LIMIT 1), (SELECT mandate_id FROM publication_package_versions WHERE id = $2), 'approved', true)`, f.brandID, pv)
	exec(`INSERT INTO publication_intents (brand_id, package_id, package_version_id, account_id, local_time, time_zone, scheduled_at, status, external_post_id, created_by, published_at)
		SELECT brand_id, package_id, id, $3, now(), 'Asia/Jakarta', now(), 'published', 'post-1', created_by, now() FROM publication_package_versions WHERE id = $2 AND brand_id = $1`, f.brandID, pv, accountID)

	got := f.board(f.other)
	if v := got[0].Video; v == nil || v.Version != 1 || v.QC != "PASS" || v.Approval != "pending" || v.Publication != "" || v.PosterURL != "" {
		t.Errorf("Variant 1: %+v", v)
	}
	want := fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/poster", f.brandID, v2)
	if v := got[1].Video; v == nil || v.ID != v2 || v.Version != 2 || v.QC != "PASS" || v.Approval != "approved" || v.Publication != "published" || v.PosterURL != want {
		t.Errorf("Variant 2: %+v, want poster %s", v, want)
	}
	if got[2].Video != nil || got[3].Video != nil {
		t.Errorf("a Variant without a Video Version has none: %+v %+v", got[2].Video, got[3].Video)
	}
	// A role that may not see video learns nothing of it.
	for _, v := range f.board(f.viewer) {
		if v.Video != nil {
			t.Errorf("Client Viewer sees %+v", v.Video)
		}
	}
}
