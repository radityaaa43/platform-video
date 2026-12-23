package api_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// Ticket #172: the Agency Admin's "Siap dihapus permanen" list. Brands whose Client Retention Policy has passed and Video Versions from day 5 of
// their Purge Deadline, computed on read. Driven through the HTTP API over real PostgreSQL with the API's clock fixed.

type purgeReadyJSON struct {
	Brands []struct {
		BrandID    int64  `json:"brandId"`
		BrandName  string `json:"brandName"`
		ClientID   int64  `json:"clientId"`
		ClientName string `json:"clientName"`
		Reason     string `json:"reason"`
		DueDate    string `json:"dueDate"`
	} `json:"brands"`
	VideoVersions []struct {
		BrandID        int64  `json:"brandId"`
		BrandName      string `json:"brandName"`
		ClientName     string `json:"clientName"`
		VideoVersionID int64  `json:"videoVersionId"`
		Version        int32  `json:"version"`
		Reason         string `json:"reason"`
		PurgeDeadline  string `json:"purgeDeadline"`
	} `json:"videoVersions"`
}

func (b *browser) purgeReady() (purgeReadyJSON, int) {
	b.e.t.Helper()
	var r purgeReadyJSON
	st := b.do("GET", "/api/v1/purge-ready", nil, &r)
	return r, st
}

// brandWithMedia is a Client with the given Retention Policy (nil: left empty) and one Brand holding a Character image, the media of
// the Brand.
func (e *env) brandWithMedia(admin *browser, client string, end *string, months *int) brandJSON {
	e.t.Helper()
	c := admin.createClient(client)
	patch := map[string]any{}
	if end != nil {
		patch["contractEndDate"] = *end
	}
	if months != nil {
		patch["retentionMonths"] = *months
	}
	if len(patch) > 0 {
		if st := admin.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", c.ID), patch, nil); st != http.StatusOK {
			e.t.Fatalf("retention of %s: status %d, %s", client, st, admin.body)
		}
	}
	br := admin.createBrand(c.ID, "Merek "+client)
	editor := e.joined(admin, br.ID, "editor-"+fmt.Sprint(br.ID)+"@purge.test", "editor")
	if _, st := editor.createCharacter(br.ID, "Wajah", "", "w.png", pngFile(e.t, 300, 300, int(br.ID))); st != http.StatusCreated {
		e.t.Fatalf("media of %s: status %d, %s", client, st, editor.body)
	}
	return br
}

func TestTheReadyListHoldsBrandsWhoseRetentionHasPassedAndNoOthers(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	if st := admin.signIn(adminEmail, adminPassword); st != http.StatusOK {
		t.Fatalf("sign in: status %d", st)
	}
	// The clock is 14 December 2026. Retention ends on contract end + months; a Brand is due only when today is after that day.
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }
	e.brandWithMedia(admin, "Berakhir Hari Ini", str("2026-06-14"), num(6))
	endedYesterday := e.brandWithMedia(admin, "Berakhir Kemarin", str("2026-06-13"), num(6))
	e.brandWithMedia(admin, "Berakhir Besok", str("2026-06-15"), num(6))
	e.brandWithMedia(admin, "Tanpa Bulan", str("2020-01-01"), nil)
	e.brandWithMedia(admin, "Tanpa Tanggal", nil, num(1))
	e.brandWithMedia(admin, "Tanpa Kebijakan", nil, nil)
	// A Client past retention with a Brand that has no media at all.
	emptyClient := admin.createClient("Tanpa Media")
	if st := admin.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", emptyClient.ID), map[string]any{"contractEndDate": "2020-01-01", "retentionMonths": 1}, nil); st != http.StatusOK {
		t.Fatalf("retention: status %d", st)
	}
	admin.createBrand(emptyClient.ID, "Merek Kosong")

	r, st := admin.purgeReady()
	if st != http.StatusOK {
		t.Fatalf("status %d, %s", st, admin.body)
	}
	if len(r.Brands) != 1 || r.Brands[0].BrandID != endedYesterday.ID {
		t.Fatalf("Brands %+v, want only %q (retention ended yesterday); today's, tomorrow's, empty-valued and media-less Brands are never listed", r.Brands, endedYesterday.Name)
	}
	if b := r.Brands[0]; b.Reason != "retention_ended" || b.DueDate != "2026-12-13" || b.ClientName != "Berakhir Kemarin" || b.BrandName != endedYesterday.Name {
		t.Errorf("row %+v, want reason retention_ended due 2026-12-13", b)
	}
	if len(r.VideoVersions) != 0 {
		t.Errorf("Video Versions %+v, want none", r.VideoVersions)
	}

	// Rows disappear once Purged.
	if st := admin.purgeBrand(endedYesterday.ID, endedYesterday.Name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, admin.body)
	}
	if r, _ = admin.purgeReady(); len(r.Brands) != 0 {
		t.Errorf("after the Purge: %+v, want none", r.Brands)
	}
}

