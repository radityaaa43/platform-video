package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/api"
)

type campaignCharacterJSON struct {
	VersionID   int64  `json:"versionId"`
	CharacterID int64  `json:"characterId"`
	Name        string `json:"name"`
	Version     int32  `json:"version"`
	AgencyOwned bool   `json:"agencyOwned"`
}

type campaignSKUJSON struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ProductName string `json:"productName"`
}

type campaignJSON struct {
	ID                    int64                 `json:"id"`
	Name                  string                `json:"name"`
	Goal                  string                `json:"goal"`
	Audience              string                `json:"audience"`
	Channels              []string              `json:"channels"`
	TargetDurationSeconds int                   `json:"targetDurationSeconds"`
	Language              string                `json:"language"`
	Tone                  string                `json:"tone"`
	CTA                   string                `json:"cta"`
	Deadline              string                `json:"deadline"`
	DeliverableTarget     int                   `json:"deliverableTarget"`
	DeliverablesDelivered int                   `json:"deliverablesDelivered"`
	DefaultCharacter      campaignCharacterJSON `json:"defaultCharacter"`
	SKUs                  []campaignSKUJSON     `json:"skus"`
}

type campaignListJSON struct {
	Brand     brandJSON      `json:"brand"`
	CanManage bool           `json:"canManage"`
	Campaigns []campaignJSON `json:"campaigns"`
}

type campaignOptionsJSON struct {
	Characters []campaignCharacterJSON `json:"characters"`
	SKUs       []campaignSKUJSON       `json:"skus"`
}

func campaignBody(name string, versionID int64, skuIDs ...int64) map[string]any {
	return map[string]any{
		"name": name, "goal": "Naikkan penjualan serum baru", "audience": "Perempuan 25-34 tahun di kota besar",
		"channels": []string{"instagram", "tiktok"}, "targetDurationSeconds": 30, "language": "id", "tone": "Hangat dan jujur",
		"cta": "Beli sekarang di toko resmi", "deadline": "2027-01-31", "deliverableTarget": 6,
		"defaultCharacterVersionId": versionID, "skuIds": skuIDs,
	}
}

func (b *browser) createCampaign(brandID int64, body any) (campaignJSON, int) {
	b.e.t.Helper()
	var c campaignJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/campaigns", brandID), body, &c)
	return c, st
}

func (b *browser) editCampaign(brandID, campaignID int64, body any) (campaignJSON, int) {
	b.e.t.Helper()
	var c campaignJSON
	st := b.do("PUT", fmt.Sprintf("/api/v1/brands/%d/campaigns/%d", brandID, campaignID), body, &c)
	return c, st
}

func (b *browser) campaigns(brandID int64) (campaignListJSON, int) {
	b.e.t.Helper()
	var l campaignListJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/campaigns", brandID), nil, &l)
	return l, st
}

func (b *browser) campaign(brandID, campaignID int64) (campaignJSON, int) {
	b.e.t.Helper()
	var out struct {
		Campaign campaignJSON `json:"campaign"`
	}
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/campaigns/%d", brandID, campaignID), nil, &out)
	return out.Campaign, st
}

func (b *browser) campaignOptions(brandID int64) (campaignOptionsJSON, int) {
	b.e.t.Helper()
	var o campaignOptionsJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/campaigns/options", brandID), nil, &o)
	return o, st
}

// lockedCharacterVersion makes a locked Character Version in the Brand through the gate and returns its ID.
func (e *env) lockedCharacterVersion(editor *browser, brandID int64) int64 {
	e.t.Helper()
	scene, _ := editor.createScene(brandID, "Dapur", "kitchen.png", pngFile(e.t, 300, 300, 2))
	e.passGate(editor, brandID, scene.ID)
	list, _ := editor.characters(brandID)
	return list.Characters[0].Versions[0].ID
}

