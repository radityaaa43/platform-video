package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// Characters and Voices follow the Brand isolation rules (ADR 0008): another Brand's asset is as missing as an
// unknown one, a Client Viewer reads but never changes, and an Agency-owned asset is no Brand's.

func TestCharacterAndVoiceAccessByRoleAndBrand(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	clientA, clientB := admin.createClient("Kopi Lereng"), admin.createClient("Glow Lab")
	brandIDs := map[string]int64{
		"A1": admin.createBrand(clientA.ID, "Kopi Pagi").ID,
		"A2": admin.createBrand(clientA.ID, "Kopi Senja").ID,
		"B1": admin.createBrand(clientB.ID, "Glow Skin").ID,
	}
	type seeded struct {
		character      characterJSON
		voice          voiceJSON
		voiceVersionID int64
	}
	assets := map[string]seeded{}
	for name, id := range brandIDs {
		seeder := e.joined(admin, id, "seeder-"+name+"@mitra.test", "editor")
		c, _ := seeder.createCharacter(id, "Nadia", "", "n.png", pngFile(t, 300, 300, 1))
		v, _ := seeder.createVoice(id, "Suara")
		vv, st := seeder.lockVoiceVersion(id, v.ID, "id-ID", "s.wav", wavFile(1))
		if len(c.Versions) != 1 || st != http.StatusCreated {
			t.Fatalf("seed %s: %+v, voice version status %d", name, c, st)
		}
		assets[name] = seeded{c, v, vv.ID}
	}

	// access: "rw" reads and changes, "r" only reads, "-" holds no assignment on the Brand.
	people := []struct {
		name   string
		grants [][2]string // Brand, role
		access [3]string   // A1, A2, B1
	}{
		{"Agency Admin without assignments", nil, [3]string{"-", "-", "-"}},
		{"Account Manager of A1", [][2]string{{"A1", "account_manager"}}, [3]string{"rw", "-", "-"}},
		{"Editor of A1", [][2]string{{"A1", "editor"}}, [3]string{"rw", "-", "-"}},
		{"QC Reviewer of A1", [][2]string{{"A1", "qc_reviewer"}}, [3]string{"r", "-", "-"}},
		{"Publisher of A1", [][2]string{{"A1", "publisher"}}, [3]string{"r", "-", "-"}},
		{"Brand Approver of A1", [][2]string{{"A1", "brand_approver"}}, [3]string{"r", "-", "-"}},
		{"Client Viewer of A1", [][2]string{{"A1", "client_viewer"}}, [3]string{"r", "-", "-"}},
		{"Editor of B1", [][2]string{{"B1", "editor"}}, [3]string{"-", "-", "rw"}},
		{"Client Viewer of A1 and Editor of A2", [][2]string{{"A1", "client_viewer"}, {"A2", "editor"}}, [3]string{"r", "rw", "-"}},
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
			access, id, own := p.access[j], brandIDs[brand], assets[brand]
			readWant, writeWant, createWant := http.StatusNotFound, http.StatusNotFound, http.StatusNotFound
			switch access {
			case "r":
				readWant, writeWant, createWant = http.StatusOK, http.StatusForbidden, http.StatusForbidden
			case "rw":
				readWant, createWant = http.StatusOK, http.StatusCreated
				writeWant = http.StatusCreated
			}
			check := func(what string, got, want int) {
				t.Helper()
				if got != want {
					t.Errorf("%s on %s, %s: status %d, want %d", p.name, brand, what, got, want)
				}
			}
			_, st := who.characters(id)
			check("list Characters", st, readWant)
			_, st = who.voices(id)
			check("list Voices", st, readWant)
			check("preview a portrait", who.characterBytes(imagePath(id, own.character.ID, own.character.Versions[0].Master.ID), ""), readWant)
			check("play a Voice Version", who.voiceAudio(id, own.voice.ID, 1), readWant)
			_, st = who.createCharacter(id, fmt.Sprintf("Baru %d", i), "", "n.png", pngFile(t, 300, 300, 2+i))
			check("create a Character", st, createWant)
			_, st = who.createVoice(id, fmt.Sprintf("Baru %d", i))
			check("create a Voice", st, createWant)
			_, st = who.addCharacterImage(id, own.character.ID, "angle", "a.png", pngFile(t, 300, 300, 20+i))
			check("add an angle", st, writeWant)
			_, st = who.lockVoiceVersion(id, own.voice.ID, "id-ID", "s.wav", wavFile(byte(30+i)))
			check("save a Voice Version", st, writeWant)
			_, missing, st := who.lockCharacter(id, own.character.ID)
			lockWant := map[string]int{"-": http.StatusNotFound, "r": http.StatusForbidden, "rw": http.StatusConflict}[access] // the gate refuses an unproven face
			check("lock a Character Version", st, lockWant)
			if access == "rw" && len(missing) == 0 {
				t.Errorf("%s on %s: the refused lock lists no missing check", p.name, brand)
			}
			_, st = who.recordVoiceCheck(id, own.character.ID, own.voiceVersionID)
			check("record the Voice Version check", st, writeWant)

			// Another Brand's asset, asked for through this Brand, is as missing as an unknown one.
			if access == "-" {
				continue
			}
			for other, theirs := range assets {
				if other == brand {
					continue
				}
				check("preview "+other+"'s portrait", who.characterBytes(imagePath(id, theirs.character.ID, theirs.character.Versions[0].Master.ID), ""), http.StatusNotFound)
				check("play "+other+"'s Voice Version", who.voiceAudio(id, theirs.voice.ID, 1), http.StatusNotFound)
				secret := map[string]int{"r": http.StatusForbidden, "rw": http.StatusNotFound}[access]
				_, st = who.addCharacterImage(id, theirs.character.ID, "angle", "smuggled.png", pngFile(t, 300, 300, 9))
				check("add an angle to "+other+"'s Character", st, secret)
				_, _, st = who.lockCharacter(id, theirs.character.ID)
				check("lock "+other+"'s Character", st, secret)
				_, st = who.lockVoiceVersion(id, theirs.voice.ID, "id-ID", "s.wav", wavFile(9))
				check("save a version of "+other+"'s Voice", st, secret)
				_, st = who.recordVoiceCheck(id, own.character.ID, theirs.voiceVersionID)
				check("cite "+other+"'s Voice Version", st, secret)
			}
		}
	}
	for _, f := range e.storedFiles() {
		if strings.HasPrefix(f, "quarantine/") {
			t.Errorf("quarantine still holds %s", f)
		}
	}
}

