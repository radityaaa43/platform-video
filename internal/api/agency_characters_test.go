package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const agencyCharacters = "/api/v1/agency/characters"

// agencySceneGap is the Scene-test line for an Agency-owned Character, whose test names a setting.
var agencySceneGap = gateGapJSON{"scene_test", "Uji di sedikitnya dua latar berbeda belum dicatat."}

func agencyVersionPath(characterID int64) string {
	return fmt.Sprintf("%s/%d/versions/1", agencyCharacters, characterID)
}

// check records a gate check of the Character Version at path with a file as its evidence.
func (b *browser) check(path, check string, fields map[string]string, filename string, content []byte) (characterVersionJSON, int) {
	b.e.t.Helper()
	var v characterVersionJSON
	st := b.uploadForm(path+"/checks/"+check, fields, filename, content, &v)
	return v, st
}

// lockAt locks the Character Version at path and returns the checks a refusal lists.
func (b *browser) lockAt(path string) (v characterVersionJSON, missing []gateGapJSON, status int) {
	b.e.t.Helper()
	var out struct {
		characterVersionJSON
		Missing []gateGapJSON `json:"missing"`
	}
	status = b.do("POST", path+"/lock", nil, &out)
	return out.characterVersionJSON, out.Missing, status
}

// settings are the settings the version's Scene tests name, in the order they were recorded.
func settings(v characterVersionJSON) []string {
	out := []string{}
	for _, k := range v.Checks {
		if k.Check == "scene_test" {
			out = append(out, k.Setting)
		}
	}
	return out
}

// agencyVoiceVersion saves a Voice Version the Agency owns and returns its ID.
func (b *browser) agencyVoiceVersion(name string) int64 {
	b.e.t.Helper()
	voice, _ := b.createVoiceAt("/api/v1/agency/voices", name)
	vv, st := b.importVoiceVersionAt("/api/v1/agency/voices", voice.ID, map[string]string{"language": "id-ID", "providerVoiceId": testVoiceID}, "maya.wav", wavFile(1))
	if st != http.StatusCreated {
		b.e.t.Fatalf("Agency Voice Version: status %d, %s", st, b.body)
	}
	return vv.ID
}

