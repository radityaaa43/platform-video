package api_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
)

type personJSON struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type generationLimitJSON struct {
	StillsMin              int `json:"stillsMin"`
	StillsMax              int `json:"stillsMax"`
	TalkingTakes           int `json:"talkingTakes"`
	ActionCorrectionRounds int `json:"actionCorrectionRounds"`
}

type mandateVersionJSON struct {
	Version               int                 `json:"version"`
	CreatedAt             string              `json:"createdAt"`
	CreatedBy             *string             `json:"createdBy"`
	ApprovalAndQCRequired bool                `json:"approvalAndQcRequired"`
	ApprovalPolicy        string              `json:"approvalPolicy"`
	SegregationOfDuties   bool                `json:"segregationOfDuties"`
	AutoPublication       bool                `json:"autoPublication"`
	GenerationLimit       generationLimitJSON `json:"generationLimit"`
	BrandApprovers        []personJSON        `json:"brandApprovers"`
	Publishers            []personJSON        `json:"publishers"`
}

type mandateViewJSON struct {
	Brand           brandJSON          `json:"brand"`
	CanManage       bool               `json:"canManage"`
	Version         mandateVersionJSON `json:"version"`
	AccountManagers []string           `json:"accountManagers"`
	Candidates      struct {
		BrandApprovers []personJSON `json:"brandApprovers"`
		Publishers     []personJSON `json:"publishers"`
	} `json:"candidates"`
}

type mandateBody struct {
	BaseVersion           int                 `json:"baseVersion"`
	ApprovalAndQCRequired bool                `json:"approvalAndQcRequired"`
	ApprovalPolicy        string              `json:"approvalPolicy"`
	SegregationOfDuties   bool                `json:"segregationOfDuties"`
	AutoPublication       bool                `json:"autoPublication"`
	GenerationLimit       generationLimitJSON `json:"generationLimit"`
	BrandApproverIDs      []int64             `json:"brandApproverIds"`
	PublisherIDs          []int64             `json:"publisherIds"`
}

// defaultMandate is the mandate a new Brand starts with, as the body that would keep it unchanged.
func defaultMandate(baseVersion int) mandateBody {
	return mandateBody{
		BaseVersion: baseVersion, ApprovalAndQCRequired: true, ApprovalPolicy: "any",
		GenerationLimit:  generationLimitJSON{StillsMin: 2, StillsMax: 4, TalkingTakes: 2, ActionCorrectionRounds: 2},
		BrandApproverIDs: []int64{}, PublisherIDs: []int64{},
	}
}

func (b *browser) mandate(brandID int64) (mandateViewJSON, int) {
	b.e.t.Helper()
	var v mandateViewJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/mandate", brandID), nil, &v)
	return v, st
}

func (b *browser) putMandate(brandID int64, body mandateBody) (mandateVersionJSON, int) {
	b.e.t.Helper()
	var v mandateVersionJSON
	st := b.do("PUT", fmt.Sprintf("/api/v1/brands/%d/mandate", brandID), body, &v)
	return v, st
}

func (b *browser) mandateVersions(brandID int64) ([]mandateVersionJSON, int) {
	b.e.t.Helper()
	var out struct {
		Versions []mandateVersionJSON `json:"versions"`
	}
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/mandate/versions", brandID), nil, &out)
	return out.Versions, st
}

func TestANewBrandStartsWithTheDefaultMandate(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Acme").ID, "Aurora")
	manager := e.joined(admin, brand.ID, "am@agency.test", "account_manager")

	v, st := manager.mandate(brand.ID)
	if st != http.StatusOK || v.Brand.ID != brand.ID || !v.CanManage {
		t.Fatalf("mandate: status %d, %+v", st, v)
	}
	got := v.Version
	want := mandateVersionJSON{
		Version: 1, ApprovalAndQCRequired: true, ApprovalPolicy: "any",
		GenerationLimit: generationLimitJSON{StillsMin: 2, StillsMax: 4, TalkingTakes: 2, ActionCorrectionRounds: 2},
		BrandApprovers:  []personJSON{}, Publishers: []personJSON{},
	}
	if got.CreatedBy != nil || got.CreatedAt == "" {
		t.Errorf("the default version has no author: %+v", got)
	}
	got.CreatedAt, want.CreatedAt = "", ""
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("default mandate %+v, want %+v", got, want)
	}
	if versions, st := manager.mandateVersions(brand.ID); st != http.StatusOK || len(versions) != 1 || versions[0].Version != 1 {
		t.Errorf("versions: status %d, %+v", st, versions)
	}
}

