package api_test

import (
	"net/http"
	"testing"
)

type workItemJSON struct {
	Kind            string `json:"kind"`
	BrandID         int64  `json:"brandId"`
	BrandName       string `json:"brandName"`
	Count           int    `json:"count"`
	CampaignID      int64  `json:"campaignId"`
	AdID            int64  `json:"adId"`
	VariantID       int64  `json:"variantId"`
	VariantPosition int    `json:"variantPosition"`
	ShotPosition    int    `json:"shotPosition"`
}

func (b *browser) workQueue() []workItemJSON {
	b.e.t.Helper()
	var out struct {
		Items []workItemJSON `json:"items"`
	}
	if st := b.do("GET", "/api/v1/work-queue", nil, &out); st != http.StatusOK {
		b.e.t.Fatalf("work queue: status %d, %s", st, b.body)
	}
	if out.Items == nil {
		b.e.t.Fatalf("work queue items must be [] when empty: %s", b.body)
	}
	return out.Items
}

// ofKind returns the items of one kind and the sum of their counts.
func ofKind(items []workItemJSON, kind string) (got []workItemJSON, total int) {
	for _, i := range items {
		if i.Kind == kind {
			got = append(got, i)
			total += i.Count
		}
	}
	return got, total
}

func TestTheWorkQueueListsEachRolesOwnItemsOfItsOwnBrandsOnly(t *testing.T) {
	f := newQCFixture(t)
	drafts := f.ad(f.other, "Draf baru", 2) // two draft Storyboard Versions to lock
	var editorID int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT user_id FROM brand_assignments WHERE brand_id = $1 AND role = 'editor'`, f.brandID).Scan(&editorID); err != nil {
		t.Fatal(err)
	}
	shot := f.vs[0].Shots[0]
	if _, err := f.e.pool.Exec(t.Context(), `INSERT INTO notifications (user_id, brand_id, kind, shot_id, version_id, step) VALUES ($1, $2, 'generation_limit_reached', $3, $4, 'keyframe')`,
		editorID, f.brandID, shot.ID, f.vs[0].ID); err != nil {
		t.Fatal(err)
	}

	// The Editor works on drafts, Shots without a PASS Take and notifications, never on QC.
	items := f.other.workQueue()
	if got, _ := ofKind(items, "take_qc"); len(got) != 0 {
		t.Errorf("Editor sees a QC item: %+v", got)
	}
	got, _ := ofKind(items, "storyboard_draft")
	if len(got) != len(drafts.Ad.Variants) || got[0].BrandID != f.brandID || got[0].BrandName != "Kopi Pagi" || got[0].AdID != drafts.Ad.ID || got[0].VariantID == 0 {
		t.Errorf("draft Storyboard Versions: %+v, want one per Variant of the new Ad", got)
	}
	noPass, before := ofKind(items, "shot_without_pass")
	if len(noPass) != 2 || noPass[0].Count != len(f.vs[0].Shots) {
		t.Errorf("Shots without a PASS Take: %+v", noPass)
	}
	if got, _ := ofKind(items, "notification"); len(got) != 1 || got[0].ShotPosition != shot.Position {
		t.Errorf("unread notifications: %+v", got)
	}

	// The QC Reviewer works on exactly the Takes waiting in the Brand and on nothing else.
	items = f.qc.workQueue()
	if got, n := ofKind(items, "take_qc"); len(got) != 1 || n != len(f.videos) || got[0].BrandID != f.brandID {
		t.Errorf("QC items: %+v, want %d Takes", got, len(f.videos))
	}
	if len(items) != 1 {
		t.Errorf("QC Reviewer sees %+v, want only the QC item", items)
	}
	// A PASS review moves the Take out of the QC queue and its Shot out of the Shots without a PASS Take.
	if _, st := f.qc.reviewTake(f.brandID, f.plain[0].ID, passAll()); st != http.StatusCreated {
		t.Fatalf("review: status %d, %s", st, f.qc.body)
	}
	if _, n := ofKind(f.qc.workQueue(), "take_qc"); n != len(f.videos)-1 {
		t.Errorf("%d Takes waiting after one review, want %d", n, len(f.videos)-1)
	}
	if _, after := ofKind(f.other.workQueue(), "shot_without_pass"); after >= before {
		t.Errorf("Shots without a PASS Take: %d after a PASS review, was %d", after, before)
	}

	// Nothing leaks to a Client Viewer, to a person assigned only to another Brand, or to an Agency Admin without an assignment.
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "qc_reviewer")
	stranger2 := f.e.joined(f.admin, other.ID, "stranger2@teh.test", "editor")
	for name, b := range map[string]*browser{"Client Viewer": f.viewer, "QC Reviewer of another Brand": stranger, "Editor of another Brand": stranger2, "Agency Admin": f.admin} {
		if got := b.workQueue(); len(got) != 0 {
			t.Errorf("%s sees %+v", name, got)
		}
	}
}