// The Agency's Character takes the same steps as a Brand's, from creation to lock, and then a Brand with a Usage Grant
// may pin it. Its Scene test names a setting in words, and two different settings pass.
func TestAgencyStaffTakeACharacterFromCreationToLock(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, admin, editor, _ := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	frame := pngFile(t, 400, 400, 9)
	c, st := admin.createCharacterAt(agencyCharacters, "Maya", "Presenter ramah.", "maya.png", pngFile(t, 512, 512, 1))
	if st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	path := agencyVersionPath(c.ID)

	var v characterVersionJSON
	if st := manager.do("PUT", path, map[string]string{"subject": "woman", "pronouns": "she_her", "physicalDescription": "Early 30s."}, &v); st != http.StatusOK || v.Subject != "woman" || len(v.Prompts) == 0 {
		t.Fatalf("identity: status %d, %+v", st, v)
	}
	angle := pngFile(t, 300, 300, 2)
	if st := admin.uploadForm(path+"/images", map[string]string{"kind": "angle"}, "side.png", angle, &v); st != http.StatusCreated || len(v.Angles) != 1 {
		t.Fatalf("angle: status %d, %+v", st, v)
	}
	if st := manager.characterBytes(fmt.Sprintf("%s/images/%d/preview", path, v.Angles[0].ID), ""); st != http.StatusOK || sha(manager.raw) != sha(angle) {
		t.Errorf("preview the angle: status %d", st)
	}
	if _, missing, st := admin.lockAt(path); st != http.StatusConflict || len(missing) != 5 || missing[2] != agencySceneGap {
		t.Fatalf("lock with nothing recorded: status %d, missing %v", st, missing)
	}

	for check, evidence := range map[string][]byte{"skin_texture": frame, "reference_angles": frame, "lip_sync": goodVideo(t)} {
		if v, st = manager.check(path, check, nil, check+".bin", evidence); st != http.StatusCreated {
			t.Fatalf("%s: status %d, %s", check, st, manager.body)
		}
	}
	if st := admin.characterBytes(fmt.Sprintf("%s/checks/%d/evidence", path, v.Checks[0].ID), ""); st != http.StatusOK {
		t.Errorf("open the evidence: status %d", st)
	}

	// The Voice check takes only an Agency-owned Voice Version: a Brand's is as missing as an unknown one.
	own, _ := editor.createVoice(brandID, "Suara Brand")
	brandVoice, _ := editor.lockVoiceVersion(brandID, own.ID, "id-ID", "brand.wav", wavFile(2))
	for _, id := range []int64{brandVoice.ID, 999999} {
		if st := manager.do("POST", path+"/checks/voice_version", map[string]int64{"voiceVersionId": id}, nil); st != http.StatusNotFound {
			t.Errorf("cite Voice Version %d: status %d, want 404", id, st)
		}
	}
	if st := manager.do("POST", path+"/checks/voice_version", map[string]int64{"voiceVersionId": manager.agencyVoiceVersion("Suara Maya")}, &v); st != http.StatusCreated {
		t.Fatalf("voice_version: status %d", st)
	}

	// The Scene test names a setting, never a Scene; a Brand's Scene is not even looked up.
	scene, _ := editor.createScene(brandID, "Dapur", "dapur.png", pngFile(t, 300, 300, 3))
	for name, fields := range map[string]map[string]string{
		"nothing":               nil,
		"a blank setting":       {"setting": " \t "},
		"a setting too long":    {"setting": strings.Repeat("a", 101)},
		"a Brand's Scene":       {"sceneId": fmt.Sprint(scene.ID)},
		"a Scene and a setting": {"sceneId": fmt.Sprint(scene.ID), "setting": "kafe"},
	} {
		if _, st := admin.check(path, "scene_test", fields, "scene.png", frame); st != http.StatusBadRequest {
			t.Errorf("Scene test naming %s: status %d, want 400", name, st)
		}
	}
	if _, st := admin.check(path, "skin_texture", map[string]string{"setting": "kafe"}, "skin.png", frame); st != http.StatusBadRequest {
		t.Errorf("a setting on another check: status %d, want 400", st)
	}
	// The same setting twice is one test, however it is spelled.
	for _, setting := range []string{"kafe tepi pantai", "  Kafe  Tepi Pantai ", "KAFE TEPIPANTAI"} {
		if v, st = admin.check(path, "scene_test", map[string]string{"setting": setting}, "scene.png", frame); st != http.StatusCreated {
			t.Fatalf("Scene test in %q: status %d, %s", setting, st, admin.body)
		}
	}
	if got := settings(v); len(got) != 1 || got[0] != "KAFE TEPIPANTAI" {
		t.Errorf("one setting spelled three ways is recorded as %q", got)
	}
	if _, missing, st := admin.lockAt(path); st != http.StatusConflict || len(missing) != 1 || missing[0] != agencySceneGap {
		t.Fatalf("lock with one setting: status %d, missing %v", st, missing)
	}
	if v, st = admin.check(path, "scene_test", map[string]string{"setting": "pantai"}, "scene.png", frame); st != http.StatusCreated || len(v.Missing) != 0 || len(settings(v)) != 2 {
		t.Fatalf("a second setting: status %d, %+v", st, v)
	}

	// A Brand may pin the locked version only with a valid Usage Grant.
	grant := func() {
		t.Helper()
		if _, st := manager.createGrant(brandID, grantBody("character", c.ID)); st != http.StatusCreated {
			t.Fatalf("grant: status %d", st)
		}
	}
	pin := func() int {
		_, st := manager.createCampaign(brandID, campaignBody("Peluncuran", c.Versions[0].ID, skuID))
		return st
	}
	locked, _, st := manager.lockAt(path)
	if st != http.StatusOK || !locked.Locked || locked.LockedBy != "manager@mitra.test" {
		t.Fatalf("lock: status %d, %+v", st, locked)
	}
	if st := pin(); st != http.StatusBadRequest {
		t.Errorf("pin without a grant: status %d, want 400", st)
	}
	grant()
	if st := pin(); st != http.StatusCreated {
		t.Errorf("pin with a grant: status %d, %s", st, manager.body)
	}

	for what, st := range map[string]int{
		"identity": admin.do("PUT", path, map[string]string{"subject": "man", "pronouns": "he_him", "physicalDescription": ""}, nil),
		"image":    admin.uploadForm(path+"/images", map[string]string{"kind": "master"}, "late.png", frame, nil),
		"check":    admin.uploadForm(path+"/checks/scene_test", map[string]string{"setting": "kamar"}, "late.png", frame, nil),
		"lock":     admin.do("POST", path+"/lock", nil, nil),
	} {
		if st != http.StatusConflict {
			t.Errorf("%s of a locked version: status %d, want 409", what, st)
		}
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.version_locked' AND brand_id IS NULL`); n != 1 {
		t.Errorf("%d Agency-level character.version_locked entries, want 1", n)
	}
}

