package api_test

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
)

type assetJSON struct {
	ID      int64  `json:"id"`
	Version int    `json:"version"`
	Kind    string `json:"kind"`
}

type shotJSON struct {
	ID              int64                               `json:"id"`
	VariantID       *int64                              `json:"variantId"`
	Role            string                              `json:"role"`
	Position        int                                 `json:"position"`
	UsedBy          int                                 `json:"usedBy"`
	DurationSeconds int                                 `json:"durationSeconds"`
	Framing         string                              `json:"framing"`
	Action          string                              `json:"action"`
	Dialogue        string                              `json:"dialogue"`
	AudioMode       string                              `json:"audioMode"`
	ProductionRoute string                              `json:"productionRoute"`
	SuggestedRoute  string                              `json:"suggestedRoute"`
	RouteChosen     bool                                `json:"routeChosen"`
	SKU             *campaignSKUJSON                    `json:"sku"`
	SKUAsset        *assetJSON                          `json:"skuAsset"`
	Scene           *struct{ VersionID, SceneID int64 } `json:"scene"`
	SourceAssets    []assetJSON                         `json:"sourceAssets"`
	ParentShotID    *int64                              `json:"parentShotId"`
	Claims          []struct{ ID int64 }                `json:"claims"`
	ProductState    *string                             `json:"productState"`
	Version         int                                 `json:"version"`
}

type variantJSON struct {
	ID                  int64  `json:"id"`
	Position            int    `json:"position"`
	StoryboardVersionID int64  `json:"storyboardVersionId"`
	TotalSeconds        int    `json:"totalSeconds"`
	Shots               int    `json:"shots"`
	State               string `json:"state"`
}

type adJSON struct {
	ID          int64         `json:"id"`
	CoreMessage string        `json:"coreMessage"`
	Variants    []variantJSON `json:"variants"`
}

type adDetailJSON struct {
	CanManage bool `json:"canManage"`
	Campaign  struct {
		ID                    int64  `json:"id"`
		Name                  string `json:"name"`
		TargetDurationSeconds int    `json:"targetDurationSeconds"`
	} `json:"campaign"`
	Ad        adJSON                `json:"ad"`
	Character campaignCharacterJSON `json:"character"`
	SKUs      []campaignSKUJSON     `json:"skus"`
}

type storyboardOptionsJSON struct {
	SKUs []struct {
		ID     int64       `json:"id"`
		Assets []assetJSON `json:"assets"`
	} `json:"skus"`
	Scenes []struct {
		ID       int64 `json:"id"`
		Versions []struct {
			VersionID int64 `json:"versionId"`
			Version   int   `json:"version"`
		} `json:"versions"`
	} `json:"scenes"`
}

type versionJSON struct {
	CanManage     bool                   `json:"canManage"`
	ID            int64                  `json:"id"`
	OrderVersion  int                    `json:"orderVersion"`
	VariantID     int64                  `json:"variantId"`
	AdID          int64                  `json:"adId"`
	TargetSeconds int                    `json:"targetSeconds"`
	TotalSeconds  int                    `json:"totalSeconds"`
	Shots         []shotJSON             `json:"shots"`
	Options       *storyboardOptionsJSON `json:"options"`
	DraftedByAI   bool                   `json:"draftedByAi"`
	Draft         *struct {
		Provider        string `json:"provider"`
		EstimatedMicros int64  `json:"estimatedMicros"`
		ActualMicros    int64  `json:"actualMicros"`
	} `json:"draft"`
	LockedAt *time.Time `json:"lockedAt"`
	LockedBy *string    `json:"lockedBy"`
	Plan     planJSON   `json:"plan"`
	LockGaps *[]gapJSON `json:"lockGaps"` // nil when absent: a locked version, or a role that may not lock
}

func (v versionJSON) roles() []string {
	var out []string
	for _, s := range v.Shots {
		out = append(out, s.Role)
	}
	return out
}

func (v versionJSON) shotIDs() []int64 {
	var out []int64
	for _, s := range v.Shots {
		out = append(out, s.ID)
	}
	return out
}

func (v versionJSON) seconds() []int {
	var out []int
	for _, s := range v.Shots {
		out = append(out, s.DurationSeconds)
	}
	return out
}

func adsPath(brandID, campaignID int64) string {
	return fmt.Sprintf("/api/v1/brands/%d/campaigns/%d/ads", brandID, campaignID)
}

func storyboardPath(brandID, versionID int64) string {
	return fmt.Sprintf("/api/v1/brands/%d/storyboard-versions/%d", brandID, versionID)
}

func (b *browser) createAd(brandID, campaignID int64, message string, variants int) (adDetailJSON, int) {
	b.e.t.Helper()
	var ad adDetailJSON
	st := b.do("POST", adsPath(brandID, campaignID), map[string]any{"coreMessage": message, "mode": "manual", "variants": variants}, &ad)
	return ad, st
}

