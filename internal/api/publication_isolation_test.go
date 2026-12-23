package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
)

// The isolation matrix for Brand accounts and Publication Packages (ticket #29), over the pilot shape of ticket #12: every
// route, for every role, on every Brand, answers with the ADR 0008 status. Reading needs any role but Client Viewer, recording
// an account needs Account Manager, changing a package needs Editor or Account Manager, and another Brand's package is
// as missing as an unknown one.

func (p pilotPerson) rolesOn(brand string) []string {
	var roles []string
	for _, g := range p.grants {
		if g[0] == brand {
			roles = append(roles, g[1])
		}
	}
	return roles
}

// outcome is the status a person holding roles gets: 404 without any, 403 without one of allow, else ok.
func outcome(ok int, allow ...string) func([]string) int {
	return func(roles []string) int {
		switch {
		case len(roles) == 0:
			return http.StatusNotFound
		case slices.ContainsFunc(roles, func(r string) bool { return slices.Contains(allow, r) }):
			return ok
		}
		return http.StatusForbidden
	}
}

func TestPublicationIsolationMatrix(t *testing.T) {
	p := newPilot(t)
	readers := []string{"account_manager", "editor", "qc_reviewer", "publisher", "brand_approver"}
	changers := []string{"account_manager", "editor"}
	schedulers := []string{"account_manager"} // no mandate here selects a Publisher, so the role alone is refused
	path := func(brand, rest string) string { return fmt.Sprintf("/api/v1/brands/%d%s", p.id(brand), rest) }

	// Each Brand has an account and three draft packages: one to edit, one to submit (it has no caption, so the submit is
	// refused by the caption rule and stays a draft for the next person), one to draft a caption for.
	var edited, submitted, drafted = map[string]int64{}, map[string]int64{}, map[string]int64{}
	recorded := map[string]int{}
	for _, b := range pilotBrands {
		am := p.e.joined(p.admin, p.id(b), "pub-am-"+b+"@mitra.test", "account_manager")
		account, st := am.recordAccount(p.id(b), "instagram", "@seed."+b)
		if st != http.StatusCreated {
			t.Fatalf("seed account: status %d", st)
		}
		recorded[b] = 1
		edited[b], submitted[b], drafted[b] = p.e.seedPackage(p.id(b), p.sbs[b], account.ID), p.e.seedPackage(p.id(b), p.sbs[b], account.ID), p.e.seedPackage(p.id(b), p.sbs[b], account.ID)
	}

	type action struct {
		name string
		want func(roles []string) int
		run  func(who *browser, brand string) int
	}
	other := func(who *browser, b string, packages map[string]int64, f func(*browser, int64, int64) int) int {
		return f(who, p.id(b), packages[otherBrand(b)])
	}
	actions := []action{
		{"list accounts", outcome(http.StatusOK, readers...), func(who *browser, b string) int { return who.do("GET", path(b, "/accounts"), nil, nil) }},
		{"record an account", outcome(http.StatusCreated, "account_manager"), func(who *browser, b string) int {
			_, st := who.recordAccount(p.id(b), "tiktok", fmt.Sprintf("@new.%d", p.next()))
			if st == http.StatusCreated {
				recorded[b]++
			}
			return st
		}},
		{"record an account with a bad channel (400)", outcome(http.StatusBadRequest, "account_manager"), func(who *browser, b string) int {
			_, st := who.recordAccount(p.id(b), "myspace", "@x")
			return st
		}},
		{"list packages", outcome(http.StatusOK, readers...), func(who *browser, b string) int {
			_, st := who.packages(p.id(b), 0)
			return st
		}},
		{"list a Variant's packages", outcome(http.StatusOK, readers...), func(who *browser, b string) int {
			_, st := who.packages(p.id(b), p.sbs[b])
			return st
		}},
		{"read a package", outcome(http.StatusOK, readers...), func(who *browser, b string) int {
			_, st := who.packageDetail(p.id(b), edited[b])
			return st
		}},
		{"read another Brand's package through this Brand", outcome(http.StatusNotFound, readers...), func(who *browser, b string) int {
			return other(who, b, edited, func(w *browser, brand, id int64) int { _, st := w.packageDetail(brand, id); return st })
		}},
		{"stream another Brand's package video through this Brand", outcome(http.StatusNotFound, readers...), func(who *browser, b string) int {
			return other(who, b, edited, func(w *browser, brand, id int64) int {
				return w.do("GET", fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d/video", brand, id), nil, nil)
			})
		}},
		// No mandate here authorizes anyone as Brand Approver, so nobody decides: every assigned role is refused.
		{"decide on a package", outcome(http.StatusForbidden, append(slices.Clone(readers), "client_viewer")...), func(who *browser, b string) int {
			_, st := who.decide(p.id(b), edited[b], "approved", "")
			return st
		}},
		{"decide on another Brand's package through this Brand", outcome(http.StatusForbidden, append(slices.Clone(readers), "client_viewer")...), func(who *browser, b string) int {
			return other(who, b, edited, func(w *browser, brand, id int64) int { _, st := w.decide(brand, id, "approved", ""); return st })
		}},
		{"edit a package", outcome(http.StatusOK, changers...), func(who *browser, b string) int {
			_, st := who.editPackage(p.id(b), edited[b], edit("Isolasi", nil, 0))
			return st
		}},
		{"edit a package with an invalid cover (400)", outcome(http.StatusBadRequest, changers...), func(who *browser, b string) int {
			_, st := who.editPackage(p.id(b), edited[b], edit("Isolasi", nil, -1))
			return st
		}},
		{"submit a package with no caption (409)", outcome(http.StatusConflict, changers...), func(who *browser, b string) int {
			_, st := who.submitPackage(p.id(b), submitted[b])
			return st
		}},
		{"draft a caption", outcome(http.StatusOK, changers...), func(who *browser, b string) int {
			_, st := who.draftCaption(p.id(b), drafted[b])
			return st
		}},
		{"edit another Brand's package through this Brand", outcome(http.StatusNotFound, changers...), func(who *browser, b string) int {
			return other(who, b, edited, func(w *browser, brand, id int64) int {
				_, st := w.editPackage(brand, id, edit("Isolasi", nil, 0))
				return st
			})
		}},
		{"submit another Brand's package through this Brand", outcome(http.StatusNotFound, changers...), func(who *browser, b string) int {
			return other(who, b, submitted, func(w *browser, brand, id int64) int { _, st := w.submitPackage(brand, id); return st })
		}},
		{"draft a caption for another Brand's package through this Brand", outcome(http.StatusNotFound, changers...), func(who *browser, b string) int {
			return other(who, b, drafted, func(w *browser, brand, id int64) int { _, st := w.draftCaption(brand, id); return st })
		}},
		{"list publication intents", outcome(http.StatusOK, readers...), func(who *browser, b string) int {
			_, _, st := who.intents(p.id(b))
			return st
		}},
		{"schedule a package that is not approved (409)", outcome(http.StatusConflict, schedulers...), func(who *browser, b string) int {
			_, st := who.schedule(p.id(b), edited[b], "2027-01-05T10:00", "Asia/Jakarta")
			return st
		}},
		{"schedule another Brand's package through this Brand", outcome(http.StatusNotFound, schedulers...), func(who *browser, b string) int {
			return other(who, b, edited, func(w *browser, brand, id int64) int {
				_, st := w.schedule(brand, id, "2027-01-05T10:00", "Asia/Jakarta")
				return st
			})
		}},
		{"retry an intent that does not exist", outcome(http.StatusNotFound, schedulers...), func(who *browser, b string) int {
			_, st := who.retryIntent(p.id(b), 999999999)
			return st
		}},
		{"complete a Takedown Task that does not exist", outcome(http.StatusNotFound, schedulers...), func(who *browser, b string) int {
			_, st := who.completeTakedown(p.id(b), 999999999)
			return st
		}},
	}

	for i, person := range pilotPeople {
		who := p.admin
		if len(person.grants) > 0 {
			email := fmt.Sprintf("pubperson%d@mitra.test", i)
			who = p.e.joined(p.admin, p.id(person.grants[0][0]), email, person.grants[0][1])
			for _, g := range person.grants[1:] {
				if st := who.claim(p.admin.mustInvite(p.id(g[0]), email, g[1]).Link); st != http.StatusNoContent {
					t.Fatalf("%s: claim %v: status %d", person.name, g, st)
				}
			}
		}
		for _, brand := range pilotBrands {
			for _, a := range actions {
				if got, want := a.run(who, brand), a.want(person.rolesOn(brand)); got != want {
					t.Errorf("%s on %s, %s: status %d, want %d", person.name, brand, a.name, got, want)
				}
			}
			// A list holds only this Brand's packages and accounts, whoever asks.
			if list, st := who.packages(p.id(brand), 0); st == http.StatusOK {
				ids := []int64{edited[brand], submitted[brand], drafted[brand]}
				for _, pk := range list.Packages {
					if !slices.Contains(ids, pk.ID) {
						t.Errorf("%s on %s: the list holds package %d of another Brand", person.name, brand, pk.ID)
					}
				}
			}
		}
	}

	// A refused or invisible request wrote nothing: every row beyond the seeds came from an allowed request above.
	for _, b := range pilotBrands {
		if got := p.e.count(`SELECT count(*) FROM brand_accounts WHERE brand_id = $1`, p.id(b)); got != recorded[b] {
			t.Errorf("%s: %d accounts, want %d", b, got, recorded[b])
		}
		if got := p.e.count(`SELECT count(*) FROM publication_package_versions WHERE brand_id = $1`, p.id(b)); got != 3 {
			t.Errorf("%s: %d package versions, want the 3 seeds", b, got)
		}
		if got := p.e.count(`SELECT count(*) FROM publication_intents WHERE brand_id = $1`, p.id(b)); got != 0 {
			t.Errorf("%s: %d publication intents, want none", b, got)
		}
		if got := p.e.count(`SELECT count(*) FROM publication_package_versions WHERE brand_id = $1 AND status = 'submitted'`, p.id(b)); got != 0 {
			t.Errorf("%s: %d submitted versions, want none", b, got)
		}
	}

	// Signed out, every request is a 401, whatever the Brand.
	out := p.e.browser()
	for _, brand := range pilotBrands {
		for _, a := range actions {
			if got := a.run(out, brand); got != http.StatusUnauthorized {
				t.Errorf("signed out on %s, %s: status %d, want 401", brand, a.name, got)
			}
		}
	}
}