func TestAnAccountManagerChangesTheMandateAndEveryChangeIsANewVersion(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Acme").ID, "Aurora")
	manager := e.joined(admin, brand.ID, "am@agency.test", "account_manager")
	e.joined(admin, brand.ID, "approver@agency.test", "brand_approver")
	e.joined(admin, brand.ID, "publisher@agency.test", "publisher")
	e.joined(admin, brand.ID, "editor@agency.test", "editor")
	approverID, publisherID := e.userID("approver@agency.test"), e.userID("publisher@agency.test")

	view, _ := manager.mandate(brand.ID)
	if got := view.Candidates.BrandApprovers; len(got) != 1 || got[0].ID != approverID || got[0].Email != "approver@agency.test" {
		t.Errorf("approver candidates %+v", got)
	}
	if got := view.Candidates.Publishers; len(got) != 1 || got[0].ID != publisherID {
		t.Errorf("publisher candidates %+v", got)
	}

	second := defaultMandate(1)
	second.ApprovalPolicy, second.AutoPublication = "all", true
	second.BrandApproverIDs, second.PublisherIDs = []int64{approverID}, []int64{publisherID}
	v2, st := manager.putMandate(brand.ID, second)
	if st != http.StatusOK || v2.Version != 2 || v2.ApprovalPolicy != "all" || !v2.AutoPublication || !v2.ApprovalAndQCRequired ||
		v2.CreatedBy == nil || *v2.CreatedBy != "am@agency.test" ||
		len(v2.BrandApprovers) != 1 || v2.BrandApprovers[0].Email != "approver@agency.test" || len(v2.Publishers) != 1 || v2.Publishers[0].ID != publisherID {
		t.Fatalf("second version: status %d, %+v", st, v2)
	}

	third := second
	third.BaseVersion = 2
	third.ApprovalAndQCRequired, third.SegregationOfDuties = false, true
	third.GenerationLimit = generationLimitJSON{StillsMin: 3, StillsMax: 6, TalkingTakes: 4, ActionCorrectionRounds: 1}
	third.BrandApproverIDs = []int64{}
	v3, st := manager.putMandate(brand.ID, third)
	if st != http.StatusOK || v3.Version != 3 || v3.ApprovalAndQCRequired || !v3.SegregationOfDuties || v3.GenerationLimit != third.GenerationLimit || len(v3.BrandApprovers) != 0 {
		t.Fatalf("third version: status %d, %+v", st, v3)
	}

	// The version in force is the newest; every earlier one is kept exactly as it was.
	if cur, _ := manager.mandate(brand.ID); cur.Version.Version != 3 || cur.Version.ApprovalAndQCRequired {
		t.Errorf("in force: %+v", cur.Version)
	}
	versions, st := manager.mandateVersions(brand.ID)
	if st != http.StatusOK || len(versions) != 3 || versions[0].Version != 3 || versions[1].Version != 2 || versions[2].Version != 1 {
		t.Fatalf("versions: status %d, %+v", st, versions)
	}
	if !versions[2].ApprovalAndQCRequired || versions[2].ApprovalPolicy != "any" || versions[2].AutoPublication || len(versions[2].BrandApprovers) != 0 {
		t.Errorf("version 1 changed: %+v", versions[2])
	}
	if versions[1].ApprovalPolicy != "all" || len(versions[1].BrandApprovers) != 1 || versions[1].SegregationOfDuties {
		t.Errorf("version 2 changed: %+v", versions[1])
	}

	// Each change is audited with the version it created and the settings it touched.
	events := admin.mustAudit(fmt.Sprintf("brandId=%d&action=brand_mandate.changed", brand.ID)).Events
	if len(events) != 2 {
		t.Fatalf("%d mandate events, want 2: %+v", len(events), events)
	}
	for _, c := range []struct {
		ev                        auditEventJSON
		version, previous, change string
	}{
		{events[1], "2", "1", "approvalPolicy,autoPublication,brandApprovers,publishers"},
		{events[0], "3", "2", "approvalAndQcRequired,segregationOfDuties,stillsMin,stillsMax,talkingTakes,actionCorrectionRounds,brandApprovers"},
	} {
		m := c.ev.Metadata
		if c.ev.ActorEmail == nil || *c.ev.ActorEmail != "am@agency.test" || c.ev.SubjectType != "brand_mandate" ||
			m["version"] != c.version || m["previousVersion"] != c.previous || m["changed"] != c.change {
			t.Errorf("audit event %+v, want version %s changing %s", c.ev, c.version, c.change)
		}
	}
}

