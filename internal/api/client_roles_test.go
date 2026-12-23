package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/provider"
)

// Ticket #251: Client roles (Brand Approver, Client Viewer) do not receive staff emails, gate evidence or the AI draft mark.

var anEmail = regexp.MustCompile(`[a-z0-9.]+@[a-z.]+\.test`)

func TestClientRolesReceiveNoStaffEmailFromAnyBrandPage(t *testing.T) {
	f := newPublishFixture(t)
	post := f.livePost()
	if _, st := f.publisher.enterMetrics(f.brandID, post.ID, measured1, map[string]any{"views": 1200}); st != http.StatusCreated {
		t.Fatalf("metrics: status %d, %s", st, f.publisher.body)
	}
	if _, st := f.manager.addMusic(f.brandID, musicFields("Lisensi stok #1", 0, time.Hour), "a.wav", toneFile(t, 1000, 2)); st != http.StatusCreated {
		t.Fatalf("music: status %d, %s", st, f.manager.body)
	}
	if _, st := f.other.importRef(f.brandID, f.skuID, "rose.png", pngFile(t, 300, 300, 5)); st != http.StatusCreated {
		t.Fatalf("reference: status %d, %s", st, f.other.body)
	}
	cur, st := f.manager.mandate(f.brandID)
	if st != http.StatusOK {
		t.Fatalf("read the mandate: status %d", st)
	}
	body := defaultMandate(cur.Version.Version)
	body.BrandApproverIDs, body.PublisherIDs = []int64{f.e.userID(f.emails[0])}, []int64{f.e.userID("publisher@mitra.test")}
	if _, st := f.manager.putMandate(f.brandID, body); st != http.StatusOK {
		t.Fatalf("mandate: status %d, %s", st, f.manager.body)
	}

	brand := fmt.Sprintf("/api/v1/brands/%d", f.brandID)
	postPath := fmt.Sprintf("%s/posts/%d", brand, post.ID)
	// Every page of the Brand a Client role can open. staff marks those that show staff who did what.
	pages := []struct {
		path  string
		staff bool
	}{
		{brand + "/characters", true},
		{brand + "/voices", true},
		{brand + "/scenes", true},
		{brand + "/music", true},
		{refsPath(f.brandID, f.skuID), true},
		{brand + "/mandate", true},
		{brand + "/mandate/versions", true},
		{storyboardPath(f.brandID, f.vs[0].ID), true},
		{postPath, true},
		{adsPath(f.brandID, f.campaignID), false},
		{brand + "/overview", false},
		{brand + "/campaigns", false},
		{brand + "/claims", false},
		{brand + "/usage-grants", false},
		{brand + "/publication-packages", false},
		{brand + "/publication-intents", false},
		{"/api/v1/work-queue", false},
		{"/api/v1/dashboard/campaigns", false},
	}
	viewerRefused := []string{postPath, brand + "/publication-packages", brand + "/publication-intents"}
	for who, b := range map[string]*browser{"Brand Approver": f.approvers[0], "Client Viewer": f.viewer} {
		for _, p := range pages {
			want := http.StatusOK
			if b == f.viewer && slices.Contains(viewerRefused, p.path) {
				want = http.StatusForbidden
			}
			if st := b.do("GET", p.path, nil, nil); st != want {
				t.Errorf("%s, %s: status %d, want %d", who, p.path, st, want)
			}
			for _, email := range anEmail.FindAllString(b.body, -1) {
				if !slices.Contains(f.emails, email) { // the Client's own Brand Approvers
					t.Errorf("%s, %s: carries %s", who, p.path, email)
				}
			}
		}
	}
	// Staff still see who did what.
	for _, p := range pages {
		if st := f.manager.do("GET", p.path, nil, nil); st != http.StatusOK {
			t.Errorf("Account Manager, %s: status %d", p.path, st)
		}
		if p.staff && !anEmail.MatchString(f.manager.body) {
			t.Errorf("Account Manager, %s: no email in %s", p.path, f.manager.body)
		}
	}
}

func TestClientRolesReceiveNoGateEvidence(t *testing.T) {
	f := newGateFixture(t)
	approver := f.e.joined(f.admin, f.brandID, "approver@mitra.test", "brand_approver")
	manager := f.e.joined(f.admin, f.brandID, "manager@mitra.test", "account_manager")
	both := f.e.joined(f.admin, f.brandID, "both@mitra.test", "client_viewer")
	if st := f.admin.grant(f.brandID, "both@mitra.test", "qc_reviewer"); st != http.StatusNoContent {
		t.Fatalf("second role: status %d", st)
	}
	v, st := f.record(f.editor, "skin_texture")
	if st != http.StatusCreated {
		t.Fatalf("skin_texture: status %d", st)
	}
	evidence := fmt.Sprintf("%s/checks/%d/evidence", versionPath(f.brandID, f.character.ID, 1), v.Checks[0].ID)

	for who, b := range map[string]*browser{"Brand Approver": approver, "Client Viewer": f.viewer} {
		list, st := b.characters(f.brandID)
		if st != http.StatusOK || len(list.Characters) != 1 {
			t.Fatalf("%s: status %d, %s", who, st, b.body)
		}
		got := list.Characters[0].Versions[0]
		if len(got.Checks) != 0 || len(got.Missing) != 0 || strings.Contains(b.body, "skin_texture") {
			t.Errorf("%s sees the gate: %s", who, b.body)
		}
		if got.Master == nil {
			t.Errorf("%s no longer sees the portrait", who)
		}
		if st := b.characterBytes(evidence, ""); st != http.StatusForbidden {
			t.Errorf("%s opens the evidence: status %d, want 403", who, st)
		}
	}
	// A staff role on the Brand is enough, whatever Client role comes with it.
	for who, b := range map[string]*browser{"Editor": f.editor, "Account Manager": manager, "Client Viewer who is also QC Reviewer": both} {
		list, _ := b.characters(f.brandID)
		if got := list.Characters[0].Versions[0]; len(got.Checks) != 1 || got.Checks[0].RecordedBy != "editor@mitra.test" || len(got.Missing) != 4 {
			t.Errorf("%s: %+v", who, got)
		}
		if st := b.characterBytes(evidence, ""); st != http.StatusOK {
			t.Errorf("%s opens the evidence: status %d", who, st)
		}
	}
}

func TestClientRolesAreNotToldThatAIDraftedAStoryboard(t *testing.T) {
	f := newStoryboardFixture(t, withPlanner(&provider.Fake{}, nil))
	approver := f.e.joined(f.admin, f.brandID, "approver@mitra.test", "brand_approver")
	ad, st := f.other.createAIAd(f.brandID, f.campaignID, "Pesan AI", 1)
	if st != http.StatusCreated {
		t.Fatalf("draft: status %d", st)
	}
	id := ad.Ad.Variants[0].StoryboardVersionID
	for who, b := range map[string]*browser{"Brand Approver": approver, "Client Viewer": f.viewer, "Editor": f.other} {
		var got map[string]json.RawMessage
		if st := b.do("GET", storyboardPath(f.brandID, id), nil, &got); st != http.StatusOK {
			t.Fatalf("%s: status %d, %s", who, st, b.body)
		}
		if _, told := got["draftedByAi"]; told != (b == f.other) {
			t.Errorf("%s: draftedByAi is %s", who, got["draftedByAi"])
		}
	}
}
