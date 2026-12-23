package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The pilot isolation acceptance for M2 step 1 (ticket #12): every read and write path, for every role, on every
// Brand of the pilot shape (Client A with Brands A1 and A2, Client B with Brand B1), answers with the ADR 0008
// status. The per-feature tests prove each rule; this matrix proves they hold together.

var pilotBrands = []string{"A1", "A2", "B1"}

// pilotCell is what one person may do on one Brand. content is "-" (no assignment: the Brand does not exist
// for them), "r" (read and download only) or "rw" (also changes Products, SKUs and imports). staff is who may
// invite, revoke and assign: "" (nobody), "am" (non-Account-Manager roles) or "admin" (every role).
type pilotCell struct{ content, staff string }

type pilotPerson struct {
	name   string
	grants [][2]string // Brand, role
	cells  [3]pilotCell
}

var pilotPeople = []pilotPerson{
	{"Agency Admin without assignments", nil, [3]pilotCell{{"-", "admin"}, {"-", "admin"}, {"-", "admin"}}},
	{"Account Manager of A1", [][2]string{{"A1", "account_manager"}}, [3]pilotCell{{"rw", "am"}, {"-", ""}, {"-", ""}}},
	{"Editor of A1", [][2]string{{"A1", "editor"}}, [3]pilotCell{{"rw", ""}, {"-", ""}, {"-", ""}}},
	{"QC Reviewer of A1", [][2]string{{"A1", "qc_reviewer"}}, [3]pilotCell{{"r", ""}, {"-", ""}, {"-", ""}}},
	{"Publisher of A1", [][2]string{{"A1", "publisher"}}, [3]pilotCell{{"r", ""}, {"-", ""}, {"-", ""}}},
	{"Brand Approver of A1", [][2]string{{"A1", "brand_approver"}}, [3]pilotCell{{"r", ""}, {"-", ""}, {"-", ""}}},
	{"Client Viewer of A1", [][2]string{{"A1", "client_viewer"}}, [3]pilotCell{{"r", ""}, {"-", ""}, {"-", ""}}},
	{"Editor of B1", [][2]string{{"B1", "editor"}}, [3]pilotCell{{"-", ""}, {"-", ""}, {"rw", ""}}},
	{"Client Viewer of A1 and Editor of A2", [][2]string{{"A1", "client_viewer"}, {"A2", "editor"}}, [3]pilotCell{{"r", ""}, {"rw", ""}, {"-", ""}}},
}

// pilotAction is one request kind. want says what a person with the cell must get; run sends the request.
type pilotAction struct {
	name string
	want func(c pilotCell) int
	run  func(p *pilot, who *browser, brand string) int
}

func readable(c pilotCell) int {
	if c.content == "-" {
		return http.StatusNotFound
	}
	return http.StatusOK
}

func ranged(c pilotCell) int {
	if c.content == "-" {
		return http.StatusNotFound
	}
	return http.StatusPartialContent
}

// changes is for actions that need the Editor or Account Manager role.
func changes(ok int) func(pilotCell) int {
	return func(c pilotCell) int {
		switch c.content {
		case "-":
			return http.StatusNotFound
		case "r":
			return http.StatusForbidden
		}
		return ok
	}
}

// manages is for actions only an Account Manager of the Brand may do (Campaigns).
func manages(ok int) func(pilotCell) int {
	return func(c pilotCell) int {
		switch {
		case c.content == "-":
			return http.StatusNotFound
		case c.staff == "am":
			return ok
		}
		return http.StatusForbidden
	}
}

// staffs is for actions that need the right to staff the Brand; amOK is false for the Account Manager role,
// which only an Agency Admin grants.
func staffs(ok int, amOK bool) func(pilotCell) int {
	return func(c pilotCell) int {
		switch {
		case c.staff == "admin", c.staff == "am" && amOK:
			return ok
		case c.content == "-":
			return http.StatusNotFound
		}
		return http.StatusForbidden
	}
}

type pilot struct {
	e        *env
	admin    *browser
	clients  map[string]clientJSON
	brands   map[string]brandJSON
	products map[string]int64
	skus     map[string]int64
	chars    map[string]characterJSON
	versions map[string]int64 // a locked Character Version of each Brand
	camps    map[string]int64 // a Campaign of each Brand
	ads      map[string]int64 // an Ad of each Brand, with one Variant
	sbs      map[string]int64 // the Storyboard Version of that Variant
	shots    map[string]int64 // its first Shot
	claims   map[string]int64 // an Approved Claim of each Brand
	seeders  map[string]*browser
	target   int64 // an account that holds editor on A1 only and is the subject of assign and revoke
	n        int   // makes emails and names unique
}

// otherBrand is a Brand of the pilot shape that is not brand.
func otherBrand(brand string) string {
	if brand == "B1" {
		return "A1"
	}
	return "B1"
}

func (p *pilot) next() int { p.n++; return p.n }

func (p *pilot) id(brand string) int64 { return p.brands[brand].ID }

func newPilot(t *testing.T) *pilot {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	p := &pilot{e: e, admin: admin, clients: map[string]clientJSON{}, brands: map[string]brandJSON{}, products: map[string]int64{}, skus: map[string]int64{}, chars: map[string]characterJSON{}, versions: map[string]int64{}, camps: map[string]int64{}, ads: map[string]int64{}, sbs: map[string]int64{}, shots: map[string]int64{}, claims: map[string]int64{}, seeders: map[string]*browser{}}
	p.clients["A"], p.clients["B"] = admin.createClient("Kopi Lereng"), admin.createClient("Glow Lab")
	p.brands["A1"] = admin.createBrand(p.clients["A"].ID, "Kopi Pagi")
	p.brands["A2"] = admin.createBrand(p.clients["A"].ID, "Kopi Senja")
	p.brands["B1"] = admin.createBrand(p.clients["B"].ID, "Glow Skin")
	data := pngFile(t, 300, 300, 1)
	for _, b := range pilotBrands {
		p.products[b], p.skus[b] = e.seedCatalog(p.id(b))
		e.seedReference(p.id(b), p.skus[b], data)
		seeder := e.joined(admin, p.id(b), "seed-"+b+"@mitra.test", "editor")
		p.chars[b], _ = seeder.createCharacter(p.id(b), "Seed", "", "seed.png", data)
		locked, _ := seeder.createCharacter(p.id(b), "Locked", "", "locked.png", data)
		e.lockSQL(locked.ID)
		p.versions[b] = locked.Versions[0].ID
		var campaignID int64
		if err := e.pool.QueryRow(t.Context(), `INSERT INTO campaigns (brand_id, name, goal, audience, channels, target_duration_seconds, language, tone, cta, deadline, deliverable_target, default_character_version_id, created_by)
			VALUES ($1, 'Seed', 'g', 'a', ARRAY['instagram'], 30, 'id', 't', 'c', '2027-01-31', 3, $2, $3) RETURNING id`, p.id(b), p.versions[b], e.userID(adminEmail)).Scan(&campaignID); err != nil {
			t.Fatal(err)
		}
		p.camps[b] = campaignID
		if _, err := e.pool.Exec(t.Context(), `INSERT INTO campaign_skus (campaign_id, brand_id, sku_id) VALUES ($1, $2, $3)`, campaignID, p.id(b), p.skus[b]); err != nil {
			t.Fatal(err)
		}
		ad, st := seeder.createAd(p.id(b), campaignID, "Seed", 1)
		if st != http.StatusCreated {
			t.Fatalf("seed storyboard: status %d", st)
		}
		p.ads[b], p.sbs[b], p.seeders[b] = ad.Ad.ID, ad.Ad.Variants[0].StoryboardVersionID, seeder
		first, _ := seeder.storyboard(p.id(b), p.sbs[b])
		p.shots[b] = first.Shots[0].ID
		p.claims[b] = e.seedClaim(p.id(b))
	}
	e.joined(admin, p.id("A1"), "target@mitra.test", "editor")
	p.target = e.userID("target@mitra.test")
	return p
}

func (p *pilot) actions(t *testing.T) []pilotAction {
	status := func(who *browser, method, path string, body any) int { return who.do(method, path, body, nil) }
	brandPath := func(brand, rest string) string { return fmt.Sprintf("/api/v1/brands/%d%s", p.id(brand), rest) }
	pngBytes := pngFile(t, 300, 300, 7)
	return []pilotAction{
		{"read a Product by ID", readable, func(p *pilot, who *browser, b string) int {
			return status(who, "GET", brandPath(b, fmt.Sprintf("/products/%d", p.products[b])), nil)
		}},
		// Another Brand's ID asked for through this Brand is as missing as an unknown one, whatever the role.
		{"read another Brand's Product through this Brand", func(pilotCell) int { return http.StatusNotFound }, func(p *pilot, who *browser, b string) int {
			return status(who, "GET", brandPath(b, fmt.Sprintf("/products/%d", p.products[otherBrand(b)])), nil)
		}},
		{"read another Brand's SKU through this Brand", func(pilotCell) int { return http.StatusNotFound }, func(p *pilot, who *browser, b string) int {
			return status(who, "GET", brandPath(b, fmt.Sprintf("/skus/%d", p.skus[otherBrand(b)])), nil)
		}},
		{"read a SKU by ID", readable, func(p *pilot, who *browser, b string) int {
			return status(who, "GET", brandPath(b, fmt.Sprintf("/skus/%d", p.skus[b])), nil)
		}},
		{"list Products", readable, func(p *pilot, who *browser, b string) int { return status(who, "GET", brandPath(b, "/products"), nil) }},
		{"list reference files", readable, func(p *pilot, who *browser, b string) int {
			_, st := who.references(p.id(b), p.skus[b])
			return st
		}},
		{"preview", readable, func(p *pilot, who *browser, b string) int { return who.content(p.id(b), p.skus[b], 1, "preview", "") }},
		{"download", readable, func(p *pilot, who *browser, b string) int { return who.content(p.id(b), p.skus[b], 1, "download", "") }},
		{"Range of a preview", ranged, func(p *pilot, who *browser, b string) int {
			return who.content(p.id(b), p.skus[b], 1, "preview", "bytes=0-9")
		}},
		{"Range of a download", ranged, func(p *pilot, who *browser, b string) int {
			return who.content(p.id(b), p.skus[b], 1, "download", "bytes=10-19")
		}},
		{"create a Product", changes(http.StatusCreated), func(p *pilot, who *browser, b string) int {
			_, st := who.createProduct(p.id(b), fmt.Sprintf("Product %d", p.next()))
			return st
		}},
		{"create a SKU", changes(http.StatusCreated), func(p *pilot, who *browser, b string) int {
			_, st := who.createSKU(p.id(b), p.products[b], fmt.Sprintf("SKU %d", p.next()))
			return st
		}},
		{"import a reference file", changes(http.StatusCreated), func(p *pilot, who *browser, b string) int {
			_, st := who.importRef(p.id(b), p.skus[b], "new.png", pngBytes)
			return st
		}},
		// Authorization is decided before the input is read, so a refused person learns nothing from the message.
		{"create a duplicate Product (409)", changes(http.StatusConflict), func(p *pilot, who *browser, b string) int {
			_, st := who.createProduct(p.id(b), "Seed")
			return st
		}},
		{"create a Product with no name (400)", changes(http.StatusBadRequest), func(p *pilot, who *browser, b string) int {
			_, st := who.createProduct(p.id(b), " ")
			return st
		}},
		{"import a file that is not an image (400)", changes(http.StatusBadRequest), func(p *pilot, who *browser, b string) int {
			_, st := who.importRef(p.id(b), p.skus[b], "notes.png", []byte("not an image"))
			return st
		}},
		{"list Characters", readable, func(p *pilot, who *browser, b string) int {
			_, st := who.characters(p.id(b))
			return st
		}},
		{"list Voices", readable, func(p *pilot, who *browser, b string) int {
			_, st := who.voices(p.id(b))
			return st
		}},
		{"preview a portrait", readable, func(p *pilot, who *browser, b string) int {
			return who.characterBytes(imagePath(p.id(b), p.chars[b].ID, p.chars[b].Versions[0].Master.ID), "")
		}},
		{"preview another Brand's portrait through this Brand", func(pilotCell) int { return http.StatusNotFound }, func(p *pilot, who *browser, b string) int {
			c := p.chars[otherBrand(b)]
			return who.characterBytes(imagePath(p.id(b), c.ID, c.Versions[0].Master.ID), "")
		}},
		{"create a Character", changes(http.StatusCreated), func(p *pilot, who *browser, b string) int {
			_, st := who.createCharacter(p.id(b), fmt.Sprintf("Character %d", p.next()), "", "new.png", pngBytes)
			return st
		}},
		{"create a Voice", changes(http.StatusCreated), func(p *pilot, who *browser, b string) int {
			_, st := who.createVoice(p.id(b), fmt.Sprintf("Voice %d", p.next()))
			return st
		}},
		// The seeded draft has no gate check, so a person who may lock is refused by the gate, not by the policy.
		{"lock a Character Version without its gate (409)", changes(http.StatusConflict), func(p *pilot, who *browser, b string) int {
			_, _, st := who.lockCharacter(p.id(b), p.chars[b].ID)
			return st
		}},
		{"lock another Brand's Character Version through this Brand", changes(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			_, _, st := who.lockCharacter(p.id(b), p.chars[otherBrand(b)].ID)
			return st
		}},
		{"list Campaigns", readable, func(p *pilot, who *browser, b string) int {
			_, st := who.campaigns(p.id(b))
			return st
		}},
		{"read a Campaign", readable, func(p *pilot, who *browser, b string) int {
			_, st := who.campaign(p.id(b), p.camps[b])
			return st
		}},
		{"read another Brand's Campaign through this Brand", func(pilotCell) int { return http.StatusNotFound }, func(p *pilot, who *browser, b string) int {
			_, st := who.campaign(p.id(b), p.camps[otherBrand(b)])
			return st
		}},
		{"read the Campaign form options", manages(http.StatusOK), func(p *pilot, who *browser, b string) int {
			_, st := who.campaignOptions(p.id(b))
			return st
		}},
		{"create a Campaign", manages(http.StatusCreated), func(p *pilot, who *browser, b string) int {
			_, st := who.createCampaign(p.id(b), campaignBody(fmt.Sprintf("Campaign %d", p.next()), p.versions[b], p.skus[b]))
			return st
		}},
		{"edit a Campaign", manages(http.StatusOK), func(p *pilot, who *browser, b string) int {
			_, st := who.editCampaign(p.id(b), p.camps[b], campaignBody(fmt.Sprintf("Campaign %d", p.next()), p.versions[b], p.skus[b]))
			return st
		}},
		{"edit another Brand's Campaign through this Brand", manages(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			_, st := who.editCampaign(p.id(b), p.camps[otherBrand(b)], campaignBody(fmt.Sprintf("Campaign %d", p.next()), p.versions[b], p.skus[b]))
			return st
		}},
		{"create a Campaign with another Brand's Character Version (400)", manages(http.StatusBadRequest), func(p *pilot, who *browser, b string) int {
			_, st := who.createCampaign(p.id(b), campaignBody(fmt.Sprintf("Campaign %d", p.next()), p.versions[otherBrand(b)], p.skus[b]))
			return st
		}},
		{"create a Campaign with another Brand's SKU (400)", manages(http.StatusBadRequest), func(p *pilot, who *browser, b string) int {
			_, st := who.createCampaign(p.id(b), campaignBody(fmt.Sprintf("Campaign %d", p.next()), p.versions[b], p.skus[otherBrand(b)]))
			return st
		}},
		{"list Ads", readable, func(p *pilot, who *browser, b string) int {
			return who.do("GET", adsPath(p.id(b), p.camps[b]), nil, nil)
		}},
		{"read an Ad", readable, func(p *pilot, who *browser, b string) int {
			return statusOf(who.ad(p.id(b), p.camps[b], p.ads[b]))
		}},
		{"read another Brand's Ad through this Brand", func(pilotCell) int { return http.StatusNotFound }, func(p *pilot, who *browser, b string) int {
			return statusOf(who.ad(p.id(b), p.camps[otherBrand(b)], p.ads[otherBrand(b)]))
		}},
		{"read a Storyboard Version", readable, func(p *pilot, who *browser, b string) int {
			return statusOf(who.storyboard(p.id(b), p.sbs[b]))
		}},
		{"read another Brand's Storyboard Version through this Brand", func(pilotCell) int { return http.StatusNotFound }, func(p *pilot, who *browser, b string) int {
			return statusOf(who.storyboard(p.id(b), p.sbs[otherBrand(b)]))
		}},
		{"create a storyboard", changes(http.StatusCreated), func(p *pilot, who *browser, b string) int {
			return statusOf(who.createAd(p.id(b), p.camps[b], fmt.Sprintf("Pesan %d", p.next()), 2))
		}},
		{"create a storyboard with no core message (400)", changes(http.StatusBadRequest), func(p *pilot, who *browser, b string) int {
			return statusOf(who.createAd(p.id(b), p.camps[b], " ", 2))
		}},
		{"create a storyboard on another Brand's Campaign through this Brand", changes(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			return statusOf(who.createAd(p.id(b), p.camps[otherBrand(b)], "Pesan", 1))
		}},
		{"edit a Shot", changes(http.StatusOK), func(p *pilot, who *browser, b string) int {
			return statusOf(who.editShot(p.id(b), p.sbs[b], p.shots[b], shotBody(p.skus[b], 0)))
		}},
		{"edit another Brand's Shot through this Brand", changes(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			return statusOf(who.editShot(p.id(b), p.sbs[otherBrand(b)], p.shots[otherBrand(b)], shotBody(p.skus[b], 0)))
		}},
		{"edit a Shot with another Brand's SKU (400)", changes(http.StatusBadRequest), func(p *pilot, who *browser, b string) int {
			return statusOf(who.editShot(p.id(b), p.sbs[b], p.shots[b], shotBody(p.skus[otherBrand(b)], 0)))
		}},
		{"duplicate a Shot", changes(http.StatusCreated), func(p *pilot, who *browser, b string) int {
			return statusOf(who.duplicateShot(p.id(b), p.sbs[b], p.shots[b]))
		}},
		{"duplicate another Brand's Shot through this Brand", changes(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			return statusOf(who.duplicateShot(p.id(b), p.sbs[otherBrand(b)], p.shots[otherBrand(b)]))
		}},
		{"remove a Shot", changes(http.StatusNoContent), func(p *pilot, who *browser, b string) int {
			copied, _ := p.seeders[b].duplicateShot(p.id(b), p.sbs[b], p.shots[b])
			return who.removeShot(p.id(b), p.sbs[b], copied.ID)
		}},
		{"remove another Brand's Shot through this Brand", changes(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			return who.removeShot(p.id(b), p.sbs[otherBrand(b)], p.shots[otherBrand(b)])
		}},
		{"reorder Shots", changes(http.StatusOK), func(p *pilot, who *browser, b string) int {
			current, _ := p.seeders[b].storyboard(p.id(b), p.sbs[b])
			ids := current.shotIDs()
			slices.Reverse(ids)
			return statusOf(who.reorder(p.id(b), p.sbs[b], ids))
		}},
		{"reorder another Brand's Shots through this Brand", changes(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			return statusOf(who.reorder(p.id(b), p.sbs[otherBrand(b)], nil))
		}},
		{"spread the duration difference", changes(http.StatusOK), func(p *pilot, who *browser, b string) int {
			return statusOf(who.spread(p.id(b), p.sbs[b]))
		}},
		{"spread another Brand's duration through this Brand", changes(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			return statusOf(who.spread(p.id(b), p.sbs[otherBrand(b)]))
		}},
		// The seeded draft is raw, so a person who may lock is refused by the Step 06 gate, not by the policy.
		{"lock a Storyboard Version without its gate (409)", changes(http.StatusConflict), func(p *pilot, who *browser, b string) int {
			return statusOf(who.lockStoryboard(p.id(b), p.sbs[b]))
		}},
		{"lock another Brand's Storyboard Version through this Brand", changes(http.StatusNotFound), func(p *pilot, who *browser, b string) int {
			return statusOf(who.lockStoryboard(p.id(b), p.sbs[otherBrand(b)]))
		}},
		{"cite another Brand's Approved Claim in a Shot (400)", changes(http.StatusBadRequest), func(p *pilot, who *browser, b string) int {
			body := shotBody(p.skus[b], 0)
			body["claimIds"] = []int64{p.claims[otherBrand(b)]}
			return statusOf(who.editShot(p.id(b), p.sbs[b], p.shots[b], body))
		}},
		{"invite an Editor", staffs(http.StatusCreated, true), func(p *pilot, who *browser, b string) int {
			_, st := who.invite(p.id(b), fmt.Sprintf("invitee%d@mitra.test", p.next()), "editor")
			return st
		}},
		{"invite an Account Manager", staffs(http.StatusCreated, false), func(p *pilot, who *browser, b string) int {
			_, st := who.invite(p.id(b), fmt.Sprintf("invitee%d@mitra.test", p.next()), "account_manager")
			return st
		}},
		// The body is validated before any Brand is looked up, so a 400 says nothing about the Brand.
		{"invite with a bad role (400)", func(pilotCell) int { return http.StatusBadRequest }, func(p *pilot, who *browser, b string) int {
			_, st := who.invite(p.id(b), fmt.Sprintf("invitee%d@mitra.test", p.next()), "agency_admin")
			return st
		}},
		{"list members", staffs(http.StatusOK, true), func(p *pilot, who *browser, b string) int {
			_, st := who.members(p.id(b))
			return st
		}},
		{"revoke an Invitation", staffs(http.StatusNoContent, true), func(p *pilot, who *browser, b string) int {
			inv := p.admin.mustInvite(p.id(b), fmt.Sprintf("pending%d@mitra.test", p.next()), "client_viewer")
			return who.revoke(p.id(b), inv.ID)
		}},
		{"assign a role", staffs(http.StatusNoContent, true), func(p *pilot, who *browser, b string) int {
			return who.grant(p.id(b), "target@mitra.test", "client_viewer")
		}},
		// Runs right after the assignment above: whoever could assign can now take it away, and nobody else may.
		{"revoke an assignment", staffs(http.StatusNoContent, true), func(p *pilot, who *browser, b string) int {
			return who.unassign(p.id(b), p.target, "client_viewer")
		}},
	}
}

func TestPilotIsolationMatrix(t *testing.T) {
	p := newPilot(t)
	actions := p.actions(t)

	for i, person := range pilotPeople {
		who := p.admin
		if len(person.grants) > 0 {
			email := fmt.Sprintf("person%d@mitra.test", i)
			who = p.e.joined(p.admin, p.id(person.grants[0][0]), email, person.grants[0][1])
			for _, g := range person.grants[1:] {
				if st := who.claim(p.admin.mustInvite(p.id(g[0]), email, g[1]).Link); st != http.StatusNoContent {
					t.Fatalf("%s: claim %v: status %d", person.name, g, st)
				}
			}
		}
		for j, brand := range pilotBrands {
			for _, a := range actions {
				if got, want := a.run(p, who, brand), a.want(person.cells[j]); got != want {
					t.Errorf("%s on %s, %s: status %d, want %d", person.name, brand, a.name, got, want)
				}
			}
		}
		p.checkListsSearchAndPagination(t, person, who)
	}

	// Signed out, every request of every kind is a 401, whatever the Brand.
	out := p.e.browser()
	for _, brand := range pilotBrands {
		for _, a := range actions {
			if got := a.run(p, out, brand); got != http.StatusUnauthorized {
				t.Errorf("signed out on %s, %s: status %d, want 401", brand, a.name, got)
			}
		}
	}
	for _, path := range []string{"/api/v1/brands", "/api/v1/search?q=seed", "/api/v1/clients", fmt.Sprintf("/api/v1/clients/%d", p.clients["A"].ID)} {
		if st := out.do("GET", path, nil, nil); st != http.StatusUnauthorized {
			t.Errorf("signed out GET %s: status %d, want 401", path, st)
		}
	}
	if st := out.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", p.clients["A"].ID), map[string]string{"name": "X"}, nil); st != http.StatusUnauthorized {
		t.Errorf("signed out rename: status %d, want 401", st)
	}
}