func TestAMandateChangeIsRefusedWhenStaleOrInvalid(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Acme").ID, "Aurora")
	other := admin.createBrand(admin.createClient("Beta").ID, "Borealis")
	manager := e.joined(admin, brand.ID, "am@agency.test", "account_manager")
	e.joined(admin, brand.ID, "editor@agency.test", "editor")
	e.joined(admin, other.ID, "approver@agency.test", "brand_approver")
	editorID := e.userID("editor@agency.test")
	foreignApproverID := e.userID("approver@agency.test")

	good := defaultMandate(1)
	good.AutoPublication = true
	if _, st := manager.putMandate(brand.ID, good); st != http.StatusOK {
		t.Fatalf("first change: status %d", st)
	}
	if _, st := manager.putMandate(brand.ID, good); st != http.StatusConflict { // still based on version 1
		t.Errorf("stale base version: status %d, want 409", st)
	}
	if _, st := manager.putMandate(brand.ID, defaultMandate(7)); st != http.StatusConflict {
		t.Errorf("base version from the future: status %d, want 409", st)
	}

	invalid := map[string]func(m *mandateBody){
		"unknown policy":             func(m *mandateBody) { m.ApprovalPolicy = "majority" },
		"stills min above max":       func(m *mandateBody) { m.GenerationLimit.StillsMin, m.GenerationLimit.StillsMax = 5, 4 },
		"zero stills":                func(m *mandateBody) { m.GenerationLimit.StillsMin = 0 },
		"too many talking Takes":     func(m *mandateBody) { m.GenerationLimit.TalkingTakes = 11 },
		"zero correction rounds":     func(m *mandateBody) { m.GenerationLimit.ActionCorrectionRounds = 0 },
		"approver without the role":  func(m *mandateBody) { m.BrandApproverIDs = []int64{editorID} },
		"approver of another Brand":  func(m *mandateBody) { m.BrandApproverIDs = []int64{foreignApproverID} },
		"publisher without the role": func(m *mandateBody) { m.PublisherIDs = []int64{editorID} },
		"unknown person":             func(m *mandateBody) { m.PublisherIDs = []int64{999999} },
	}
	for name, mutate := range invalid {
		body := defaultMandate(2)
		mutate(&body)
		if _, st := manager.putMandate(brand.ID, body); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if n := e.count(`SELECT count(*) FROM brand_mandate_versions WHERE brand_id = $1`, brand.ID); n != 2 {
		t.Errorf("%d versions after refused changes, want 2", n)
	}
}

func TestOnlyOneOfSeveralParallelMandateChangesBasedOnTheSameVersionWins(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Acme").ID, "Aurora")
	e.joined(admin, brand.ID, "am@agency.test", "account_manager")
	const n = 6
	people := make([]*browser, n)
	for i := range people {
		people[i] = e.browser()
		people[i].signIn("am@agency.test", adminPassword)
	}
	statuses := make([]int, n)
	var wg sync.WaitGroup
	for i := range people {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := defaultMandate(1)
			body.GenerationLimit.TalkingTakes = 3 + i
			_, statuses[i] = people[i].putMandate(brand.ID, body)
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, st := range statuses {
		switch st {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != n-1 {
		t.Errorf("statuses %v: want one 200 and %d 409", statuses, n-1)
	}
	if got := e.count(`SELECT count(*) FROM brand_mandate_versions WHERE brand_id = $1`, brand.ID); got != 2 {
		t.Errorf("%d versions, want 2", got)
	}
}

func TestMandateRoleByBrandMatrix(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	clientA, clientB := admin.createClient("Kopi Lereng"), admin.createClient("Glow Lab")
	brandIDs := map[string]int64{
		"A1": admin.createBrand(clientA.ID, "Kopi Pagi").ID,
		"A2": admin.createBrand(clientA.ID, "Kopi Senja").ID,
		"B1": admin.createBrand(clientB.ID, "Glow Skin").ID,
	}

	// access: "rw" reads and changes the mandate, "r" only reads it, "-" holds no assignment on the Brand.
	people := []struct {
		name   string
		grants [][2]string // Brand, role
		access [3]string   // A1, A2, B1
	}{
		{"Agency Admin without assignments", nil, [3]string{"-", "-", "-"}},
		{"Account Manager of A1", [][2]string{{"A1", "account_manager"}}, [3]string{"rw", "-", "-"}},
		{"Editor of A1", [][2]string{{"A1", "editor"}}, [3]string{"r", "-", "-"}},
		{"QC Reviewer of A1", [][2]string{{"A1", "qc_reviewer"}}, [3]string{"r", "-", "-"}},
		{"Publisher of A1", [][2]string{{"A1", "publisher"}}, [3]string{"r", "-", "-"}},
		{"Brand Approver of A1", [][2]string{{"A1", "brand_approver"}}, [3]string{"r", "-", "-"}},
		{"Client Viewer of A1", [][2]string{{"A1", "client_viewer"}}, [3]string{"r", "-", "-"}},
		{"Account Manager of B1", [][2]string{{"B1", "account_manager"}}, [3]string{"-", "-", "rw"}},
		{"Client Viewer of A1 and Editor of A2", [][2]string{{"A1", "client_viewer"}, {"A2", "editor"}}, [3]string{"r", "r", "-"}},
	}
	for i, p := range people {
		who := admin
		if len(p.grants) > 0 {
			email := fmt.Sprintf("person%d@mitra.test", i)
			who = e.joined(admin, brandIDs[p.grants[0][0]], email, p.grants[0][1])
			for _, g := range p.grants[1:] {
				if st := who.claim(admin.mustInvite(brandIDs[g[0]], email, g[1]).Link); st != http.StatusNoContent {
					t.Fatalf("%s: claim %v: status %d", p.name, g, st)
				}
			}
		}
		for j, brand := range []string{"A1", "A2", "B1"} {
			id := brandIDs[brand]
			readWant, writeWant, manage := http.StatusNotFound, http.StatusNotFound, false
			switch p.access[j] {
			case "r":
				readWant, writeWant = http.StatusOK, http.StatusForbidden
			case "rw":
				readWant, writeWant, manage = http.StatusOK, http.StatusOK, true
			}
			check := func(what string, got, want int) {
				t.Helper()
				if got != want {
					t.Errorf("%s on %s, %s: status %d, want %d", p.name, brand, what, got, want)
				}
			}
			view, st := who.mandate(id)
			check("read mandate", st, readWant)
			if st == http.StatusOK && view.CanManage != manage {
				t.Errorf("%s on %s: canManage %v, want %v", p.name, brand, view.CanManage, manage)
			}
			if st == http.StatusOK && !manage && (len(view.Candidates.BrandApprovers) != 0 || len(view.Candidates.Publishers) != 0) {
				t.Errorf("%s on %s: candidates shown to a read-only role: %+v", p.name, brand, view.Candidates)
			}
			_, st = who.mandateVersions(id)
			check("read versions", st, readWant)
			current := 1
			if st == http.StatusOK {
				v, _ := who.mandate(id)
				current = v.Version.Version
			}
			_, st = who.putMandate(id, defaultMandate(current))
			check("change mandate", st, writeWant)
		}
	}
	// The two Account Managers each changed their own Brand once; nothing else was written.
	for brand, want := range map[string]int{"A1": 2, "A2": 1, "B1": 2} {
		if got := e.count(`SELECT count(*) FROM brand_mandate_versions WHERE brand_id = $1`, brandIDs[brand]); got != want {
			t.Errorf("%s has %d mandate versions, want %d", brand, got, want)
		}
	}
}

func TestAnotherBrandsMandateIsIndistinguishableFromAMissingOne(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	a1, b1 := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi"), admin.createBrand(admin.createClient("Glow Lab").ID, "Glow Skin")
	manager := e.joined(admin, a1.ID, "am@mitra.test", "account_manager")

	for _, c := range []struct{ method, foreign, missing string }{
		{"GET", fmt.Sprintf("/api/v1/brands/%d/mandate", b1.ID), "/api/v1/brands/999999/mandate"},
		{"GET", fmt.Sprintf("/api/v1/brands/%d/mandate/versions", b1.ID), "/api/v1/brands/999999/mandate/versions"},
		{"PUT", fmt.Sprintf("/api/v1/brands/%d/mandate", b1.ID), "/api/v1/brands/999999/mandate"},
	} {
		var body any
		if c.method == "PUT" {
			body = defaultMandate(1)
		}
		foreign := manager.do(c.method, c.foreign, body, nil)
		foreignBody := manager.body
		missing := manager.do(c.method, c.missing, body, nil)
		if foreign != http.StatusNotFound || foreign != missing || foreignBody != manager.body {
			t.Errorf("%s %s: %d %q, but a missing Brand answers %d %q", c.method, c.foreign, foreign, foreignBody, missing, manager.body)
		}
	}
	if n := e.count(`SELECT count(*) FROM brand_mandate_versions WHERE brand_id = $1`, b1.ID); n != 1 {
		t.Errorf("a refused change wrote a version: %d versions", n)
	}
}

func TestMandateEndpointsRequireSignIn(t *testing.T) {
	e := newEnv(t)
	anon := e.browser()
	if _, st := anon.mandate(1); st != http.StatusUnauthorized {
		t.Errorf("read: status %d, want 401", st)
	}
	if _, st := anon.mandateVersions(1); st != http.StatusUnauthorized {
		t.Errorf("versions: status %d, want 401", st)
	}
	if _, st := anon.putMandate(1, defaultMandate(1)); st != http.StatusUnauthorized {
		t.Errorf("change: status %d, want 401", st)
	}
}