func TestAgencyOwnedCharactersAndVoicesBelongToNoBrand(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	png := pngFile(t, 300, 300, 1)

	char, st := admin.createCharacterAt("/api/v1/agency/characters", "Maya", "Milik Agency.", "maya.png", png)
	if st != http.StatusCreated || char.Name != "Maya" || len(char.Versions) != 1 || char.Versions[0].Master == nil {
		t.Fatalf("Agency Admin creates an Agency Character: status %d, %+v", st, char)
	}
	voice, st := manager.createVoiceAt("/api/v1/agency/voices", "Suara Agency")
	if st != http.StatusCreated {
		t.Fatalf("Account Manager creates an Agency Voice: status %d", st)
	}
	if _, st := manager.createCharacterAt("/api/v1/agency/characters", "maya", "", "maya.png", png); st != http.StatusConflict {
		t.Errorf("duplicate Agency Character name: status %d, want 409", st)
	}
	// A Brand's own Character may share a name with an Agency one: they have different owners.
	if _, st := editor.createCharacter(brandID, "Maya", "", "maya.png", png); st != http.StatusCreated {
		t.Errorf("Brand Character with an Agency Character's name: status %d, want 201", st)
	}
	// The Agency's file lives outside every Brand's prefix, so no Brand-scoped path or Purge can reach it by mistake.
	if files := strings.Join(e.storedFiles(), ","); !strings.Contains(files, "agency/characters/"+sha(png)) || !strings.Contains(files, fmt.Sprintf("brands/%d/characters/", brandID)) {
		t.Errorf("stored objects %v", files)
	}

	for who, b := range map[string]*browser{"Agency Admin": admin, "Account Manager": manager} {
		var list characterListJSON
		if st := b.send("GET", "/api/v1/agency/characters", "", nil, nil, &list); st != http.StatusOK || len(list.Characters) != 1 || list.Characters[0].Name != "Maya" {
			t.Errorf("%s lists Agency Characters: status %d, %+v", who, st, list)
		}
		var voices voiceListJSON
		if st := b.send("GET", "/api/v1/agency/voices", "", nil, nil, &voices); st != http.StatusOK || len(voices.Voices) != 1 || voices.Voices[0].ID != voice.ID {
			t.Errorf("%s lists Agency Voices: status %d, %+v", who, st, voices)
		}
	}
	for who, b := range map[string]*browser{"Editor": editor, "Client Viewer": viewer} {
		if st := b.send("GET", "/api/v1/agency/characters", "", nil, nil, nil); st != http.StatusForbidden {
			t.Errorf("%s lists Agency Characters: status %d, want 403", who, st)
		}
		if _, st := b.createCharacterAt("/api/v1/agency/characters", "Lain", "", "x.png", png); st != http.StatusForbidden {
			t.Errorf("%s creates an Agency Character: status %d, want 403", who, st)
		}
		if _, st := b.createVoiceAt("/api/v1/agency/voices", "Lain"); st != http.StatusForbidden {
			t.Errorf("%s creates an Agency Voice: status %d, want 403", who, st)
		}
	}

	// A Brand sees an Agency-owned asset only through a Usage Grant, so for now never: not in its lists, and by ID it is missing.
	for who, b := range map[string]*browser{"Editor": editor, "Account Manager": manager, "Client Viewer": viewer} {
		list, _ := b.characters(brandID)
		for _, c := range list.Characters {
			if c.ID == char.ID {
				t.Errorf("%s sees the Agency Character in the Brand's list", who)
			}
		}
		if st := b.characterBytes(imagePath(brandID, char.ID, char.Versions[0].Master.ID), ""); st != http.StatusNotFound {
			t.Errorf("%s previews the Agency portrait through the Brand: status %d, want 404", who, st)
		}
		if st := b.voiceAudio(brandID, voice.ID, 1); st != http.StatusNotFound {
			t.Errorf("%s plays an Agency Voice through the Brand: status %d, want 404", who, st)
		}
	}
	if _, _, st := editor.lockCharacter(brandID, char.ID); st != http.StatusNotFound {
		t.Errorf("a Brand locks an Agency Character: status %d, want 404", st)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.created' AND brand_id IS NULL`); n != 1 {
		t.Errorf("%d Agency-level character.created entries, want 1", n)
	}
}

