package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type characterImageJSON struct {
	ID          int64  `json:"id"`
	Kind        string `json:"kind"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	Width       int32  `json:"width"`
	Height      int32  `json:"height"`
	CreatedBy   string `json:"createdBy"`
	CreatedAt   string `json:"createdAt"`

	ShowsRealPerson *bool  `json:"showsRealPerson"`
	LicenseNote     string `json:"licenseNote"`
}

type characterCheckJSON struct {
	ID             int64  `json:"id"`
	Check          string `json:"check"`
	SceneID        int64  `json:"sceneId"`
	SceneName      string `json:"sceneName"`
	Setting        string `json:"setting"`
	VoiceVersionID int64  `json:"voiceVersionId"`
	VoiceName      string `json:"voiceName"`
	VoiceVersion   int32  `json:"voiceVersion"`
	Filename       string `json:"filename"`
	ContentType    string `json:"contentType"`
	RecordedBy     string `json:"recordedBy"`
	RecordedAt     string `json:"recordedAt"`
}

type gateGapJSON struct {
	Check   string `json:"check"`
	Message string `json:"message"`
}

type characterVersionJSON struct {
	ID        int64                `json:"id"`
	Version   int32                `json:"version"`
	Locked    bool                 `json:"locked"`
	LockedAt  string               `json:"lockedAt"`
	LockedBy  string               `json:"lockedBy"`
	CreatedBy string               `json:"createdBy"`
	Master    *characterImageJSON  `json:"master"`
	Angles    []characterImageJSON `json:"angles"`
	Checks    []characterCheckJSON `json:"checks"`
	Missing   []gateGapJSON        `json:"missing"`

	Subject             string  `json:"subject"`
	Pronouns            string  `json:"pronouns"`
	PhysicalDescription *string `json:"physicalDescription"`

	Prompts []filledPromptJSON `json:"prompts"`
}

type filledPromptJSON struct {
	TemplateID string `json:"templateId"`
	Version    int    `json:"version"`
	Step       string `json:"step"`
	Model      string `json:"model"`
	Settings   string `json:"settings"`
	Text       string `json:"text"`
}

type characterJSON struct {
	ID        int64                  `json:"id"`
	Name      string                 `json:"name"`
	Persona   string                 `json:"persona"`
	CreatedBy string                 `json:"createdBy"`
	CreatedAt string                 `json:"createdAt"`
	Versions  []characterVersionJSON `json:"versions"`
}

type characterListJSON struct {
	CanManage  bool            `json:"canManage"`
	Characters []characterJSON `json:"characters"`
}

// gateMessages are the Indonesian lines the API gives for each unmet gate check, in gate order.
var gateMessages = []gateGapJSON{
	{"skin_texture", "Tekstur kulit realistis belum dicatat."},
	{"reference_angles", "Sudut referensi belum dicatat."},
	{"scene_test", "Uji di sedikitnya dua Scene berbeda belum dicatat."},
	{"voice_version", "Voice Version yang tersimpan belum dicatat."},
	{"lip_sync", "Uji lip-sync belum dicatat."},
}

func charactersPath(brandID int64) string {
	return fmt.Sprintf("/api/v1/brands/%d/characters", brandID)
}

func versionPath(brandID, characterID int64, version int32) string {
	return fmt.Sprintf("%s/%d/versions/%d", charactersPath(brandID), characterID, version)
}

func (b *browser) createCharacterAt(path, name, persona, filename string, content []byte) (characterJSON, int) {
	b.e.t.Helper()
	var c characterJSON
	// The portraits of these tests show no real person; master_consent_test.go covers the question itself.
	st := b.uploadForm(path, map[string]string{"name": name, "persona": persona, "realPerson": "no"}, filename, content, &c)
	return c, st
}

func (b *browser) createCharacter(brandID int64, name, persona, filename string, content []byte) (characterJSON, int) {
	b.e.t.Helper()
	return b.createCharacterAt(charactersPath(brandID), name, persona, filename, content)
}

func (b *browser) characters(brandID int64) (characterListJSON, int) {
	b.e.t.Helper()
	var l characterListJSON
	st := b.send("GET", charactersPath(brandID), "", nil, nil, &l)
	return l, st
}

func (b *browser) addCharacterImage(brandID, characterID int64, kind, filename string, content []byte) (characterVersionJSON, int) {
	b.e.t.Helper()
	var v characterVersionJSON
	st := b.uploadForm(versionPath(brandID, characterID, 1)+"/images", map[string]string{"kind": kind, "realPerson": "no"}, filename, content, &v)
	return v, st
}

func (b *browser) recordCheck(brandID, characterID int64, check string, fields map[string]string, filename string, content []byte) (characterVersionJSON, int) {
	b.e.t.Helper()
	var v characterVersionJSON
	st := b.uploadForm(versionPath(brandID, characterID, 1)+"/checks/"+check, fields, filename, content, &v)
	return v, st
}

func (b *browser) recordVoiceCheck(brandID, characterID, voiceVersionID int64) (characterVersionJSON, int) {
	b.e.t.Helper()
	var v characterVersionJSON
	st := b.do("POST", versionPath(brandID, characterID, 1)+"/checks/voice_version", map[string]int64{"voiceVersionId": voiceVersionID}, &v)
	return v, st
}

// lockCharacter locks version 1 of a Brand's Character.
func (b *browser) lockCharacter(brandID, characterID int64) (v characterVersionJSON, missing []gateGapJSON, status int) {
	b.e.t.Helper()
	return b.lockAt(versionPath(brandID, characterID, 1))
}

// lockAt locks the Character Version at path. A gate failure comes back as the list of missing checks.
func (b *browser) lockAt(path string) (v characterVersionJSON, missing []gateGapJSON, status int) {
	b.e.t.Helper()
	status = b.do("POST", path+"/lock", nil, &v)
	if status == http.StatusConflict {
		var f struct {
			Error   string        `json:"error"`
			Missing []gateGapJSON `json:"missing"`
		}
		if err := json.Unmarshal([]byte(b.body), &f); err != nil {
			b.e.t.Fatal(err)
		}
		if f.Error == "gate_failed" {
			missing = f.Missing
		}
	}
	return v, missing, status
}

// setIdentity sets the subject, pronouns and physical description of version 1.
func (b *browser) setIdentity(brandID, characterID int64, subject, pronouns, description string) (characterVersionJSON, int) {
	b.e.t.Helper()
	var v characterVersionJSON
	st := b.do("PUT", versionPath(brandID, characterID, 1), map[string]string{"subject": subject, "pronouns": pronouns, "physicalDescription": description}, &v)
	return v, st
}

func (b *browser) characterBytes(path string, byteRange string) int {
	b.e.t.Helper()
	hdr := map[string]string{}
	if byteRange != "" {
		hdr["Range"] = byteRange
	}
	return b.send("GET", path, "", nil, hdr, nil)
}

func imagePath(brandID, characterID, imageID int64) string {
	return fmt.Sprintf("%s/images/%d/preview", versionPath(brandID, characterID, 1), imageID)
}

func TestEditorCreatesACharacterWithPersonaPortraitAndAngles(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	portrait, front := pngFile(t, 512, 640, 1), jpegFile(t, 400, 500, 2)

	c, st := editor.createCharacter(brandID, "  Nadia ", "Perempuan 28 tahun, ramah, bicara santai.", "nadia.png", portrait)
	if st != http.StatusCreated || c.ID == 0 || c.Name != "Nadia" || c.Persona != "Perempuan 28 tahun, ramah, bicara santai." || c.CreatedBy != "editor@mitra.test" || len(c.Versions) != 1 {
		t.Fatalf("create: status %d, %+v", st, c)
	}
	v := c.Versions[0]
	if v.Version != 1 || v.Locked || v.Master == nil || v.Master.Kind != "master" || v.Master.Filename != "nadia.png" || v.Master.ContentType != "image/png" ||
		v.Master.SHA256 != sha(portrait) || v.Master.Width != 512 || v.Master.Height != 640 || v.Master.CreatedBy != "editor@mitra.test" ||
		len(v.Angles) != 0 || len(v.Checks) != 0 || fmt.Sprint(v.Missing) != fmt.Sprint(append(identityGaps, gateMessages...)) || v.Subject != "" || v.Pronouns != "" {
		t.Fatalf("draft version: %+v", v)
	}

	afterAngle, st := manager.addCharacterImage(brandID, c.ID, "angle", "front.jpg", front)
	if st != http.StatusCreated || len(afterAngle.Angles) != 1 || afterAngle.Angles[0].Kind != "angle" || afterAngle.Angles[0].ContentType != "image/jpeg" || afterAngle.Angles[0].CreatedBy != "manager@mitra.test" {
		t.Fatalf("add angle: status %d, %+v", st, afterAngle)
	}
	if _, st := editor.addCharacterImage(brandID, c.ID, "angle", "side.png", pngFile(t, 300, 300, 3)); st != http.StatusCreated {
		t.Fatalf("second angle: status %d", st)
	}
	// A new master portrait replaces the draft's old one; there is never more than one.
	newMaster := pngFile(t, 600, 600, 4)
	replaced, st := editor.addCharacterImage(brandID, c.ID, "master", "master2.png", newMaster)
	if st != http.StatusCreated || replaced.Master == nil || replaced.Master.SHA256 != sha(newMaster) || len(replaced.Angles) != 2 {
		t.Fatalf("replace master: status %d, %+v", st, replaced)
	}

	for who, b := range map[string]*browser{"Editor": editor, "Account Manager": manager, "Client Viewer": viewer} {
		list, st := b.characters(brandID)
		if st != http.StatusOK || list.CanManage != (b != viewer) || len(list.Characters) != 1 || list.Characters[0].Persona != c.Persona {
			t.Fatalf("%s lists: status %d, %+v", who, st, list)
		}
		got := list.Characters[0].Versions[0]
		if got.Master == nil || got.Master.SHA256 != sha(newMaster) || len(got.Angles) != 2 {
			t.Fatalf("%s sees %+v", who, got)
		}
		if st := b.characterBytes(imagePath(brandID, c.ID, got.Master.ID), ""); st != http.StatusOK || !bytes.Equal(b.raw, newMaster) || b.header.Get("Content-Type") != "image/png" {
			t.Fatalf("%s previews the portrait: status %d, %d bytes, headers %v", who, st, len(b.raw), b.header)
		}
	}
	// Images are stored privately, content-addressed within the Brand; the first master stays as an unreferenced object.
	for _, f := range e.storedFiles() {
		if !strings.HasPrefix(f, fmt.Sprintf("brands/%d/characters/", brandID)) {
			t.Errorf("unexpected stored object %s", f)
		}
	}
}

func TestACharacterWithoutAMasterPortraitCannotBeLockedUntilItHasOne(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, editor, _ := e.catalogWithEditor()

	c, st := editor.createCharacter(brandID, "Nadia", "Presenter ramah.", "", nil)
	if st != http.StatusCreated || len(c.Versions) != 1 || c.Versions[0].Master != nil {
		t.Fatalf("create with name and persona only: status %d, %+v", st, c)
	}
	needsPortrait := func() bool {
		_, missing, st := editor.lockCharacter(brandID, c.ID)
		if st != http.StatusConflict {
			t.Fatalf("lock: status %d", st)
		}
		return slices.Contains(missing, gateGapJSON{Check: "master_portrait", Message: "Potret master belum ada."})
	}
	if !needsPortrait() {
		t.Fatal("lock without a master portrait does not list it as missing")
	}
	if _, st := editor.addCharacterImage(brandID, c.ID, "master", "nadia.png", pngFile(t, 512, 512, 1)); st != http.StatusCreated {
		t.Fatalf("add the master portrait: status %d", st)
	}
	if needsPortrait() {
		t.Fatal("the uploaded master portrait is still listed as missing")
	}
}

func TestCharacterInputIsValidatedAndRefusedFilesLeaveNothingBehind(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, editor, viewer := e.catalogWithEditor()
	png := pngFile(t, 300, 300, 1)
	c, _ := editor.createCharacter(brandID, "Nadia", "", "n.png", png)
	before := len(e.storedFiles())

	if _, st := editor.createCharacter(brandID, " nadia ", "", "n.png", png); st != http.StatusConflict {
		t.Errorf("duplicate name ignoring case: status %d, want 409", st)
	}
	for name, c := range map[string]struct {
		name, persona string
		content       []byte
		want          int
	}{
		"a blank name":                {"  ", "", png, http.StatusBadRequest},
		"a name over 100 characters":  {strings.Repeat("n", 101), "", png, http.StatusBadRequest},
		"a persona over 2000":         {"Lain", strings.Repeat("p", 2001), png, http.StatusBadRequest},
		"a file that is not an image": {"Lain", "", []byte("not an image"), http.StatusBadRequest},
		"audio as the portrait":       {"Lain", "", wavFile(1), http.StatusBadRequest},
	} {
		if _, st := editor.createCharacter(brandID, c.name, c.persona, "x.png", c.content); st != c.want {
			t.Errorf("%s: status %d, want %d", name, st, c.want)
		}
	}
	if _, st := editor.addCharacterImage(brandID, c.ID, "profile", "x.png", png); st != http.StatusBadRequest {
		t.Errorf("an unknown image kind: status %d, want 400", st)
	}
	if _, st := viewer.createCharacter(brandID, "Lain", "", "x.png", png); st != http.StatusForbidden {
		t.Errorf("Client Viewer creates a Character: status %d, want 403", st)
	}
	if _, st := viewer.addCharacterImage(brandID, c.ID, "angle", "x.png", png); st != http.StatusForbidden {
		t.Errorf("Client Viewer adds an angle: status %d, want 403", st)
	}
	if n := len(e.storedFiles()); n != before {
		t.Errorf("refused uploads left %d objects behind", n-before)
	}
}

// gateFixture is a Brand with an Editor, a Character and the pieces its gate needs: two Scenes and a Voice Version.
type gateFixture struct {
	e              *env
	brandID        int64
	admin, editor  *browser
	viewer         *browser
	character      characterJSON
	sceneA, sceneB int64
	voice          voiceJSON
	voiceVersionID int64
	frame, clip    []byte
}

func newGateFixture(t *testing.T) *gateFixture {
	t.Helper()
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	f := &gateFixture{e: e, brandID: brandID, admin: admin, editor: editor, viewer: viewer, frame: pngFile(t, 400, 400, 9), clip: goodVideo(t)}
	f.character, _ = editor.createCharacter(brandID, "Nadia", "Presenter ramah.", "nadia.png", pngFile(t, 512, 512, 1))
	a, _ := editor.createScene(brandID, "Dapur", "kitchen.png", pngFile(t, 300, 300, 2))
	b, _ := editor.createScene(brandID, "Kafe", "cafe.png", pngFile(t, 300, 300, 3))
	f.sceneA, f.sceneB = a.ID, b.ID
	f.voice, _ = editor.createVoice(brandID, "Nadia ID")
	vv, st := editor.lockVoiceVersion(brandID, f.voice.ID, "id-ID", "nadia.wav", wavFile(1))
	if st != http.StatusCreated {
		t.Fatalf("voice version: status %d", st)
	}
	f.voiceVersionID = vv.ID
	if _, st := editor.setIdentity(brandID, f.character.ID, "woman", "she_her", ""); st != http.StatusOK {
		t.Fatalf("identity: status %d", st)
	}
	return f
}

func (f *gateFixture) record(b *browser, check string) (characterVersionJSON, int) {
	f.e.t.Helper()
	switch check {
	case "voice_version":
		return b.recordVoiceCheck(f.brandID, f.character.ID, f.voiceVersionID)
	case "lip_sync":
		return b.recordCheck(f.brandID, f.character.ID, check, nil, "lipsync.mp4", f.clip)
	}
	return b.recordCheck(f.brandID, f.character.ID, check, nil, check+".png", f.frame)
}

func (f *gateFixture) scene(b *browser, sceneID int64) (characterVersionJSON, int) {
	f.e.t.Helper()
	return b.recordCheck(f.brandID, f.character.ID, "scene_test", map[string]string{"sceneId": fmt.Sprint(sceneID)}, "scene.png", f.frame)
}

func TestLockingACharacterVersionNeedsAllFiveChecks(t *testing.T) {
	f := newGateFixture(t)
	editor, c := f.editor, f.character
	manager := f.e.joined(f.admin, f.brandID, "manager@mitra.test", "account_manager")

	// With nothing recorded, the lock refuses and lists every check in Indonesian.
	if _, missing, st := editor.lockCharacter(f.brandID, c.ID); st != http.StatusConflict || fmt.Sprint(missing) != fmt.Sprint(gateMessages) {
		t.Fatalf("lock with nothing recorded: status %d, missing %v", st, missing)
	}

	// Each check is recorded with its evidence and the person who recorded it.
	v, st := f.record(editor, "skin_texture")
	if st != http.StatusCreated || len(v.Checks) != 1 || v.Checks[0].Check != "skin_texture" || v.Checks[0].Filename != "skin_texture.png" ||
		v.Checks[0].ContentType != "image/png" || v.Checks[0].RecordedBy != "editor@mitra.test" || v.Checks[0].RecordedAt == "" || len(v.Missing) != 4 {
		t.Fatalf("skin_texture: status %d, %+v", st, v)
	}
	if _, st := f.record(manager, "reference_angles"); st != http.StatusCreated {
		t.Fatalf("reference_angles: status %d", st)
	}
	if _, missing, st := editor.lockCharacter(f.brandID, c.ID); st != http.StatusConflict || fmt.Sprint(missing) != fmt.Sprint(gateMessages[2:]) {
		t.Fatalf("lock with two of five: status %d, missing %v", st, missing)
	}

	// The Scene test needs two distinct Scenes: the same Scene twice is one.
	for i := 0; i < 2; i++ {
		if _, st := f.scene(editor, f.sceneA); st != http.StatusCreated {
			t.Fatalf("scene test in Dapur (%d): status %d", i, st)
		}
	}
	if _, missing, st := editor.lockCharacter(f.brandID, c.ID); st != http.StatusConflict || len(missing) != 3 || missing[0].Check != "scene_test" {
		t.Fatalf("lock after one Scene: status %d, missing %v", st, missing)
	}
	v, st = f.scene(editor, f.sceneB)
	if st != http.StatusCreated || len(v.Missing) != 2 {
		t.Fatalf("scene test in Kafe: status %d, %+v", st, v)
	}
	var sceneChecks []characterCheckJSON
	for _, k := range v.Checks {
		if k.Check == "scene_test" {
			sceneChecks = append(sceneChecks, k)
		}
	}
	if len(sceneChecks) != 2 || sceneChecks[0].SceneID != f.sceneA || sceneChecks[0].SceneName != "Dapur" || sceneChecks[1].SceneID != f.sceneB {
		t.Fatalf("scene checks: %+v", sceneChecks)
	}

	if v, st = f.record(editor, "voice_version"); st != http.StatusCreated {
		t.Fatalf("voice_version: status %d", st)
	}
	last := v.Checks[len(v.Checks)-1]
	if last.VoiceVersionID != f.voiceVersionID || last.VoiceName != "Nadia ID" || last.VoiceVersion != 1 || last.Filename != "" {
		t.Fatalf("voice check: %+v", last)
	}
	if _, missing, st := editor.lockCharacter(f.brandID, c.ID); st != http.StatusConflict || len(missing) != 1 || missing[0] != gateMessages[4] {
		t.Fatalf("lock with only lip-sync missing: status %d, missing %v", st, missing)
	}

	// Re-recording replaces the earlier record instead of adding to it.
	if _, st := f.record(editor, "lip_sync"); st != http.StatusCreated {
		t.Fatalf("lip_sync: status %d", st)
	}
	v, st = f.record(editor, "lip_sync")
	if st != http.StatusCreated || len(v.Checks) != 6 || len(v.Missing) != 0 || v.Locked {
		t.Fatalf("lip_sync again: status %d, %d checks, %+v", st, len(v.Checks), v)
	}

	// The evidence is kept and playable through the API.
	for _, k := range v.Checks {
		if k.Filename == "" {
			continue
		}
		path := fmt.Sprintf("%s/checks/%d/evidence", versionPath(f.brandID, c.ID, 1), k.ID)
		if st := manager.characterBytes(path, ""); st != http.StatusOK || manager.header.Get("Content-Type") != k.ContentType {
			t.Fatalf("evidence of %s: status %d, headers %v", k.Check, st, manager.header)
		}
	}

	locked, _, st := manager.lockCharacter(f.brandID, c.ID)
	if st != http.StatusOK || !locked.Locked || locked.LockedAt == "" || locked.LockedBy != "manager@mitra.test" || len(locked.Missing) != 0 {
		t.Fatalf("lock with all five: status %d, %+v", st, locked)
	}
}

func TestALockedCharacterVersionNeverChanges(t *testing.T) {
	f := newGateFixture(t)
	for _, check := range []string{"skin_texture", "reference_angles", "voice_version", "lip_sync"} {
		f.record(f.editor, check)
	}
	f.scene(f.editor, f.sceneA)
	f.scene(f.editor, f.sceneB)
	locked, _, st := f.editor.lockCharacter(f.brandID, f.character.ID)
	if st != http.StatusOK {
		t.Fatalf("lock: status %d", st)
	}
	snapshot := func() string {
		list, _ := f.editor.characters(f.brandID)
		raw, _ := json.Marshal(list)
		return string(raw)
	}
	before := snapshot()

	if _, st := f.editor.addCharacterImage(f.brandID, f.character.ID, "angle", "late.png", pngFile(t, 300, 300, 7)); st != http.StatusConflict {
		t.Errorf("add an angle to a locked version: status %d, want 409", st)
	}
	if _, st := f.editor.addCharacterImage(f.brandID, f.character.ID, "master", "late.png", pngFile(t, 300, 300, 8)); st != http.StatusConflict {
		t.Errorf("replace the master of a locked version: status %d, want 409", st)
	}
	if _, st := f.record(f.editor, "skin_texture"); st != http.StatusConflict {
		t.Errorf("re-record a check on a locked version: status %d, want 409", st)
	}
	if _, st := f.scene(f.editor, f.sceneA); st != http.StatusConflict {
		t.Errorf("re-record a Scene test on a locked version: status %d, want 409", st)
	}
	if _, st := f.editor.setIdentity(f.brandID, f.character.ID, "man", "he_him", "Changed after the lock."); st != http.StatusConflict || !strings.Contains(f.editor.body, "version_locked") {
		t.Errorf("change the identity of a locked version: status %d, body %s", st, f.editor.body)
	}
	if _, missing, st := f.editor.lockCharacter(f.brandID, f.character.ID); st != http.StatusConflict || missing != nil || !strings.Contains(f.editor.body, "version_locked") {
		t.Errorf("lock again: status %d, body %s", st, f.editor.body)
	}
	if after := snapshot(); after != before {
		t.Errorf("a locked version changed:\n%s\n%s", before, after)
	}
	if !locked.Locked || f.e.count(`SELECT count(*) FROM character_images`) != 1 || f.e.count(`SELECT count(*) FROM character_checks`) != 6 {
		t.Errorf("rows changed behind a locked version")
	}
}

func TestGateCheckInputIsValidated(t *testing.T) {
	f := newGateFixture(t)
	other := f.e.otherBrand(f.admin, "Glow Skin")
	foreignScene := f.e.seedSceneID(other, "Studio", pngFile(t, 300, 300, 5))
	foreignVoiceVersion := f.e.seedVoiceVersionID(t, f.admin, other)

	cases := []struct {
		name string
		do   func() int
		want int
	}{
		{"a check that is not one of the five", func() int { _, st := f.record(f.editor, "hair_color"); return st }, http.StatusNotFound},
		{"a Scene test without a Scene", func() int {
			_, st := f.editor.recordCheck(f.brandID, f.character.ID, "scene_test", nil, "s.png", f.frame)
			return st
		}, http.StatusBadRequest},
		{"a Scene that does not exist", func() int { _, st := f.scene(f.editor, 999999); return st }, http.StatusNotFound},
		{"another Brand's Scene", func() int { _, st := f.scene(f.editor, foreignScene); return st }, http.StatusNotFound},
		{"a Voice Version that does not exist", func() int { _, st := f.editor.recordVoiceCheck(f.brandID, f.character.ID, 999999); return st }, http.StatusNotFound},
		{"another Brand's Voice Version", func() int {
			_, st := f.editor.recordVoiceCheck(f.brandID, f.character.ID, foreignVoiceVersion)
			return st
		}, http.StatusNotFound},
		{"evidence that is not an image or video", func() int {
			_, st := f.editor.recordCheck(f.brandID, f.character.ID, "skin_texture", nil, "e.png", []byte("not an image"))
			return st
		}, http.StatusBadRequest},
		{"audio as evidence", func() int {
			_, st := f.editor.recordCheck(f.brandID, f.character.ID, "lip_sync", nil, "e.wav", wavFile(2))
			return st
		}, http.StatusBadRequest},
		{"a file for the Voice Version check", func() int {
			_, st := f.editor.recordCheck(f.brandID, f.character.ID, "voice_version", nil, "e.png", f.frame)
			return st
		}, http.StatusBadRequest},
		{"a Client Viewer recording a check", func() int { _, st := f.record(f.viewer, "skin_texture"); return st }, http.StatusForbidden},
		{"a Client Viewer locking", func() int { _, _, st := f.viewer.lockCharacter(f.brandID, f.character.ID); return st }, http.StatusForbidden},
		{"a version that does not exist", func() int {
			var v characterVersionJSON
			return f.editor.do("POST", versionPath(f.brandID, f.character.ID, 2)+"/lock", nil, &v)
		}, http.StatusNotFound},
	}
	for _, c := range cases {
		if got := c.do(); got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM character_checks`); n != 0 {
		t.Errorf("refused checks left %d rows", n)
	}
}