// Every Agency Character route is for ManageAgencyLibrary alone, and neither owner's routes reach the other's Character.
func TestAgencyCharacterRoutesAreClosedToOtherRolesAndToBrandCharacters(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	frame := pngFile(t, 400, 400, 9)
	agency, _ := admin.createCharacterAt(agencyCharacters, "Maya", "", "maya.png", pngFile(t, 512, 512, 1))
	brand, _ := editor.createCharacter(brandID, "Nadia", "", "nadia.png", pngFile(t, 512, 512, 2))
	agencyPath, brandPath := agencyVersionPath(agency.ID), versionPath(brandID, brand.ID, 1)
	agencyCheck, st := admin.check(agencyPath, "scene_test", map[string]string{"setting": "kafe"}, "kafe.png", frame)
	if st != http.StatusCreated {
		t.Fatalf("Agency check: status %d, %s", st, admin.body)
	}
	brandCheck, st := editor.check(brandPath, "skin_texture", nil, "skin.png", frame)
	if st != http.StatusCreated {
		t.Fatalf("Brand check: status %d", st)
	}
	agencyVoice := manager.agencyVoiceVersion("Suara Maya")

	// refused asks for every step of the version at path, naming the given image and check, and wants the same answer each time.
	refused := func(who string, b *browser, path string, imageID, checkID int64, sceneTest map[string]string, want int) {
		t.Helper()
		for what, st := range map[string]int{
			"set the identity":    b.do("PUT", path, map[string]string{"subject": "man", "pronouns": "he_him", "physicalDescription": ""}, nil),
			"add an image":        b.uploadForm(path+"/images", map[string]string{"kind": "angle"}, "x.png", frame, nil),
			"preview an image":    b.characterBytes(fmt.Sprintf("%s/images/%d/preview", path, imageID), ""),
			"record a check":      b.uploadForm(path+"/checks/skin_texture", nil, "x.png", frame, nil),
			"record a Scene test": b.uploadForm(path+"/checks/scene_test", sceneTest, "x.png", frame, nil),
			"cite a Voice":        b.do("POST", path+"/checks/voice_version", map[string]int64{"voiceVersionId": agencyVoice}, nil),
			"open the evidence":   b.characterBytes(fmt.Sprintf("%s/checks/%d/evidence", path, checkID), ""),
			"lock":                b.do("POST", path+"/lock", nil, nil),
			"list the Studies":    b.do("GET", path+"/studies", nil, nil),
			"generate Studies":    b.do("POST", path+"/studies", map[string]any{"source": "cafe", "count": 1}, nil),
			"choose a Study":      b.do("POST", path+"/studies/1/choose", nil, nil),
			"open a Study":        b.characterBytes(path+"/studies/1/image", ""),
		} {
			if st != want {
				t.Errorf("%s: %s at %s: status %d, want %d", who, what, path, st, want)
			}
		}
	}
	agencyImage, brandImage := agency.Versions[0].Master.ID, brand.Versions[0].Master.ID
	setting := map[string]string{"setting": "pantai"}
	outsiders := map[string]*browser{"Editor": editor, "Client Viewer": viewer}
	for _, role := range []string{"qc_reviewer", "publisher", "brand_approver"} {
		outsiders[role] = e.joined(admin, brandID, role+"@mitra.test", role)
	}
	for who, b := range outsiders {
		refused(who, b, agencyPath, agencyImage, agencyCheck.Checks[0].ID, setting, http.StatusForbidden)
	}

	// A Brand's Character does not exist on the Agency routes, nor the Agency's on a Brand's.
	refused("Account Manager", manager, agencyVersionPath(brand.ID), brandImage, brandCheck.Checks[0].ID, setting, http.StatusNotFound)
	scene, _ := editor.createScene(brandID, "Dapur", "dapur.png", pngFile(t, 300, 300, 3))
	sceneTest := map[string]string{"sceneId": fmt.Sprint(scene.ID)}
	refused("Editor", editor, versionPath(brandID, agency.ID, 1), agencyImage, agencyCheck.Checks[0].ID, sceneTest, http.StatusNotFound)
	// Nor does another owner's image, check or Voice Version under one's own Character.
	for what, st := range map[string]int{
		"a Brand's image on the Agency route":         manager.characterBytes(fmt.Sprintf("%s/images/%d/preview", agencyPath, brandImage), ""),
		"a Brand's check on the Agency route":         manager.characterBytes(fmt.Sprintf("%s/checks/%d/evidence", agencyPath, brandCheck.Checks[0].ID), ""),
		"the Agency's image on a Brand route":         manager.characterBytes(fmt.Sprintf("%s/images/%d/preview", brandPath, agencyImage), ""),
		"the Agency's check on a Brand route":         manager.characterBytes(fmt.Sprintf("%s/checks/%d/evidence", brandPath, agencyCheck.Checks[0].ID), ""),
		"the Agency's Voice Version on a Brand route": manager.do("POST", brandPath+"/checks/voice_version", map[string]int64{"voiceVersionId": agencyVoice}, nil),
	} {
		if st != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", what, st)
		}
	}
	// A Brand's Scene test still cites a Scene: a setting in words is no evidence there.
	for name, fields := range map[string]map[string]string{"a setting": setting, "a Scene and a setting": {"sceneId": fmt.Sprint(scene.ID), "setting": "pantai"}} {
		if _, st := editor.check(brandPath, "scene_test", fields, "x.png", frame); st != http.StatusBadRequest {
			t.Errorf("a Brand's Scene test naming %s: status %d, want 400", name, st)
		}
	}
}