func (b *browser) ad(brandID, campaignID, adID int64) (adDetailJSON, int) {
	b.e.t.Helper()
	var ad adDetailJSON
	st := b.do("GET", fmt.Sprintf("%s/%d", adsPath(brandID, campaignID), adID), nil, &ad)
	return ad, st
}

func (b *browser) storyboard(brandID, versionID int64) (versionJSON, int) {
	b.e.t.Helper()
	var v versionJSON
	st := b.do("GET", storyboardPath(brandID, versionID), nil, &v)
	return v, st
}

// editShot saves body on the Shot as it stands now; a body that names its own baseVersion keeps it.
func (b *browser) editShot(brandID, versionID, shotID int64, body map[string]any) (shotJSON, int) {
	b.e.t.Helper()
	if _, ok := body["baseVersion"]; !ok {
		now, _ := b.storyboard(brandID, versionID)
		body = maps.Clone(body)
		body["baseVersion"] = 1
		for _, s := range now.Shots {
			if s.ID == shotID {
				body["baseVersion"] = s.Version
			}
		}
	}
	var s shotJSON
	st := b.do("PUT", fmt.Sprintf("%s/shots/%d", storyboardPath(brandID, versionID), shotID), body, &s)
	return s, st
}

func (b *browser) duplicateShot(brandID, versionID, shotID int64) (shotJSON, int) {
	b.e.t.Helper()
	var s shotJSON
	st := b.do("POST", fmt.Sprintf("%s/shots/%d/duplicate", storyboardPath(brandID, versionID), shotID), nil, &s)
	return s, st
}

// reorder sets the order on the draft as it stands now.
func (b *browser) reorder(brandID, versionID int64, ids []int64) (versionJSON, int) {
	b.e.t.Helper()
	now, _ := b.storyboard(brandID, versionID)
	return b.reorderFrom(brandID, versionID, now.OrderVersion, ids)
}

func (b *browser) reorderFrom(brandID, versionID int64, baseVersion int, ids []int64) (versionJSON, int) {
	b.e.t.Helper()
	var v versionJSON
	st := b.do("PUT", storyboardPath(brandID, versionID)+"/order", map[string]any{"shotIds": ids, "baseVersion": baseVersion}, &v)
	return v, st
}

// spread spreads the duration on the draft as it stands now.
func (b *browser) spread(brandID, versionID int64) (versionJSON, int) {
	b.e.t.Helper()
	now, st := b.storyboard(brandID, versionID)
	if st != http.StatusOK {
		now.Shots = []shotJSON{{ID: 1, Version: 1}} // someone who cannot read the draft still sends a complete request
	}
	return b.spreadFrom(brandID, versionID, now.Shots)
}

func (b *browser) spreadFrom(brandID, versionID int64, seen []shotJSON) (versionJSON, int) {
	b.e.t.Helper()
	base := make([]map[string]any, len(seen))
	for i, s := range seen {
		base[i] = map[string]any{"shotId": s.ID, "baseVersion": s.Version}
	}
	var v versionJSON
	st := b.do("POST", storyboardPath(brandID, versionID)+"/spread", map[string]any{"shots": base}, &v)
	return v, st
}

// shotBody is a complete Shot specification; tests change the fields they care about.
func shotBody(skuID int64, assetID int64) map[string]any {
	var asset any // an asset id of 0 means none
	if assetID != 0 {
		asset = assetID
	}
	return map[string]any{
		"durationSeconds": 5, "framing": "medium", "action": "Presenter menunjukkan botol serum", "dialogue": "Kulit lembap seharian.",
		"audioMode": "talking", "productionRoute": "", "skuId": skuID, "skuAssetId": asset, "sceneVersionId": nil, "sourceAssetIds": []int64{},
	}
}

// storyboardFixture is a Campaign (30 s target) with a reference file on its SKU and a Scene.
type storyboardFixture struct {
	*campaignFixture
	campaignID int64
}

func newStoryboardFixture(t *testing.T, opts ...func(*api.Config)) *storyboardFixture {
	f := &storyboardFixture{campaignFixture: newCampaignFixture(t, opts...)}
	f.e.seedReference(f.brandID, f.skuID, pngFile(t, 300, 300, 21))
	c, st := f.manager.createCampaign(f.brandID, f.body("Kampanye"))
	if st != http.StatusCreated {
		t.Fatalf("campaign: status %d", st)
	}
	f.campaignID = c.ID
	return f
}

func (f *storyboardFixture) ad(who *browser, message string, variants int) adDetailJSON {
	f.e.t.Helper()
	ad, st := who.createAd(f.brandID, f.campaignID, message, variants)
	if st != http.StatusCreated {
		f.e.t.Fatalf("create storyboard: status %d, %s", st, who.body)
	}
	return ad
}