// identityGaps are the Indonesian lines for a missing subject and missing pronouns, which come before the five checks.
var identityGaps = []gateGapJSON{{"subject", "Subjek belum diisi."}, {"pronouns", "Kata ganti belum dipilih."}}

func TestEditorSetsTheIdentityOfADraftCharacterVersion(t *testing.T) {
	f := newGateFixture(t)
	manager := f.e.joined(f.admin, f.brandID, "manager@mitra.test", "account_manager")
	approver := f.e.joined(f.admin, f.brandID, "approver@mitra.test", "brand_approver")
	description := "Late 20s, warm olive skin, shoulder-length dark brown hair, faint freckles across the nose."

	v, st := f.editor.setIdentity(f.brandID, f.character.ID, "  older man ", "he_him", description)
	if st != http.StatusOK || v.Subject != "older man" || v.Pronouns != "he_him" || v.PhysicalDescription == nil || *v.PhysicalDescription != description || v.Locked {
		t.Fatalf("set: status %d, %+v", st, v)
	}
	v, st = manager.setIdentity(f.brandID, f.character.ID, "person", "they_them", strings.Repeat("a", 4000))
	if st != http.StatusOK || v.Subject != "person" || v.Pronouns != "they_them" || len(*v.PhysicalDescription) != 4000 {
		t.Fatalf("change by an Account Manager: status %d, %+v", st, v)
	}
	v, _ = f.editor.setIdentity(f.brandID, f.character.ID, "woman", "she_her", description)
	if list, _ := f.editor.characters(f.brandID); list.Characters[0].Versions[0].Subject != "woman" || *list.Characters[0].Versions[0].PhysicalDescription != description {
		t.Fatalf("editor's list: %+v", list.Characters[0].Versions[0])
	}

	// Client roles see who the Character is, never the physical description.
	for name, b := range map[string]*browser{"Client Viewer": f.viewer, "Brand Approver": approver} {
		list, st := b.characters(f.brandID)
		got := list.Characters[0].Versions[0]
		if st != http.StatusOK || got.Subject != "woman" || got.Pronouns != "she_her" || got.PhysicalDescription != nil || strings.Contains(b.body, "freckles") {
			t.Errorf("%s's list: status %d, %+v", name, st, got)
		}
	}

	for _, c := range []struct {
		name                    string
		who                     *browser
		subject, pronouns, desc string
		want                    int
	}{
		{"pronouns outside the three sets", f.editor, "woman", "it_its", "", http.StatusBadRequest},
		{"a subject over 100 characters", f.editor, strings.Repeat("a", 101), "she_her", "", http.StatusBadRequest},
		{"a description over 4000 characters", f.editor, "woman", "she_her", strings.Repeat("é", 4001), http.StatusBadRequest},
		{"a Client Viewer", f.viewer, "man", "he_him", "", http.StatusForbidden},
		{"a Brand Approver", approver, "man", "he_him", "", http.StatusForbidden},
	} {
		if _, st := c.who.setIdentity(f.brandID, f.character.ID, c.subject, c.pronouns, c.desc); st != c.want {
			t.Errorf("%s: status %d, want %d", c.name, st, c.want)
		}
	}
	if list, _ := f.editor.characters(f.brandID); list.Characters[0].Versions[0].Subject != "woman" || *list.Characters[0].Versions[0].PhysicalDescription != description {
		t.Errorf("a refused change was kept: %+v", list.Characters[0].Versions[0])
	}
}