// The cafe and beach Studies are the Scene test of an Agency-owned Character, one setting each; a second cafe replaces
// the first. For a Brand's Character they stay a comparison.
func TestAgencyCrossSceneStudiesPassTheSceneTest(t *testing.T) {
	e, _ := newStudyEnv(t)
	brandID, _, admin, editor, _ := e.catalogWithEditor()
	portrait := pngFile(t, 512, 640, 1)
	c, _ := admin.createCharacterAt(agencyCharacters, "Maya", "", "maya.png", portrait)
	path := agencyVersionPath(c.ID)
	admin.do("PUT", path, map[string]string{"subject": "woman", "pronouns": "she_her", "physicalDescription": ""}, nil)
	scene, _ := editor.createScene(brandID, "Dapur", "dapur.png", pngFile(t, 360, 640, 3))
	if st := admin.do("POST", path+"/studies", map[string]any{"source": "recreate", "count": 1, "sceneId": scene.ID}, nil); st != http.StatusNotFound {
		t.Errorf("place the Agency's Character in a Brand's Scene: status %d, want 404", st)
	}
	for _, source := range []string{"cafe", "cafe", "beach"} {
		if _, st := admin.generateStudies(path, source, 1); st != http.StatusCreated {
			t.Fatalf("%s: status %d, %s", source, st, admin.body)
		}
	}
	studies := admin.awaitStudies(path, 3) // newest first: beach, cafe, cafe
	var v characterVersionJSON
	choose := func(id int64) {
		t.Helper()
		if st := admin.do("POST", fmt.Sprintf("%s/studies/%d/choose", path, id), nil, &v); st != http.StatusOK {
			t.Fatalf("choose Study %d: status %d, %s", id, st, admin.body)
		}
	}
	missing := func() bool {
		for _, g := range v.Missing {
			if g == agencySceneGap {
				return true
			}
		}
		return false
	}
	choose(studies[2].ID)
	choose(studies[1].ID)
	if got := settings(v); len(got) != 1 || got[0] != "kafe" || !missing() {
		t.Fatalf("two cafe Studies: settings %q, missing %v", got, v.Missing)
	}
	choose(studies[0].ID)
	if got := settings(v); len(got) != 2 || got[1] != "pantai" || missing() {
		t.Fatalf("cafe and beach: settings %q, missing %v", got, v.Missing)
	}

	own, _ := editor.createCharacter(brandID, "Nadia", "", "nadia.png", portrait)
	ownPath := versionPath(brandID, own.ID, 1)
	editor.setIdentity(brandID, own.ID, "woman", "she_her", "")
	editor.generateStudies(ownPath, "cafe", 1)
	study := editor.awaitStudies(ownPath, 1)[0]
	if st := editor.do("POST", fmt.Sprintf("%s/studies/%d/choose", ownPath, study.ID), nil, nil); st != http.StatusBadRequest {
		t.Errorf("choose a Brand's cafe Study: status %d, want 400", st)
	}
	// Neither owner chooses the other's Study.
	for _, cross := range []struct {
		b    *browser
		path string
		id   int64
	}{{admin, path, study.ID}, {editor, ownPath, studies[0].ID}} {
		if st := cross.b.do("POST", fmt.Sprintf("%s/studies/%d/choose", cross.path, cross.id), nil, nil); st != http.StatusNotFound {
			t.Errorf("choose another owner's Study at %s: status %d, want 404", cross.path, st)
		}
		if st := cross.b.characterBytes(fmt.Sprintf("%s/studies/%d/image", cross.path, cross.id), ""); st != http.StatusNotFound {
			t.Errorf("open another owner's Study at %s: status %d, want 404", cross.path, st)
		}
	}
}