// checkListsSearchAndPagination proves the Brand list, search results, totals and every page contain only the
// person's assigned Brands, computed whole: a total never counts another Brand's material.
func (p *pilot) checkListsSearchAndPagination(t *testing.T, person pilotPerson, who *browser) {
	t.Helper()
	var mine []string // Brand names with an assignment, in pilotBrands order
	for j, brand := range pilotBrands {
		if person.cells[j].content != "-" {
			mine = append(mine, p.brands[brand].Name)
		}
	}
	var gotBrands []string
	for _, b := range who.myBrands() {
		gotBrands = append(gotBrands, b.Name)
	}
	slices.Sort(gotBrands)
	slices.Sort(mine)
	if !slices.Equal(gotBrands, mine) {
		t.Errorf("%s: Brand list %v, want %v", person.name, gotBrands, mine)
	}

	// Each Brand holds a Product, a SKU and a reference file named "seed", and more from the actions above.
	found, st := who.search("seed", "limit", "100")
	if st != http.StatusOK || found.Total != len(found.Results) {
		t.Fatalf("%s: search status %d, total %d for %d results", person.name, st, found.Total, len(found.Results))
	}
	for _, h := range found.Results {
		if !slices.Contains(mine, h.BrandName) {
			t.Errorf("%s: search found %s %q of %s, a Brand they are not assigned to", person.name, h.Type, h.Name, h.BrandName)
		}
	}
	if len(mine) == 0 && found.Total != 0 {
		t.Errorf("%s: search total %d with no assignment, want 0", person.name, found.Total)
	}
	perBrand := map[string]int{}
	for _, h := range found.Results {
		perBrand[h.BrandName]++
	}
	for _, name := range mine {
		if perBrand[name] < 3 {
			t.Errorf("%s: search found %d hits in %s, want at least the Product, SKU and reference file", person.name, perBrand[name], name)
		}
	}

	// Pages of two walk the same hits in the same order, and the total does not change from page to page.
	var paged []string
	for offset := 0; offset <= found.Total; offset += 2 {
		page, st := who.search("seed", "limit", "2", "offset", fmt.Sprint(offset))
		if st != http.StatusOK || page.Total != found.Total || len(page.Results) > 2 {
			t.Fatalf("%s: page at %d: status %d, total %d (want %d), %d results", person.name, offset, st, page.Total, found.Total, len(page.Results))
		}
		if h := page.hits(); h != "" {
			paged = append(paged, h)
		}
	}
	if got, want := strings.Join(paged, ", "), found.hits(); got != want {
		t.Errorf("%s: pages %q, want %q", person.name, got, want)
	}
}