func TestTheCharacterShowsItsFilledStep01To05PromptsToAgencyStaffOnly(t *testing.T) {
	f := newGateFixture(t)
	approver := f.e.joined(f.admin, f.brandID, "approver@mitra.test", "brand_approver")
	if _, st := f.editor.setIdentity(f.brandID, f.character.ID, "man", "he_him", ""); st != http.StatusOK {
		t.Fatalf("identity: status %d", st)
	}

	list, st := f.editor.characters(f.brandID)
	got := list.Characters[0].Versions[0].Prompts
	ids := []string{}
	for _, p := range got {
		ids = append(ids, p.TemplateID)
	}
	want := []string{"step01.option4", "step01.option3", "step01.angle", "step01.angle", "step01.angle", "step01.cafe", "step01.beach",
		"step02.traits", "step03.recreate", "step03.place", "step03.street", "step04.voice", "step05.pilot", "step05.pilot"}
	if st != http.StatusOK || strings.Join(ids, " ") != strings.Join(want, " ") {
		t.Fatalf("editor's prompts: status %d, %v", st, ids)
	}
	option4 := got[0]
	if option4.Version != 1 || option4.Step != "01" || option4.Model != "gpt-image-2.6-sunburst" || option4.Settings == "" ||
		!strings.Contains(option4.Text, "of a man with human-like skin") || !strings.Contains(option4.Text, "taken in his room") {
		t.Errorf("option 4 is not filled for the Character: %+v", option4)
	}
	if !strings.HasSuffix(got[4].Text, "waist-up shot. Preserve the exact face, skin texture, hair and identity of image 1.") ||
		got[9].Text != "Add a model from image 1 to a [space] setting as in image 2" || !strings.HasPrefix(got[12].Text, "This is a test") || !strings.HasPrefix(got[13].Text, "Ini video uji") {
		t.Errorf("angles, Scene or lip-sync lines: %q / %q / %q / %q", got[4].Text, got[9].Text, got[12].Text, got[13].Text)
	}

	// Client roles never receive prompts or vendor settings.
	for name, b := range map[string]*browser{"Client Viewer": f.viewer, "Brand Approver": approver} {
		list, st := b.characters(f.brandID)
		if st != http.StatusOK || list.Characters[0].Versions[0].Prompts != nil || strings.Contains(b.body, "gpt-image") || strings.Contains(b.body, "templateId") {
			t.Errorf("%s's list: status %d, %+v", name, st, list.Characters[0].Versions[0].Prompts)
		}
	}

	// Without a subject and pronouns there is nothing to fill a prompt with.
	c, _ := f.editor.createCharacter(f.brandID, "Raka", "", "raka.png", pngFile(t, 512, 512, 4))
	if c.Versions[0].Prompts == nil || len(c.Versions[0].Prompts) != 0 {
		t.Errorf("a Character without identity got prompts: %+v", c.Versions[0].Prompts)
	}
}

