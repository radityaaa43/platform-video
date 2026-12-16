package api_test

import (
	"fmt"
	"net/http"
	"testing"
)

type overviewVariantJSON struct {
	ID                  int64  `json:"id"`
	Position            int    `json:"position"`
	AdID                int64  `json:"adId"`
	CampaignID          int64  `json:"campaignId"`
	CampaignName        string `json:"campaignName"`
	CoreMessage         string `json:"coreMessage"`
	StoryboardVersionID int64  `json:"storyboardVersionId"`
	Locked              bool   `json:"locked"`
}

type overviewJSON struct {
	Brand                brandJSON             `json:"brand"`
	CanManageCatalog     bool                  `json:"canManageCatalog"`
	CanManageCampaigns   bool                  `json:"canManageCampaigns"`
	Campaigns            int                   `json:"campaigns"`
	SKUs                 int                   `json:"skus"`
	HasLockedCharacter   bool                  `json:"hasLockedCharacter"`
	VariantsInProduction int                   `json:"variantsInProduction"`
	TakesWaitingForQC    int                   `json:"takesWaitingForQc"`
	Variants             []overviewVariantJSON `json:"variants"`
	SKUList              []overviewSKUJSON     `json:"skuList"`
}

type overviewSKUJSON struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	ProductName      string `json:"productName"`
	ReferenceVersion int    `json:"referenceVersion"`
}

func (b *browser) overview(brandID int64) (overviewJSON, int) {
	b.e.t.Helper()
	var o overviewJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/overview", brandID), nil, &o)
	return o, st
}

func TestBrandOverviewReportsWhatASetupStillLacks(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, admin, editor, viewer := e.catalogWithEditor() // one SKU, no Character, no Campaign
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")

	o, st := editor.overview(brandID)
	if st != http.StatusOK || o.Brand.ID != brandID || o.Brand.Name != "Kopi Pagi" || o.SKUs != 1 || o.HasLockedCharacter || o.Campaigns != 0 ||
		!o.CanManageCatalog || o.CanManageCampaigns || o.VariantsInProduction != 0 || o.TakesWaitingForQC != 0 || len(o.Variants) != 0 {
		t.Fatalf("editor: status %d, %+v", st, o)
	}
	if o, st := manager.overview(brandID); st != http.StatusOK || !o.CanManageCampaigns {
		t.Errorf("Account Manager: status %d, %+v", st, o)
	}
	if o, st := viewer.overview(brandID); st != http.StatusOK || o.CanManageCatalog || o.CanManageCampaigns {
		t.Errorf("Client Viewer: status %d, %+v", st, o)
	}

	// The SKU panel lists the SKUs with their Product; the newest image Reference Version is the thumbnail.
	if len(o.SKUList) != o.SKUs || o.SKUList[0].ID != skuID || o.SKUList[0].ProductName == "" || o.SKUList[0].ReferenceVersion != 0 {
		t.Errorf("SKU list before a reference: %+v", o.SKUList)
	}
	if _, st := editor.importRef(brandID, skuID, "front.png", pngFile(t, 320, 256, 1)); st != http.StatusCreated {
		t.Fatalf("import: status %d", st)
	}
	if o, _ := viewer.overview(brandID); o.SKUList[0].ReferenceVersion != 1 {
		t.Errorf("SKU list after a reference: %+v", o.SKUList)
	}

	// A draft Character Version does not count: only a locked one can be pinned by a Campaign.
	version := e.lockedCharacterVersion(editor, brandID)
	if o, _ := editor.overview(brandID); !o.HasLockedCharacter {
		t.Errorf("locked Character Version %d: %+v", version, o)
	}
	if _, st := manager.createCampaign(brandID, campaignBody("Kampanye", version, skuID)); st != http.StatusCreated {
		t.Fatalf("create Campaign: status %d", st)
	}
	if o, _ := editor.overview(brandID); o.Campaigns != 1 {
		t.Errorf("after a Campaign: %+v", o)
	}

	// An Agency Admin without a Brand Assignment, and another Brand, are as missing as an unknown one.
	if _, st := admin.overview(brandID); st != http.StatusNotFound {
		t.Errorf("unassigned Agency Admin: status %d, want 404", st)
	}
	if _, st := editor.overview(brandID + 1000); st != http.StatusNotFound {
		t.Errorf("unknown Brand: status %d, want 404", st)
	}
}

func TestBrandOverviewListsVariantsInProductionAndCountsTakesWaitingForQC(t *testing.T) {
	f := newQCFixture(t)           // an Ad of two locked Variants, their Takes waiting
	f.ad(f.other, "Pesan lain", 1) // a draft: it is no part of the production list

	o, st := f.other.overview(f.brandID)
	if st != http.StatusOK || o.Campaigns != 1 || o.VariantsInProduction != 2 || o.TakesWaitingForQC != len(f.videos) || len(o.Variants) != o.VariantsInProduction {
		t.Fatalf("overview: status %d, %d Takes in the queue, %+v", st, len(f.videos), o)
	}
	for _, v := range o.Variants {
		if !v.Locked || v.CampaignID != f.campaignID || v.CampaignName != "Kampanye" || v.StoryboardVersionID == 0 {
			t.Errorf("variant %+v", v)
		}
	}

	// A reviewed Take leaves the count; a Variant with a Video Version leaves the list.
	if _, st := f.qc.reviewTake(f.brandID, f.plain[0].ID, passAll()); st != http.StatusCreated {
		t.Fatalf("review: status %d, %s", st, f.qc.body)
	}
	if _, err := f.e.pool.Exec(t.Context(), `INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest)
		VALUES ($1, $2, 1, 'k', 'u', 'u', 'c', 1, 1, '{}')`, f.brandID, f.vs[0].ID); err != nil {
		t.Fatal(err)
	}
	o, _ = f.other.overview(f.brandID)
	if o.TakesWaitingForQC != len(f.videos)-1 || o.VariantsInProduction != 1 || len(o.Variants) != 1 {
		t.Errorf("after a review and a Video Version: %+v", o)
	}
}