func TestOnlyAnAgencyAdminReadsTheReadyList(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	if st := admin.signIn(adminEmail, adminPassword); st != http.StatusOK {
		t.Fatalf("sign in: status %d", st)
	}
	br := e.brandWithMedia(admin, "Kopi Lereng", nil, nil)
	manager := e.signedIn("manager@purge.test", "account_manager")
	editor := e.joined(admin, br.ID, "other-editor@purge.test", "editor")
	for who, b := range map[string]*browser{"Account Manager": manager, "Brand editor": editor} {
		if _, st := b.purgeReady(); st != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", who, st)
		}
	}
	if _, st := e.browser().purgeReady(); st != http.StatusUnauthorized {
		t.Errorf("signed out: status %d, want 401", st)
	}
}

func TestTheReadyListHoldsVideoVersionsFromDay5OfTheirPurgeDeadline(t *testing.T) {
	f := newPublishFixture(t)
	vv := f.postedManually(f.vs[0])
	live := func(ago time.Duration) {
		f.e.exec(`UPDATE publication_intents SET published_at = $1 WHERE status = 'published'`, f.e.clock.Add(-ago))
	}
	day := 24 * time.Hour

	live(5*day - time.Minute)
	if r, _ := f.admin.purgeReady(); len(r.VideoVersions) != 0 {
		t.Fatalf("before day 5: %+v", r.VideoVersions)
	}
	live(5 * day)
	r, st := f.admin.purgeReady()
	if st != http.StatusOK || len(r.VideoVersions) != 1 {
		t.Fatalf("on day 5: status %d, %+v, %s", st, r.VideoVersions, f.admin.body)
	}
	row := r.VideoVersions[0]
	if row.VideoVersionID != vv.ID || row.BrandID != f.brandID || row.Version != int32(vv.Version) || row.Reason != "day_5" || row.BrandName == "" || row.ClientName == "" {
		t.Errorf("row %+v, want Video Version %d of Brand %d, day_5", row, vv.ID, f.brandID)
	}
	if want := f.video(f.other, f.vs[0].ID).Video.Versions[0].PurgeDeadline; row.PurgeDeadline != want || want == "" {
		t.Errorf("deadline %q, want the Video Version's own %q", row.PurgeDeadline, want)
	}
	live(7*day - time.Minute)
	if r, _ = f.admin.purgeReady(); len(r.VideoVersions) != 1 || r.VideoVersions[0].Reason != "day_5" {
		t.Errorf("a minute before the deadline: %+v, want day_5", r.VideoVersions)
	}
	live(7 * day)
	if r, _ = f.admin.purgeReady(); len(r.VideoVersions) != 1 || r.VideoVersions[0].Reason != "overdue" {
		t.Errorf("at the deadline: %+v, want overdue", r.VideoVersions)
	}

	p, _ := f.admin.previewPurge(f.brandID, vv.ID)
	if st := f.admin.purgeVideoVersion(f.brandID, vv.ID, p.Name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}
	if r, _ = f.admin.purgeReady(); len(r.VideoVersions) != 0 {
		t.Errorf("after the Purge: %+v, want none", r.VideoVersions)
	}
}