func TestAccountManagerCreatesAndEditsACampaignWithTheBrief(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	version := e.lockedCharacterVersion(editor, brandID)
	var skuA, skuB int64
	p, _ := manager.createProduct(brandID, "Serum")
	a, _ := manager.createSKU(brandID, p.ID, "Serum 30 ml")
	b, _ := manager.createSKU(brandID, p.ID, "Serum 50 ml")
	skuA, skuB = a.ID, b.ID

	c, st := manager.createCampaign(brandID, campaignBody("  Peluncuran Serum ", version, skuA))
	if st != http.StatusCreated || c.Name != "Peluncuran Serum" || c.Goal != "Naikkan penjualan serum baru" || len(c.Channels) != 2 ||
		c.TargetDurationSeconds != 30 || c.Language != "id" || c.Deadline != "2027-01-31" || c.DeliverableTarget != 6 || c.DeliverablesDelivered != 0 ||
		c.DefaultCharacter.VersionID != version || c.DefaultCharacter.Name != "Nadia" || c.DefaultCharacter.Version != 1 || c.DefaultCharacter.AgencyOwned ||
		len(c.SKUs) != 1 || c.SKUs[0].ID != skuA || c.SKUs[0].ProductName != "Serum" {
		t.Fatalf("create: status %d, %+v", st, c)
	}

	edit := campaignBody("Peluncuran Serum 2", version, skuA, skuB)
	edit["goal"], edit["deliverableTarget"] = "Perkenalkan dua ukuran", 8
	got, st := manager.editCampaign(brandID, c.ID, edit)
	if st != http.StatusOK || got.ID != c.ID || got.Name != "Peluncuran Serum 2" || got.Goal != "Perkenalkan dua ukuran" || got.DeliverableTarget != 8 || len(got.SKUs) != 2 {
		t.Fatalf("edit: status %d, %+v", st, got)
	}

	// Everyone assigned on the Brand reads the brief, in the list and on its own.
	for who, r := range map[string]*browser{"Account Manager": manager, "Editor": editor, "Client Viewer": viewer} {
		list, st := r.campaigns(brandID)
		if st != http.StatusOK || list.CanManage != (who == "Account Manager") || len(list.Campaigns) != 1 || list.Campaigns[0].ID != c.ID || list.Campaigns[0].Goal != "Perkenalkan dua ukuran" {
			t.Errorf("%s lists: status %d, %+v", who, st, list)
		}
		one, st := r.campaign(brandID, c.ID)
		if st != http.StatusOK || one.Name != "Peluncuran Serum 2" || len(one.SKUs) != 2 || one.DefaultCharacter.VersionID != version {
			t.Errorf("%s reads: status %d, %+v", who, st, one)
		}
	}
}

// campaignFixture is a Brand with an Account Manager, an Editor and a Client Viewer, one SKU and a locked Character Version.
type campaignFixture struct {
	e                     *env
	brandID, skuID        int64
	version               int64
	admin, manager, other *browser // other is the Editor
	viewer                *browser
}

func newCampaignFixture(t *testing.T, opts ...func(*api.Config)) *campaignFixture {
	e := newEnv(t, opts...)
	brandID, skuID, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	return &campaignFixture{e: e, brandID: brandID, skuID: skuID, version: e.lockedCharacterVersion(editor, brandID), admin: admin, manager: manager, other: editor, viewer: viewer}
}

func (f *campaignFixture) body(name string) map[string]any {
	return campaignBody(name, f.version, f.skuID)
}

func TestCampaignBriefFieldsAreValidated(t *testing.T) {
	f := newCampaignFixture(t)
	cases := map[string]map[string]any{
		"name": {"name": " "}, "goal": {"goal": ""}, "audience": {"audience": ""}, "channels": {"channels": []string{}},
		"targetDurationSeconds": {"targetDurationSeconds": 0}, "language": {"language": "fr"}, "tone": {"tone": ""}, "cta": {"cta": " "},
		"deadline": {"deadline": "31-01-2027"}, "deliverableTarget": {"deliverableTarget": 0}, "skuIds": {"skuIds": []int64{}},
		"defaultCharacterVersionId": {"defaultCharacterVersionId": 0},
	}
	for field, change := range cases {
		body := f.body("Kampanye")
		for k, v := range change {
			body[k] = v
		}
		if _, st := f.manager.createCampaign(f.brandID, body); st != http.StatusBadRequest || !strings.Contains(f.manager.body, `"fields":["`+field+`"]`) {
			t.Errorf("%s: status %d, %s", field, st, f.manager.body)
		}
	}
	body := f.body("Kampanye")
	body["channels"] = []string{"myspace"}
	if _, st := f.manager.createCampaign(f.brandID, body); st != http.StatusBadRequest {
		t.Errorf("unknown channel: status %d", st)
	}
	if _, st := f.manager.createCampaign(f.brandID, f.body("Kampanye")); st != http.StatusCreated {
		t.Fatalf("valid: status %d", st)
	}
	if _, st := f.manager.createCampaign(f.brandID, f.body(" kampanye ")); st != http.StatusConflict {
		t.Errorf("same name ignoring case: status %d, want 409", st)
	}
}