func TestPilotUpdatesAreAgencyLevelAndNeverReachAnotherClientsName(t *testing.T) {
	p := newPilot(t)
	am := p.e.signedIn("am@agency.test", "account_manager")
	editor := p.e.joined(p.admin, p.id("A1"), "editor@mitra.test", "editor")
	viewer := p.e.joined(p.admin, p.id("A1"), "viewer@kopi.test", "client_viewer")
	rename := func(who *browser, client, name string) int {
		return who.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", p.clients[client].ID), map[string]string{"name": name}, nil)
	}
	for _, c := range []struct {
		who         string
		b           *browser
		first, dupe int
	}{
		{"Agency Admin", p.admin, http.StatusOK, http.StatusConflict},
		{"Account Manager", am, http.StatusOK, http.StatusConflict},
		{"Editor", editor, http.StatusForbidden, http.StatusForbidden},
		{"Client Viewer", viewer, http.StatusForbidden, http.StatusForbidden},
	} {
		if st := rename(c.b, "B", "Glow Lab "+c.who); st != c.first {
			t.Errorf("%s renames Client B: status %d, want %d", c.who, st, c.first)
		}
		if st := rename(c.b, "B", "Kopi Lereng"); st != c.dupe { // another Client already holds that name
			t.Errorf("%s renames Client B to a taken name: status %d, want %d", c.who, st, c.dupe)
		}
		if st := rename(c.b, "B", " "); st != map[bool]int{true: http.StatusBadRequest, false: http.StatusForbidden}[c.first == http.StatusOK] {
			t.Errorf("%s renames Client B to nothing: status %d", c.who, st)
		}
	}
}