func TestAgencyVoiceVersionsAreSavedByAgencyStaffAndNeverReachABrandsVoice(t *testing.T) {
	const agencyVoices = "/api/v1/agency/voices"
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	fields := map[string]string{"language": "id-ID", "providerVoiceId": testVoiceID}
	audio := wavFile(1)
	voice, st := manager.createVoiceAt(agencyVoices, "Suara Agency")
	if st != http.StatusCreated {
		t.Fatalf("create an Agency Voice: status %d", st)
	}
	own, _ := editor.createVoice(brandID, "Suara Brand")
	if _, st := editor.lockVoiceVersion(brandID, own.ID, "id-ID", "brand.wav", audio); st != http.StatusCreated {
		t.Fatalf("save the Brand's Voice Version: status %d", st)
	}

	// Every role outside ManageAgencyLibrary is refused, also for an id that does not exist, and nothing is stored.
	outsiders := map[string]*browser{"Editor": editor, "Client Viewer": viewer}
	for _, role := range []string{"qc_reviewer", "publisher", "brand_approver"} {
		outsiders[role] = e.joined(admin, brandID, role+"@mitra.test", role)
	}
	for who, b := range outsiders {
		for _, id := range []int64{voice.ID, own.ID, 999999} {
			if _, st := b.importVoiceVersionAt(agencyVoices, id, fields, "x.wav", audio); st != http.StatusForbidden {
				t.Errorf("%s saves a version of Voice %d on the Agency route: status %d, want 403", who, id, st)
			}
		}
	}
	if files := strings.Join(e.storedFiles(), ","); strings.Contains(files, "agency/voices/") {
		t.Errorf("a refused upload was stored: %s", files)
	}

	// Both roles save, with the checks of a Brand's Voice; the Agency Admin holds no Brand Assignment.
	for i, b := range []*browser{manager, admin} {
		v, st := b.importVoiceVersionAt(agencyVoices, voice.ID, fields, "maya.wav", audio)
		if st != http.StatusCreated || v.Version != int32(i+1) || v.Language != "id-ID" || v.ProviderVoiceID != testVoiceID || v.SHA256 != sha(audio) {
			t.Fatalf("save version %d: status %d, %+v", i+1, st, v)
		}
		if st := b.send("GET", fmt.Sprintf("%s/%d/versions/%d/audio", agencyVoices, voice.ID, i+1), "", nil, nil, nil); st != http.StatusOK {
			t.Errorf("play version %d: status %d, want 200", i+1, st)
		}
	}
	for name, bad := range map[string]struct {
		fields map[string]string
		file   []byte
	}{
		"a language that is no code":     {map[string]string{"language": "Indonesia", "providerVoiceId": testVoiceID}, audio},
		"a name instead of the voice ID": {map[string]string{"language": "id-ID", "providerVoiceId": "Maya"}, audio},
		"a file that is no audio":        {fields, []byte("not audio")},
	} {
		if _, st := manager.importVoiceVersionAt(agencyVoices, voice.ID, bad.fields, "x.wav", bad.file); st < 400 || st >= 500 {
			t.Errorf("%s: status %d, want a refusal", name, st)
		}
	}

	// Neither route reaches the other owner's Voice: it is as missing as an unknown one.
	for _, id := range []int64{own.ID, 999999} {
		if _, st := manager.importVoiceVersionAt(agencyVoices, id, fields, "x.wav", audio); st != http.StatusNotFound {
			t.Errorf("save a version of Voice %d on the Agency route: status %d, want 404", id, st)
		}
	}
	if st := manager.send("GET", fmt.Sprintf("%s/%d/versions/1/audio", agencyVoices, own.ID), "", nil, nil, nil); st != http.StatusNotFound {
		t.Errorf("play a Brand's Voice on the Agency route: status %d, want 404", st)
	}
	if _, st := manager.lockVoiceVersion(brandID, voice.ID, "id-ID", "x.wav", audio); st != http.StatusNotFound {
		t.Errorf("save a version of the Agency's Voice through a Brand: status %d, want 404", st)
	}

	var list voiceListJSON
	manager.send("GET", agencyVoices, "", nil, nil, &list)
	if len(list.Voices) != 1 || len(list.Voices[0].Versions) != 2 {
		t.Errorf("the Agency's Voices after all this: %+v, want one with two versions", list.Voices)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'voice.version_locked' AND brand_id IS NULL`); n != 2 {
		t.Errorf("%d Agency-level voice.version_locked entries, want 2", n)
	}
	if g, st := manager.createGrant(brandID, grantBody("voice", voice.ID)); st != http.StatusCreated || g.AssetID != voice.ID {
		t.Errorf("record a Usage Grant for the new Voice: status %d, %+v", st, g)
	}
}

func TestLibraryEndpointsRequireSignIn(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, _, _ := e.catalogWithEditor()
	signedOut := e.browser()
	v := charactersPath(brandID) + "/1/versions/1"
	for _, call := range []struct{ method, path string }{
		{"GET", charactersPath(brandID)}, {"POST", charactersPath(brandID)},
		{"POST", v + "/images"}, {"GET", v + "/images/1/preview"}, {"POST", v + "/checks/skin_texture"}, {"GET", v + "/checks/1/evidence"}, {"POST", v + "/lock"},
		{"GET", voicesPath(brandID)}, {"POST", voicesPath(brandID)}, {"POST", voicesPath(brandID) + "/1/versions"}, {"GET", voicesPath(brandID) + "/1/versions/1/audio"},
		{"GET", "/api/v1/agency/characters"}, {"POST", "/api/v1/agency/characters"}, {"GET", "/api/v1/agency/voices"}, {"POST", "/api/v1/agency/voices"}, {"POST", "/api/v1/agency/voices/1/versions"},
		{"PUT", agencyVersionPath(1)}, {"POST", agencyVersionPath(1) + "/images"}, {"POST", agencyVersionPath(1) + "/checks/scene_test"}, {"GET", agencyVersionPath(1) + "/checks/1/evidence"}, {"POST", agencyVersionPath(1) + "/lock"},
		{"GET", "/api/v1/agency/characters/1/versions/1/images/1/preview"}, {"GET", "/api/v1/agency/voices/1/versions/1/audio"},
	} {
		if st := signedOut.send(call.method, call.path, "", nil, nil, nil); st != http.StatusUnauthorized {
			t.Errorf("signed out %s %s: status %d, want 401", call.method, call.path, st)
		}
	}
}

func TestConcurrentLocksOfOneCharacterVersionSucceedOnce(t *testing.T) {
	f := newGateFixture(t)
	for _, check := range []string{"skin_texture", "reference_angles", "voice_version", "lip_sync"} {
		f.record(f.editor, check)
	}
	f.scene(f.editor, f.sceneA)
	f.scene(f.editor, f.sceneB)

	racers := make([]*browser, 6)
	for i := range racers {
		racers[i] = f.e.joined(f.admin, f.brandID, fmt.Sprintf("racer%d@mitra.test", i), "editor")
	}
	statuses := make(chan int, len(racers))
	var wg sync.WaitGroup
	for _, b := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, st := b.lockCharacter(f.brandID, f.character.ID)
			statuses <- st
		}()
	}
	wg.Wait()
	close(statuses)
	counts := map[int]int{}
	for st := range statuses {
		counts[st]++
	}
	if counts[http.StatusOK] != 1 || counts[http.StatusConflict] != cap(statuses)-1 {
		t.Fatalf("statuses %v, want one 200 and the rest 409", counts)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.version_locked'`); n != 1 {
		t.Fatalf("%d lock audit entries, want 1", n)
	}
}