func TestCampaignPinsOnlyALockedCharacterVersionTheBrandMayUse(t *testing.T) {
	f := newCampaignFixture(t)
	png := pngFile(t, 300, 300, 1)

	// A draft of the Brand's own Character is refused with 409; one that is not the Brand's at all is just an unknown id.
	draft, _ := f.other.createCharacter(f.brandID, "Rani", "", "rani.png", png)
	if _, st := f.manager.createCampaign(f.brandID, campaignBody("Draf", draft.Versions[0].ID, f.skuID)); st != http.StatusConflict || !strings.Contains(f.manager.body, "character_version_not_locked") {
		t.Errorf("draft version: status %d, %s", st, f.manager.body)
	}
	otherBrand := f.admin.createBrand(f.admin.createClient("Glow Lab").ID, "Glow Skin")
	foreign, _ := f.e.joined(f.admin, otherBrand.ID, "editor@glow.test", "editor").createCharacter(otherBrand.ID, "Sari", "", "sari.png", png)
	f.e.lockSQL(foreign.ID)
	if _, st := f.manager.createCampaign(f.brandID, campaignBody("Asing", foreign.Versions[0].ID, f.skuID)); st != http.StatusBadRequest || !strings.Contains(f.manager.body, "defaultCharacterVersionId") {
		t.Errorf("another Brand's version: status %d, %s", st, f.manager.body)
	}

	// An Agency-owned version needs a valid Usage Grant, and stops being offered when the grant is revoked or ends.
	agency, _ := f.admin.createCharacterAt("/api/v1/agency/characters", "Maya", "", "maya.png", png)
	f.e.lockSQL(agency.ID)
	agencyVersion := agency.Versions[0].ID
	pin := func(name string) int {
		_, st := f.manager.createCampaign(f.brandID, campaignBody(name, agencyVersion, f.skuID))
		return st
	}
	offered := func() bool {
		o, _ := f.manager.campaignOptions(f.brandID)
		return slices.ContainsFunc(o.Characters, func(c campaignCharacterJSON) bool { return c.VersionID == agencyVersion })
	}
	if st := pin("Tanpa izin"); st != http.StatusBadRequest || offered() {
		t.Fatalf("Agency version without a grant: status %d, offered %v", st, offered())
	}
	grant, st := f.manager.createGrant(f.brandID, grantBody("character", agency.ID))
	if st != http.StatusCreated {
		t.Fatalf("grant: status %d", st)
	}
	if st := pin("Dengan izin"); st != http.StatusCreated || !offered() {
		t.Fatalf("Agency version with a grant: status %d, offered %v", st, offered())
	}
	one, _ := f.manager.campaigns(f.brandID)
	if len(one.Campaigns) != 1 || !one.Campaigns[0].DefaultCharacter.AgencyOwned || one.Campaigns[0].DefaultCharacter.Name != "Maya" {
		t.Errorf("the pinned Agency Character: %+v", one.Campaigns)
	}
	if _, st := f.manager.revokeGrant(f.brandID, grant.ID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	if st := pin("Izin dicabut"); st != http.StatusBadRequest || offered() {
		t.Errorf("revoked grant: status %d, offered %v", st, offered())
	}
	// A Campaign that already pins the version stays editable once the grant is gone; only a new pin needs the grant.
	keep := campaignBody("Dengan izin", agencyVersion, f.skuID)
	keep["goal"] = "Tujuan baru"
	if got, st := f.manager.editCampaign(f.brandID, one.Campaigns[0].ID, keep); st != http.StatusOK || got.Goal != "Tujuan baru" {
		t.Errorf("edit that keeps the pin after the grant was revoked: status %d", st)
	}
	if _, st := f.manager.editCampaign(f.brandID, one.Campaigns[0].ID, f.body("Dengan izin")); st != http.StatusOK {
		t.Errorf("re-pin to the Brand's own version: status %d", st)
	}
	if _, st := f.manager.editCampaign(f.brandID, one.Campaigns[0].ID, keep); st != http.StatusBadRequest {
		t.Errorf("re-pin to the Agency version without a grant: status %d, want 400", st)
	}
	for name, period := range map[string][2]string{"ended": {"2026-11-01T00:00:00Z", "2026-12-01T00:00:00Z"}, "not started": {"2027-01-01T00:00:00Z", "2027-02-01T00:00:00Z"}} {
		g := grantBody("character", agency.ID)
		g["validFrom"], g["validUntil"] = period[0], period[1]
		if _, st := f.manager.createGrant(f.brandID, g); st != http.StatusCreated {
			t.Fatalf("%s grant: status %d", name, st)
		}
		if st := pin("Izin " + name); st != http.StatusBadRequest || offered() {
			t.Errorf("%s grant: status %d, offered %v", name, st, offered())
		}
	}
	// A Voice grant does not cover the face.
	if _, st := f.manager.createGrant(f.brandID, grantBody("voice", agency.ID)); st != http.StatusCreated {
		t.Fatalf("voice grant: status %d", st)
	}
	if st := pin("Izin suara"); st != http.StatusBadRequest {
		t.Errorf("voice grant: status %d", st)
	}
}

func TestCampaignSKUsMustBelongToTheBrand(t *testing.T) {
	f := newCampaignFixture(t)
	other := f.admin.createBrand(f.admin.createClient("Glow Lab").ID, "Glow Skin")
	_, foreignSKU := f.e.seedCatalog(other.ID)
	body := campaignBody("Kampanye", f.version, f.skuID, foreignSKU)
	if _, st := f.manager.createCampaign(f.brandID, body); st != http.StatusBadRequest || !strings.Contains(f.manager.body, `"skuIds"`) {
		t.Errorf("another Brand's SKU: status %d, %s", st, f.manager.body)
	}
	c, st := f.manager.createCampaign(f.brandID, f.body("Kampanye"))
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	if _, st := f.manager.editCampaign(f.brandID, c.ID, body); st != http.StatusBadRequest {
		t.Errorf("edit with another Brand's SKU: status %d", st)
	}
	if got, _ := f.manager.campaign(f.brandID, c.ID); len(got.SKUs) != 1 || got.SKUs[0].ID != f.skuID {
		t.Errorf("a refused edit changed the SKUs: %+v", got.SKUs)
	}
}

func TestOnlyAnAccountManagerChangesCampaignsAndNoRoleSeesCost(t *testing.T) {
	f := newCampaignFixture(t)
	c, _ := f.manager.createCampaign(f.brandID, f.body("Kampanye"))
	for who, b := range map[string]*browser{"Editor": f.other, "Client Viewer": f.viewer} {
		if _, st := b.createCampaign(f.brandID, f.body("Lain")); st != http.StatusForbidden {
			t.Errorf("%s creates: status %d, want 403", who, st)
		}
		if _, st := b.editCampaign(f.brandID, c.ID, f.body("Lain")); st != http.StatusForbidden {
			t.Errorf("%s edits: status %d, want 403", who, st)
		}
		if _, st := b.campaignOptions(f.brandID); st != http.StatusForbidden {
			t.Errorf("%s reads the form options: status %d, want 403", who, st)
		}
	}
	// What a Client Viewer receives carries no cost field.
	f.viewer.campaigns(f.brandID)
	if strings.Contains(strings.ToLower(f.viewer.body), "cost") {
		t.Errorf("the Client Viewer's response mentions cost: %s", f.viewer.body)
	}
}

func TestCampaignCreationAndEditsAreAudited(t *testing.T) {
	f := newCampaignFixture(t)
	c, _ := f.manager.createCampaign(f.brandID, f.body("Kampanye"))
	f.manager.editCampaign(f.brandID, c.ID, f.body("Kampanye baru"))
	if got := f.e.auditActions(f.brandID, "campaign."); !slices.Equal(got, []string{"campaign.created", "campaign.updated"}) {
		t.Errorf("audit actions %v", got)
	}
	f.viewer.createCampaign(f.brandID, f.body("Ditolak"))
	if got := f.e.auditActions(f.brandID, "campaign."); len(got) != 2 {
		t.Errorf("a refused creation left an entry: %v", got)
	}
}

// lockSQL locks the only version of a Character straight in the database: no route locks an Agency-owned Character
// yet, and the gate itself is proven elsewhere. A locked version has passed that gate, so it also carries the Voice
// Version its gate recorded (Indonesian), which a Talking Shot's audio is made from.
func (e *env) lockSQL(characterID int64) {
	e.t.Helper()
	if _, err := e.pool.Exec(e.t.Context(), `UPDATE character_versions SET locked_by = created_by, locked_at = now() WHERE character_id = $1`, characterID); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.pool.Exec(e.t.Context(), `WITH cv AS (SELECT id, brand_id, created_by FROM character_versions WHERE character_id = $1),
		v AS (INSERT INTO voices (brand_id, name, created_by) SELECT brand_id, 'Suara ' || $1::text, created_by FROM cv RETURNING id, brand_id, created_by),
		vv AS (INSERT INTO voice_versions (brand_id, voice_id, version, language, object_key, original_filename, content_type, size_bytes, sha256, created_by,
				provider, provider_voice_id)
			SELECT brand_id, id, 1, 'id', 'voices/sample', 'sample.wav', 'audio/wave', 1, repeat('0', 64), created_by, 'elevenlabs', 'TestVoiceSample01' FROM v RETURNING id)
		INSERT INTO character_checks (brand_id, character_version_id, check_key, voice_version_id, recorded_by)
		SELECT cv.brand_id, cv.id, 'voice_version', vv.id, cv.created_by FROM cv, vv`, characterID); err != nil {
		e.t.Fatal(err)
	}
}