// Revocation takes effect on the very next request, a Range request in a video included: the first bytes are
// delivered while the person holds the role, and the next range, asked for after the revoke, is refused.
func TestPilotRevocationRefusesTheNextRangeRequestOfAVideo(t *testing.T) {
	for name, revoke := range map[string]struct {
		do   func(p *pilot, e *env, who *browser) int
		want int
	}{
		"the assignment is revoked": {func(p *pilot, e *env, who *browser) int {
			return p.admin.unassign(p.id("A1"), e.userID("viewer@kopi.test"), "client_viewer")
		}, http.StatusNotFound},
		"the user is disabled": {func(p *pilot, e *env, who *browser) int {
			return p.admin.disable(e.userID("viewer@kopi.test"))
		}, http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPilot(t)
			editor := p.e.joined(p.admin, p.id("A1"), "editor@mitra.test", "editor")
			viewer := p.e.joined(p.admin, p.id("A1"), "viewer@kopi.test", "client_viewer")
			ref, st := editor.importRef(p.id("A1"), p.skus["A1"], "rose.mp4", goodVideo(t))
			if st != http.StatusCreated {
				t.Fatalf("import a video: status %d", st)
			}
			for _, how := range []string{"preview", "download"} {
				if got := viewer.content(p.id("A1"), p.skus["A1"], ref.Version, how, "bytes=0-99"); got != http.StatusPartialContent {
					t.Fatalf("first %s range: status %d, want 206", how, got)
				}
			}
			if st := revoke.do(p, p.e, viewer); st != http.StatusNoContent {
				t.Fatalf("revoke: status %d, want 204", st)
			}
			for _, how := range []string{"preview", "download"} {
				for _, rng := range []string{"bytes=100-199", ""} {
					if got := viewer.content(p.id("A1"), p.skus["A1"], ref.Version, how, rng); got != revoke.want {
						t.Errorf("%s after the revoke (range %q): status %d, want %d", how, rng, got, revoke.want)
					}
				}
			}
		})
	}
}