func TestLockingNeedsSubjectAndPronouns(t *testing.T) {
	f := newGateFixture(t)
	for _, check := range []string{"skin_texture", "reference_angles", "voice_version", "lip_sync"} {
		f.record(f.editor, check)
	}
	f.scene(f.editor, f.sceneA)
	f.scene(f.editor, f.sceneB)

	v, st := f.editor.setIdentity(f.brandID, f.character.ID, " ", "", "")
	if st != http.StatusOK || fmt.Sprint(v.Missing) != fmt.Sprint(identityGaps) {
		t.Fatalf("clear: status %d, missing %v", st, v.Missing)
	}
	if _, missing, st := f.editor.lockCharacter(f.brandID, f.character.ID); st != http.StatusConflict || fmt.Sprint(missing) != fmt.Sprint(identityGaps) {
		t.Fatalf("lock without subject and pronouns: status %d, missing %v", st, missing)
	}
	f.editor.setIdentity(f.brandID, f.character.ID, "woman", "", "")
	if _, missing, st := f.editor.lockCharacter(f.brandID, f.character.ID); st != http.StatusConflict || fmt.Sprint(missing) != fmt.Sprint(identityGaps[1:]) {
		t.Fatalf("lock without pronouns: status %d, missing %v", st, missing)
	}
	f.editor.setIdentity(f.brandID, f.character.ID, "woman", "she_her", "")
	locked, _, st := f.editor.lockCharacter(f.brandID, f.character.ID)
	if st != http.StatusOK || !locked.Locked || locked.Subject != "woman" || locked.Pronouns != "she_her" {
		t.Fatalf("lock with both: status %d, %+v", st, locked)
	}
}

// otherBrand creates a second Client and Brand, which none of the test's people belong to.
func (e *env) otherBrand(admin *browser, name string) int64 {
	return admin.createBrand(admin.createClient("Client of "+name).ID, name).ID
}

func (e *env) seedSceneID(brandID int64, name string, data []byte) int64 {
	e.seedScene(brandID, name, data)
	return e.sceneID(brandID)
}

// seedVoiceVersionID gives the Brand a Voice with one saved version, made by the Agency Admin as its Editor.
func (e *env) seedVoiceVersionID(t *testing.T, admin *browser, brandID int64) int64 {
	t.Helper()
	admin.grant(brandID, adminEmail, "editor")
	voice, _ := admin.createVoice(brandID, "Voice")
	v, st := admin.lockVoiceVersion(brandID, voice.ID, "id-ID", "v.wav", wavFile(7))
	if st != http.StatusCreated {
		t.Fatalf("seed voice version: status %d", st)
	}
	return v.ID
}