func (f *storyboardFixture) versions(who *browser, ad adDetailJSON) []versionJSON {
	f.e.t.Helper()
	var out []versionJSON
	for _, v := range ad.Ad.Variants {
		sv, st := who.storyboard(f.brandID, v.StoryboardVersionID)
		if st != http.StatusOK {
			f.e.t.Fatalf("storyboard %d: status %d", v.StoryboardVersionID, st)
		}
		out = append(out, sv)
	}
	return out
}

func TestEditorCreatesOneAdAndXVariantsWithSharedAndOwnShots(t *testing.T) {
	f := newStoryboardFixture(t)
	ad := f.ad(f.other, "  Serum Rose bikin kulit lembap seharian ", 3)

	if ad.Ad.CoreMessage != "Serum Rose bikin kulit lembap seharian" || len(ad.Ad.Variants) != 3 || !ad.CanManage ||
		ad.Campaign.ID != f.campaignID || ad.Campaign.TargetDurationSeconds != 30 {
		t.Fatalf("ad: %+v", ad)
	}
	// The Variants inherit the Campaign's default Character Version and SKUs.
	if ad.Character.VersionID != f.version || ad.Character.Name != "Nadia" || len(ad.SKUs) != 1 || ad.SKUs[0].ID != f.skuID {
		t.Errorf("inherited pins: %+v %+v", ad.Character, ad.SKUs)
	}
	if st := f.other.do("GET", adsPath(f.brandID, f.campaignID), nil, nil); st != http.StatusOK || strings.Count(f.other.body, `"coreMessage"`) != 1 {
		t.Errorf("exactly one Ad: status %d, %s", st, f.other.body)
	}

	versions := f.versions(f.other, ad)
	want := []string{"hook", "product_reveal", "demonstration", "result_detail", "cta"}
	own := map[int64]bool{}
	for i, v := range versions {
		if !slices.Equal(v.roles(), want) || v.TotalSeconds != 20 || v.TargetSeconds != 30 || v.AdID != ad.Ad.ID || v.VariantID != ad.Ad.Variants[i].ID {
			t.Fatalf("variant %d storyboard: roles %v total %d target %d", i+1, v.roles(), v.TotalSeconds, v.TargetSeconds)
		}
		for j, s := range v.Shots {
			shared := s.Role != "hook" && s.Role != "cta"
			if shared != (s.VariantID == nil) || (!shared && *s.VariantID != v.VariantID) || s.Position != j+1 {
				t.Errorf("variant %d shot %s: owner %v position %d", i+1, s.Role, s.VariantID, s.Position)
			}
			if shared && (s.ID != versions[0].Shots[j].ID || s.UsedBy != 3) {
				t.Errorf("shared shot %s is not the same row in every Variant: %d vs %d, used by %d", s.Role, s.ID, versions[0].Shots[j].ID, s.UsedBy)
			}
			if !shared && (own[s.ID] || s.UsedBy != 1) {
				t.Errorf("variant %d %s is not its own Shot: %d used by %d", i+1, s.Role, s.ID, s.UsedBy)
			}
			own[s.ID] = own[s.ID] || !shared
			if s.SKU == nil || s.SKU.ID != f.skuID || s.SKUAsset == nil || s.SKUAsset.Version != 1 || s.ProductionRoute != "full_ai" || s.RouteChosen {
				t.Errorf("variant %d %s starts without the Ad's SKU, its newest reference file and the suggested route: %+v", i+1, s.Role, s)
			}
		}
	}
	// Hook and CTA are distinct Shots per Variant.
	if versions[0].Shots[0].ID == versions[1].Shots[0].ID || versions[0].Shots[4].ID == versions[2].Shots[4].ID {
		t.Error("hook or CTA shared between Variants")
	}

	// Everyone assigned reads it; only an Editor or Account Manager sees the form choices.
	for who, b := range map[string]*browser{"Account Manager": f.manager, "Client Viewer": f.viewer} {
		got, st := b.ad(f.brandID, f.campaignID, ad.Ad.ID)
		if st != http.StatusOK || len(got.Ad.Variants) != 3 || got.CanManage != (b == f.manager) {
			t.Errorf("%s reads the Ad: status %d, %+v", who, st, got)
		}
	}
	if v, _ := f.viewer.storyboard(f.brandID, versions[0].ID); v.Options != nil || v.CanManage {
		t.Errorf("the Client Viewer got edit options: %+v", v)
	}
	if v := versions[0]; v.Options == nil || len(v.Options.SKUs) != 1 || len(v.Options.SKUs[0].Assets) != 1 {
		t.Errorf("the Editor's form choices: %+v", v.Options)
	}
}

func TestAShotStartsWithoutAFileWhenTheSKUHasNoReferencePack(t *testing.T) {
	f := newCampaignFixture(t)
	c, _ := f.manager.createCampaign(f.brandID, f.body("Tanpa referensi"))
	ad, st := f.other.createAd(f.brandID, c.ID, "Pesan", 1)
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	v, _ := f.other.storyboard(f.brandID, ad.Ad.Variants[0].StoryboardVersionID)
	if s := v.Shots[0]; s.SKU == nil || s.SKU.ID != f.skuID || s.SKUAsset != nil {
		t.Errorf("first Shot: %+v", s)
	}
}