// An Invitation revoked before it is used grants nothing: the link is refused, and nothing is created.
func TestPilotRevokedInvitationIsRefusedOnTheNextRequest(t *testing.T) {
	p := newPilot(t)
	users, assignments := p.e.count(`SELECT count(*) FROM users`), p.e.count(`SELECT count(*) FROM brand_assignments`)
	inv := p.admin.mustInvite(p.id("B1"), "late@glow.test", "client_viewer")
	if st := p.e.browser().do("POST", "/api/v1/invitations/lookup", map[string]string{"token": tokenFrom(t, inv.Link)}, nil); st != http.StatusOK {
		t.Fatalf("look up a pending Invitation: status %d, want 200", st)
	}
	if st := p.admin.revoke(p.id("B1"), inv.ID); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	person := p.e.browser()
	if st := person.accept(inv.Link, adminPassword); st != http.StatusConflict {
		t.Errorf("accept after the revoke: status %d, want 409", st)
	}
	if st := person.signIn("late@glow.test", adminPassword); st != http.StatusUnauthorized {
		t.Errorf("sign in after the refused accept: status %d, want 401", st)
	}
	if n := p.e.count(`SELECT count(*) FROM users`); n != users {
		t.Errorf("%d users, want %d: a refused Invitation created an account", n, users)
	}
	if n := p.e.count(`SELECT count(*) FROM brand_assignments`); n != assignments {
		t.Errorf("%d assignments, want %d: a refused Invitation granted access", n, assignments)
	}
}