func TestStoryboardInputIsValidatedAndNothingIsCreatedOnRefusal(t *testing.T) {
	f := newStoryboardFixture(t)
	for name, c := range map[string]struct {
		message  string
		mode     string
		variants int
		field    string
	}{
		"empty core message": {"   ", "manual", 2, "coreMessage"},
		"too many variants":  {"Pesan", "manual", 11, "variants"},
		"no variants":        {"Pesan", "manual", 0, "variants"},
		"unknown mode":       {"Pesan", "robot", 2, "mode"},
	} {
		st := f.other.do("POST", adsPath(f.brandID, f.campaignID), map[string]any{"coreMessage": c.message, "mode": c.mode, "variants": c.variants}, nil)
		if st != http.StatusBadRequest || !strings.Contains(f.other.body, `"fields":["`+c.field+`"]`) {
			t.Errorf("%s: status %d, %s", name, st, f.other.body)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM ads`) + f.e.count(`SELECT count(*) FROM variants`) + f.e.count(`SELECT count(*) FROM shots`); n != 0 {
		t.Errorf("%d rows left behind by refused requests", n)
	}
}

func TestOnlyEditorAndAccountManagerWriteStoryboardsAndNoCostReachesTheClientViewer(t *testing.T) {
	f := newStoryboardFixture(t)
	ad := f.ad(f.manager, "Pesan", 2)
	version := ad.Ad.Variants[0].StoryboardVersionID
	shot := f.versions(f.manager, ad)[0].Shots[0].ID

	if _, st := f.viewer.createAd(f.brandID, f.campaignID, "Pesan", 1); st != http.StatusForbidden {
		t.Errorf("Client Viewer creates: status %d, want 403", st)
	}
	if _, st := f.viewer.editShot(f.brandID, version, shot, shotBody(f.skuID, 0)); st != http.StatusForbidden {
		t.Errorf("Client Viewer edits: status %d, want 403", st)
	}
	if _, st := f.viewer.duplicateShot(f.brandID, version, shot); st != http.StatusForbidden {
		t.Errorf("Client Viewer duplicates: status %d, want 403", st)
	}
	if st := f.viewer.removeShot(f.brandID, version, shot); st != http.StatusForbidden {
		t.Errorf("Client Viewer removes: status %d, want 403", st)
	}
	if _, st := f.viewer.spread(f.brandID, version); st != http.StatusForbidden {
		t.Errorf("Client Viewer spreads the duration: status %d", st)
	}
	if _, st := f.viewer.reorder(f.brandID, version, nil); st != http.StatusForbidden {
		t.Errorf("Client Viewer reorders: status %d, want 403", st)
	}

	// The estimate is information for staff: the Fake Provider's rates, in US$ micros. The shared Shots (4 + 6 + 4 s)
	// are charged once; each Variant adds its hook and CTA (3 + 3 s). Video US$0.10 a second, voice US$0.08 per 1,000
	// characters at 15 characters a second.
	var staff struct {
		Estimate struct {
			Currency         string `json:"currency"`
			SharedMicros     int64  `json:"sharedMicros"`
			PerVariantMicros int64  `json:"perVariantMicros"`
		} `json:"estimate"`
	}
	if st := f.other.do("GET", adsPath(f.brandID, f.campaignID), nil, &staff); st != http.StatusOK ||
		staff.Estimate.Currency != "USD" || staff.Estimate.SharedMicros != 1_416_800 || staff.Estimate.PerVariantMicros != 607_200 {
		t.Errorf("estimate: status %d, %+v", st, staff.Estimate)
	}
	for name, get := range map[string]func(){
		"list":    func() { f.viewer.do("GET", adsPath(f.brandID, f.campaignID), nil, nil) },
		"ad":      func() { f.viewer.ad(f.brandID, f.campaignID, ad.Ad.ID) },
		"version": func() { f.viewer.storyboard(f.brandID, version) },
	} {
		get()
		if strings.Contains(strings.ToLower(f.viewer.body), "cost") || strings.Contains(f.viewer.body, "Micros") || strings.Contains(f.viewer.body, "estimate") {
			t.Errorf("the Client Viewer's %s response mentions cost: %s", name, f.viewer.body)
		}
	}
	// Cost is never a gate: the storyboard is written whatever the estimate.
	if _, st := f.other.createAd(f.brandID, f.campaignID, "Pesan lain", 10); st != http.StatusCreated {
		t.Errorf("ten Variants: status %d", st)
	}
}

func TestEditingAShotChecksItsReferencesAndSuggestsARouteFromTheActionRisk(t *testing.T) {
	f := newStoryboardFixture(t)
	scene, _ := f.other.createScene(f.brandID, "Studio", "studio.png", pngFile(t, 300, 300, 31))
	ad := f.ad(f.other, "Pesan", 2)
	versions := f.versions(f.other, ad)
	v0, shot := versions[0], versions[0].Shots[1] // a shared Shot
	asset := v0.Options.SKUs[0].Assets[0].ID
	var sceneVersion int64
	for _, sc := range v0.Options.Scenes {
		if sc.ID == scene.ID {
			sceneVersion = sc.Versions[0].VersionID
		}
	}
	if sceneVersion == 0 {
		t.Fatalf("scene choices lack the new Scene: %+v", v0.Options.Scenes)
	}

	body := shotBody(f.skuID, asset)
	body["sceneVersionId"] = sceneVersion
	body["sourceAssetIds"] = []int64{asset}
	got, st := f.other.editShot(f.brandID, v0.ID, shot.ID, body)
	if st != http.StatusOK || got.DurationSeconds != 5 || got.Framing != "medium" || got.Action != "Presenter menunjukkan botol serum" || got.Dialogue != "Kulit lembap seharian." ||
		got.AudioMode != "talking" || got.Scene == nil || got.Scene.VersionID != sceneVersion || len(got.SourceAssets) != 1 || got.SKUAsset == nil || got.SKUAsset.ID != asset {
		t.Fatalf("edit: status %d, %+v", st, got)
	}
	// A Shot the Ad owns is shared, so the other Variant sees the change.
	if other, _ := f.other.storyboard(f.brandID, versions[1].ID); other.Shots[1].Action != "Presenter menunjukkan botol serum" || other.TotalSeconds != 21 {
		t.Errorf("the other Variant: %+v", other.Shots[1])
	}

	// The route follows the action's risk until it is chosen: contact and application go to Real Footage, a moving
	// product to Hybrid, anything else to Full-AI. A chosen route stays whatever the action says.
	for action, route := range map[string]string{
		"Tangan memegang botol lalu mengoleskan serum ke pipi": "real_footage",
		"Close-up logo dan label di botol":                     "real_footage",
		"Serum dituang pelan ke pipet":                         "hybrid",
		"Presenter bicara ke kamera di dapur":                  "full_ai",
		"Presenter menunjukkan clip dan slip kain":             "full_ai",
		"": "full_ai",
	} {
		body["action"] = action
		if got, st := f.other.editShot(f.brandID, v0.ID, shot.ID, body); st != http.StatusOK || got.ProductionRoute != route || got.SuggestedRoute != route || got.RouteChosen {
			t.Errorf("action %q: status %d, route %q suggested %q chosen %v, want %q", action, st, got.ProductionRoute, got.SuggestedRoute, got.RouteChosen, route)
		}
	}
	body["action"], body["productionRoute"] = "Tangan memegang botol", "motion_transfer"
	if got, _ := f.other.editShot(f.brandID, v0.ID, shot.ID, body); got.ProductionRoute != "motion_transfer" || got.SuggestedRoute != "real_footage" || !got.RouteChosen {
		t.Errorf("a chosen route: %+v", got)
	}

	// Each reference is checked: the SKU must be the Ad's, files must be of that SKU, the Scene version the Brand's.
	otherBrand := f.admin.createBrand(f.admin.createClient("Glow Lab").ID, "Glow Skin")
	foreignSKU, foreignAsset, foreignScene := f.foreignMaterial(otherBrand.ID)
	for field, change := range map[string]map[string]any{
		"durationSeconds": {"durationSeconds": 0},
		"framing":         {"framing": "dutch"},
		"audioMode":       {"audioMode": "music"},
		"productionRoute": {"productionRoute": "magic"},
		"action":          {"action": strings.Repeat("a", 1001)},
		"skuId":           {"skuId": foreignSKU, "skuAssetId": nil},
		"skuAssetId":      {"skuAssetId": foreignAsset},
		"sourceAssetIds":  {"sourceAssetIds": []int64{foreignAsset}},
		"sceneVersionId":  {"sceneVersionId": foreignScene},
	} {
		bad := shotBody(f.skuID, asset)
		for k, v := range change {
			bad[k] = v
		}
		if _, st := f.other.editShot(f.brandID, v0.ID, shot.ID, bad); st != http.StatusBadRequest || !strings.Contains(f.other.body, `"`+field+`"`) {
			t.Errorf("%s: status %d, %s", field, st, f.other.body)
		}
	}
	// Files need a SKU.
	noSKU := shotBody(f.skuID, asset)
	noSKU["skuId"] = nil
	if _, st := f.other.editShot(f.brandID, v0.ID, shot.ID, noSKU); st != http.StatusBadRequest {
		t.Errorf("a file without a SKU: status %d", st)
	}
	noSKU["skuAssetId"] = nil
	if got, st := f.other.editShot(f.brandID, v0.ID, shot.ID, noSKU); st != http.StatusOK || got.SKU != nil || got.SKUAsset != nil {
		t.Errorf("no SKU yet: status %d, %+v", st, got)
	}
}

// foreignMaterial gives another Brand a SKU with a reference file and a Scene version, and returns their ids.
func (f *storyboardFixture) foreignMaterial(brandID int64) (skuID, assetID, sceneVersionID int64) {
	f.e.t.Helper()
	_, skuID = f.e.seedCatalog(brandID)
	f.e.seedReference(brandID, skuID, pngFile(f.e.t, 300, 300, 22))
	editor := f.e.joined(f.admin, brandID, "editor@glow.test", "editor")
	editor.createScene(brandID, "Kafe", "cafe.png", pngFile(f.e.t, 300, 300, 23))
	for q, dst := range map[string]*int64{
		fmt.Sprintf(`SELECT id FROM reference_files WHERE brand_id = %d`, brandID): &assetID,
		fmt.Sprintf(`SELECT id FROM scene_versions WHERE brand_id = %d`, brandID):  &sceneVersionID,
	} {
		if err := f.e.pool.QueryRow(f.e.t.Context(), q).Scan(dst); err != nil {
			f.e.t.Fatal(err)
		}
	}
	return skuID, assetID, sceneVersionID
}

func TestReorderingAndDuplicatingShotsChangeOnlyThisVariantsStoryboard(t *testing.T) {
	f := newStoryboardFixture(t)
	ad := f.ad(f.other, "Pesan", 2)
	vs := f.versions(f.other, ad)
	a, b := vs[0], vs[1]

	// Move the CTA to the front of Variant 1 only.
	ids := a.shotIDs()
	order := append([]int64{ids[4]}, ids[:4]...)
	got, st := f.other.reorder(f.brandID, a.ID, order)
	if st != http.StatusOK || !slices.Equal(got.shotIDs(), order) || got.Shots[0].Role != "cta" || got.Shots[0].Position != 1 || got.Shots[4].Position != 5 {
		t.Fatalf("reorder: status %d, %v", st, got.shotIDs())
	}
	if again, _ := f.other.storyboard(f.brandID, b.ID); !slices.Equal(again.shotIDs(), b.shotIDs()) {
		t.Errorf("Variant 2 moved: %v, want %v", again.shotIDs(), b.shotIDs())
	}
	for name, bad := range map[string][]int64{"missing a Shot": order[:4], "a repeat": append(slices.Clone(order[:4]), order[0]), "a stranger": append(slices.Clone(order[:4]), b.Shots[4].ID), "empty": {}} {
		if _, st := f.other.reorder(f.brandID, a.ID, bad); st != http.StatusBadRequest || !strings.Contains(f.other.body, `"shotIds"`) {
			t.Errorf("%s: status %d, %s", name, st, f.other.body)
		}
	}

	// Duplicate the shared demonstration Shot in Variant 1: the copy sits right after it, belongs to Variant 1 alone.
	demo := a.Shots[2]
	body := shotBody(f.skuID, 0)
	body["action"] = "Oleskan serum ke pipi"
	f.other.editShot(f.brandID, a.ID, demo.ID, body)
	copied, st := f.other.duplicateShot(f.brandID, a.ID, demo.ID)
	if st != http.StatusCreated || copied.ID == demo.ID || copied.Role != "demonstration" || copied.VariantID == nil || *copied.VariantID != a.VariantID ||
		copied.Action != "Oleskan serum ke pipi" || copied.ProductionRoute != "real_footage" || copied.UsedBy != 1 {
		t.Fatalf("duplicate: status %d, %+v", st, copied)
	}
	after, _ := f.other.storyboard(f.brandID, a.ID)
	if after.Shots[4].ID != copied.ID || after.Shots[3].ID != demo.ID || len(after.Shots) != 6 || after.TotalSeconds != 24 {
		t.Errorf("the copy's place: %v, total %d", after.shotIDs(), after.TotalSeconds)
	}
	for i, s := range after.Shots {
		if s.Position != i+1 {
			t.Errorf("positions are not contiguous: %v", after.shotIDs())
		}
	}
	if other, _ := f.other.storyboard(f.brandID, b.ID); len(other.Shots) != 5 {
		t.Errorf("Variant 2 gained the copy: %v", other.shotIDs())
	}
	// A copy is its own Shot: editing it leaves the shared original alone.
	body["action"] = "Tuang serum"
	f.other.editShot(f.brandID, a.ID, copied.ID, body)
	if orig, _ := f.other.storyboard(f.brandID, b.ID); orig.Shots[2].Action != "Oleskan serum ke pipi" {
		t.Errorf("the original changed: %+v", orig.Shots[2])
	}

	// A version holds at most 20 Shots; the draft is never grown without bound.
	var last int
	for i := 0; i < 20; i++ {
		_, last = f.other.duplicateShot(f.brandID, a.ID, demo.ID)
		if last != http.StatusCreated {
			break
		}
	}
	if last != http.StatusConflict || !strings.Contains(f.other.body, "shot_limit") {
		t.Errorf("the 21st Shot: status %d, %s", last, f.other.body)
	}
}

func TestStoryboardResourcesStayInTheirBrand(t *testing.T) {
	f := newStoryboardFixture(t)
	ad := f.ad(f.other, "Pesan", 1)
	v := f.versions(f.other, ad)[0]
	other := f.admin.createBrand(f.admin.createClient("Glow Lab").ID, "Glow Skin")
	intruder := f.e.joined(f.admin, other.ID, "editor@glow.test", "editor")

	// Another Brand's Editor, through their own Brand or through this one, finds nothing.
	for name, st := range map[string]int{
		"read the Ad through their Brand":      statusOf(intruder.ad(other.ID, f.campaignID, ad.Ad.ID)),
		"list the Ads through their Brand":     intruder.do("GET", adsPath(other.ID, f.campaignID), nil, nil),
		"create an Ad through their Brand":     statusOf(intruder.createAd(other.ID, f.campaignID, "Pesan", 1)),
		"read the version through their Brand": statusOf(intruder.storyboard(other.ID, v.ID)),
		"read this Brand's version":            statusOf(intruder.storyboard(f.brandID, v.ID)),
		"edit a Shot through their Brand":      statusOf(intruder.editShot(other.ID, v.ID, v.Shots[0].ID, shotBody(f.skuID, 0))),
		"duplicate a Shot through their Brand": statusOf(intruder.duplicateShot(other.ID, v.ID, v.Shots[0].ID)),
		"remove a Shot through their Brand":    intruder.removeShot(other.ID, v.ID, v.Shots[0].ID),
		"reorder through their Brand":          statusOf(intruder.reorder(other.ID, v.ID, v.shotIDs())),
		"spread the duration through theirs":   statusOf(intruder.spread(other.ID, v.ID)),
		"edit this Brand's Shot":               statusOf(intruder.editShot(f.brandID, v.ID, v.Shots[0].ID, shotBody(f.skuID, 0))),
	} {
		if st != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", name, st)
		}
	}
	// A Shot of another version of the same Brand is not found through this one.
	ad2 := f.ad(f.other, "Pesan dua", 1)
	v2 := f.versions(f.other, ad2)[0]
	if _, st := f.other.editShot(f.brandID, v.ID, v2.Shots[0].ID, shotBody(f.skuID, 0)); st != http.StatusNotFound {
		t.Errorf("a Shot of another version: status %d, want 404", st)
	}
}

func statusOf[T any](_ T, status int) int { return status }

func TestStoryboardWritesAreAudited(t *testing.T) {
	f := newStoryboardFixture(t)
	ad := f.ad(f.other, "Pesan", 1)
	v := f.versions(f.other, ad)[0]
	f.other.editShot(f.brandID, v.ID, v.Shots[0].ID, shotBody(f.skuID, 0))
	f.other.reorder(f.brandID, v.ID, v.shotIDs())
	f.other.duplicateShot(f.brandID, v.ID, v.Shots[0].ID)
	f.viewer.createAd(f.brandID, f.campaignID, "Ditolak", 1)
	got := f.e.auditActions(f.brandID, "storyboard.")
	got = append(got, f.e.auditActions(f.brandID, "shot.")...)
	if !slices.Equal(got, []string{"storyboard.created", "storyboard.reordered", "shot.updated", "shot.duplicated"}) {
		t.Errorf("audit actions %v", got)
	}
}

// oneWins runs both writes at once and returns the index of the one that got 200; the other must get 409 storyboard_changed.
func oneWins(t *testing.T, people [2]*browser, write func(i int) int) int {
	t.Helper()
	var statuses [2]int
	var wg sync.WaitGroup
	for i := range people {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = write(i)
		}()
	}
	wg.Wait()
	winner := slices.Index(statuses[:], http.StatusOK)
	if winner < 0 || statuses[1-winner] != http.StatusConflict || !strings.Contains(people[1-winner].body, `"storyboard_changed"`) {
		t.Fatalf("statuses %v, bodies %s | %s: want one 200 and one 409 storyboard_changed", statuses, people[0].body, people[1].body)
	}
	return winner
}

func TestOneOfTwoConcurrentEditsOfTheSameShotIsRefused(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.versions(f.other, f.ad(f.other, "Pesan", 2))
	people := [2]*browser{f.other, f.manager}
	for name, versions := range map[string][2]int64{"in one Variant": {vs[0].ID, vs[0].ID}, "through two Variants that share it": {vs[0].ID, vs[1].ID}} {
		now, _ := f.other.storyboard(f.brandID, vs[0].ID)
		shot := now.Shots[2] // shared by both Variants
		actions := [2]string{name + ", tulisan Editor", name + ", tulisan Account Manager"}
		stale := shotBody(f.skuID, 0)
		stale["baseVersion"] = shot.Version
		winner := oneWins(t, people, func(i int) int {
			body := maps.Clone(stale)
			body["action"] = actions[i]
			_, st := people[i].editShot(f.brandID, versions[i], shot.ID, body)
			return st
		})
		after, _ := f.other.storyboard(f.brandID, vs[0].ID)
		if got := after.Shots[2]; got.Action != actions[winner] || got.Version == shot.Version {
			t.Errorf("%s: %q at version %d, want the winner's %q", name, got.Action, got.Version, actions[winner])
		}
		if after.OrderVersion != now.OrderVersion {
			t.Errorf("%s: a changed Shot made the order stale", name)
		}

		// The refused person edits again from the latest version.
		stale["baseVersion"] = after.Shots[2].Version
		if _, st := people[1-winner].editShot(f.brandID, vs[0].ID, shot.ID, stale); st != http.StatusOK {
			t.Errorf("%s: edit of the latest version: status %d", name, st)
		}
	}
	// Stale comes first: no point in correcting a field of an edit that is refused anyway.
	invalid := shotBody(f.skuID, 0)
	invalid["baseVersion"], invalid["durationSeconds"] = vs[0].Shots[2].Version, 0
	if _, st := f.other.editShot(f.brandID, vs[0].ID, vs[0].Shots[2].ID, invalid); st != http.StatusConflict {
		t.Errorf("a stale edit with an invalid field: status %d, %s", st, f.other.body)
	}
	missing := shotBody(f.skuID, 0)
	missing["baseVersion"] = nil
	if _, st := f.other.editShot(f.brandID, vs[0].ID, vs[0].Shots[2].ID, missing); st != http.StatusBadRequest || !strings.Contains(f.other.body, `"baseVersion"`) {
		t.Errorf("no baseVersion: status %d, %s", st, f.other.body)
	}
}

// The first save forks the used Shot, so the second names a Shot the draft no longer lists: still a stale write, not a 404.
func TestAnEditOfAShotSomeoneElseJustForkedIsRefusedAsStale(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))
	if _, st := f.other.lockStoryboard(f.brandID, vs[0].ID); st != http.StatusOK {
		t.Fatalf("lock: status %d", st)
	}
	draft, shared := vs[1], vs[1].Shots[1]
	body := shotBody(f.skuID, 0)
	body["baseVersion"], body["action"] = shared.Version, "Aksi Editor"
	fork, st := f.other.editShot(f.brandID, draft.ID, shared.ID, body)
	if st != http.StatusCreated {
		t.Fatalf("fork: status %d, %s", st, f.other.body)
	}
	body["action"] = "Aksi Account Manager"
	if _, st := f.manager.editShot(f.brandID, draft.ID, shared.ID, body); st != http.StatusConflict || !strings.Contains(f.manager.body, `"storyboard_changed"`) {
		t.Errorf("edit of the replaced Shot: status %d, %s", st, f.manager.body)
	}
	if _, st := f.manager.reorderFrom(f.brandID, draft.ID, draft.OrderVersion, draft.shotIDs()); st != http.StatusConflict {
		t.Errorf("order that lists the replaced Shot: status %d, %s", st, f.manager.body)
	}
	if now, _ := f.other.storyboard(f.brandID, draft.ID); now.Shots[1].ID != fork.ID || now.Shots[1].Action != "Aksi Editor" {
		t.Errorf("the refused edit changed the draft: %+v", now.Shots[1])
	}
}

func TestOneOfTwoConcurrentReordersIsRefused(t *testing.T) {
	f := newStoryboardFixture(t)
	v := f.versions(f.other, f.ad(f.other, "Pesan", 1))[0]
	people := [2]*browser{f.other, f.manager}
	ids := v.shotIDs()
	orders := [2][]int64{{ids[1], ids[0], ids[2], ids[3], ids[4]}, {ids[0], ids[1], ids[2], ids[4], ids[3]}}
	winner := oneWins(t, people, func(i int) int {
		_, st := people[i].reorderFrom(f.brandID, v.ID, v.OrderVersion, orders[i])
		return st
	})
	now, _ := f.other.storyboard(f.brandID, v.ID)
	if !slices.Equal(now.shotIDs(), orders[winner]) {
		t.Errorf("order %v, want the winner's %v", now.shotIDs(), orders[winner])
	}

	// A copy changes what the order lists, so an order from before it is stale too.
	if _, st := f.other.duplicateShot(f.brandID, v.ID, ids[2]); st != http.StatusCreated {
		t.Fatalf("duplicate: status %d", st)
	}
	if _, st := f.manager.reorderFrom(f.brandID, v.ID, now.OrderVersion, ids); st != http.StatusConflict {
		t.Errorf("order from before the copy: status %d, %s", st, f.manager.body)
	}
	if _, st := f.other.reorderFrom(f.brandID, v.ID, 0, ids); st != http.StatusBadRequest || !strings.Contains(f.other.body, `"baseVersion"`) {
		t.Errorf("no baseVersion: status %d, %s", st, f.other.body)
	}
}
