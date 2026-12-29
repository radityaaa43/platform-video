package api_test

import (
	"bytes"
	"fmt"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type sceneVersionJSON struct {
	Version     int32  `json:"version"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	Width       int32  `json:"width"`
	Height      int32  `json:"height"`
	UsageCount  int32  `json:"usageCount"`
	CreatedBy   string `json:"createdBy"`
	CreatedAt   string `json:"createdAt"`
}

type sceneJSON struct {
	ID        int64              `json:"id"`
	Name      string             `json:"name"`
	CreatedAt string             `json:"createdAt"`
	Versions  []sceneVersionJSON `json:"versions"`
}

type sceneListJSON struct {
	CanManage bool        `json:"canManage"`
	Scenes    []sceneJSON `json:"scenes"`
}

func scenesPath(brandID int64) string { return fmt.Sprintf("/api/v1/brands/%d/scenes", brandID) }

func sceneVersionsPath(brandID, sceneID int64) string {
	return fmt.Sprintf("%s/%d/versions", scenesPath(brandID), sceneID)
}

// uploadForm sends the text fields, then the file as the multipart field "file", and decodes a 201 into out.
func (b *browser) uploadForm(path string, fields map[string]string, filename string, content []byte, out any) int {
	b.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if filename != "" || content != nil { // neither: a form without a file part
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filename}))
		h.Set("Content-Type", "application/octet-stream")
		part, _ := mw.CreatePart(h)
		part.Write(content)
	}
	mw.Close()
	return b.send("POST", path, mw.FormDataContentType(), &body, nil, out)
}

func (b *browser) createScene(brandID int64, name, filename string, content []byte) (sceneJSON, int) {
	b.e.t.Helper()
	var s sceneJSON
	st := b.uploadForm(scenesPath(brandID), map[string]string{"name": name}, filename, content, &s)
	return s, st
}

func (b *browser) replaceScene(brandID, sceneID int64, filename string, content []byte) (sceneVersionJSON, int) {
	b.e.t.Helper()
	var v sceneVersionJSON
	st := b.upload(sceneVersionsPath(brandID, sceneID), filename, content, &v)
	return v, st
}

func (b *browser) scenes(brandID int64) (sceneListJSON, int) {
	b.e.t.Helper()
	var l sceneListJSON
	st := b.send("GET", scenesPath(brandID), "", nil, nil, &l)
	return l, st
}

func (b *browser) scenePreview(brandID, sceneID int64, version int32) int {
	b.e.t.Helper()
	return b.send("GET", fmt.Sprintf("%s/%d", sceneVersionsPath(brandID, sceneID), version)+"/preview", "", nil, nil, nil)
}

func TestEditorCreatesASceneAndAssignedUsersBrowseIt(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	data := pngFile(t, 640, 360, 3)

	scene, st := editor.createScene(brandID, "  Dapur pagi ", "kitchen.png", data)
	if st != http.StatusCreated || scene.ID == 0 || scene.Name != "Dapur pagi" || scene.CreatedAt == "" || len(scene.Versions) != 1 {
		t.Fatalf("create: status %d, %+v", st, scene)
	}
	v := scene.Versions[0]
	if v.Version != 1 || v.Filename != "kitchen.png" || v.ContentType != "image/png" || v.Size != int64(len(data)) || v.SHA256 != sha(data) ||
		v.Width != 640 || v.Height != 360 || v.UsageCount != 0 || v.CreatedBy != "editor@mitra.test" || v.CreatedAt == "" {
		t.Fatalf("version 1: %+v", v)
	}
	// The image is stored privately, content-addressed within the Brand, and nothing waits in quarantine.
	if got, want := strings.Join(e.storedFiles(), ","), fmt.Sprintf("brands/%d/scenes/%s", brandID, sha(data)); got != want {
		t.Fatalf("stored objects %q, want %q", got, want)
	}

	for who, b := range map[string]*browser{"Editor": editor, "Account Manager": manager, "Client Viewer": viewer} {
		list, st := b.scenes(brandID)
		want := fmt.Sprint(scene)
		if b == viewer {
			want = strings.Replace(want, v.CreatedBy, "", 1) // a Client role gets no staff email
		}
		if st != http.StatusOK || list.CanManage != (b != viewer) || len(list.Scenes) != 1 || fmt.Sprint(list.Scenes[0]) != want {
			t.Fatalf("%s lists: status %d, %+v", who, st, list)
		}
		if st := b.scenePreview(brandID, scene.ID, 1); st != http.StatusOK || !bytes.Equal(b.raw, data) || b.header.Get("Content-Type") != "image/png" {
			t.Fatalf("%s previews: status %d, %d bytes, headers %v", who, st, len(b.raw), b.header)
		}
	}
	if _, st := manager.createScene(brandID, "Kafe", "cafe.jpg", jpegFile(t, 400, 300, 4)); st != http.StatusCreated {
		t.Fatalf("an Account Manager creates a Scene: status %d", st)
	}
	if st := viewer.scenePreview(brandID, scene.ID, 2); st != http.StatusNotFound {
		t.Fatalf("a version that does not exist: status %d, want 404", st)
	}
}

func TestReplacingASceneImageCreatesANewImmutableVersion(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, editor, viewer := e.catalogWithEditor()
	first, second := pngFile(t, 640, 360, 1), jpegFile(t, 800, 450, 2)
	scene, _ := editor.createScene(brandID, "Podcast", "set-a.png", first)

	v, st := editor.replaceScene(brandID, scene.ID, "set-b.jpg", second)
	if st != http.StatusCreated || v.Version != 2 || v.ContentType != "image/jpeg" || v.Width != 800 || v.SHA256 != sha(second) || v.UsageCount != 0 {
		t.Fatalf("replace: status %d, %+v", st, v)
	}
	// The same bytes again are still a new version: a replacement never overwrites or deduplicates.
	if v, st := editor.replaceScene(brandID, scene.ID, "set-a-again.png", first); st != http.StatusCreated || v.Version != 3 {
		t.Fatalf("repeat: status %d, %+v", st, v)
	}

	list, _ := viewer.scenes(brandID)
	if len(list.Scenes) != 1 {
		t.Fatalf("%d Scenes, want 1", len(list.Scenes))
	}
	var got []string
	for _, v := range list.Scenes[0].Versions {
		got = append(got, fmt.Sprintf("%d:%s:%s:%d", v.Version, v.Filename, v.SHA256[:8], v.UsageCount))
	}
	want := []string{"3:set-a-again.png:" + sha(first)[:8] + ":0", "2:set-b.jpg:" + sha(second)[:8] + ":0", "1:set-a.png:" + sha(first)[:8] + ":0"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("versions %v, want %v (newest first)", got, want)
	}
	// Earlier versions stay readable and unchanged.
	for v, data := range map[int32][]byte{1: first, 2: second, 3: first} {
		if st := viewer.scenePreview(brandID, scene.ID, v); st != http.StatusOK || !bytes.Equal(viewer.raw, data) {
			t.Fatalf("version %d no longer previews its own bytes: status %d", v, st)
		}
	}
}

func TestConcurrentSceneReplacementsGetDistinctVersions(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, editor, _ := e.catalogWithEditor()
	second := e.browser() // the same Editor on a second device
	if st := second.signIn("editor@mitra.test", adminPassword); st != http.StatusOK {
		t.Fatalf("second sign in: status %d", st)
	}
	scene, _ := editor.createScene(brandID, "Dapur", "a.png", pngFile(t, 300, 300, 1))
	var wg sync.WaitGroup
	statuses, versions := make([]int, 2), make([]int32, 2)
	for i, b := range []*browser{editor, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, st := b.replaceScene(brandID, scene.ID, "x.png", pngFile(t, 300, 300, i+2))
			statuses[i], versions[i] = st, v.Version
		}()
	}
	wg.Wait()
	if statuses[0] != http.StatusCreated || statuses[1] != http.StatusCreated || versions[0] == versions[1] {
		t.Fatalf("concurrent replacements: statuses %v, versions %v", statuses, versions)
	}
}

func TestRejectedSceneImagesAnswer400AndLeaveNothingBehind(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, editor, _ := e.catalogWithEditor()
	scene, _ := editor.createScene(brandID, "Dapur", "ok.png", pngFile(t, 300, 300, 1))
	before := e.storedFiles()

	for _, c := range []struct {
		why, filename string
		content       []byte
		code          string
	}{
		{"text named .png", "notes.png", []byte("this is not a picture"), "unsupported_type"},
		{"a video is not a Scene image", "set.mp4", goodVideo(t), "unsupported_type"},
		{"an image smaller than 256 px", "tiny.png", pngFile(t, 100, 100, 1), "invalid_image"},
		{"a PNG signature without an image", "broken.png", append([]byte("\x89PNG\r\n\x1a\n"), "garbage"...), "invalid_image"},
	} {
		if _, st := editor.createScene(brandID, "Baru", c.filename, c.content); st != http.StatusBadRequest || !strings.Contains(editor.body, `"`+c.code+`"`) {
			t.Errorf("create with %s: status %d, body %s, want 400 %s", c.why, st, editor.body, c.code)
		}
		if _, st := editor.replaceScene(brandID, scene.ID, c.filename, c.content); st != http.StatusBadRequest || !strings.Contains(editor.body, `"`+c.code+`"`) {
			t.Errorf("replace with %s: status %d, body %s, want 400 %s", c.why, st, editor.body, c.code)
		}
	}
	good := pngFile(t, 300, 300, 5)
	for _, c := range []struct {
		why    string
		fields map[string]string
		status int
		code   string
	}{
		{"no name", nil, http.StatusBadRequest, "invalid_input"},
		{"a blank name", map[string]string{"name": "   "}, http.StatusBadRequest, "invalid_input"},
		{"a name over 100 characters", map[string]string{"name": strings.Repeat("a", 101)}, http.StatusBadRequest, "invalid_input"},
		{"a name already used, in other case", map[string]string{"name": " DAPUR "}, http.StatusConflict, "name_taken"},
	} {
		if st := editor.uploadForm(scenesPath(brandID), c.fields, "x.png", good, nil); st != c.status || !strings.Contains(editor.body, `"`+c.code+`"`) {
			t.Errorf("create with %s: status %d, body %s, want %d %s", c.why, st, editor.body, c.status, c.code)
		}
	}
	if st := editor.send("POST", scenesPath(brandID), "application/json", strings.NewReader("{}"), nil, nil); st != http.StatusBadRequest {
		t.Errorf("a request without a file: status %d, want 400", st)
	}

	// Only the duplicate name's object is allowed to remain: it was promoted before the name was found taken.
	for _, f := range e.storedFiles() {
		if strings.HasPrefix(f, "quarantine/") {
			t.Errorf("quarantine still holds %s", f)
		}
	}
	if len(e.storedFiles()) > len(before)+1 {
		t.Errorf("rejected uploads left objects behind: %v", e.storedFiles())
	}
	if n, v := e.count(`SELECT count(*) FROM scenes`), e.count(`SELECT count(*) FROM scene_versions`); n != 1 || v != 1 {
		t.Errorf("rejected uploads left %d Scenes and %d versions, want 1 and 1", n, v)
	}
	// A rejection does not spend a version number.
	if v, st := editor.replaceScene(brandID, scene.ID, "ok2.png", good); st != http.StatusCreated || v.Version != 2 {
		t.Fatalf("replace after rejections: status %d, %+v", st, v)
	}
}

func TestSceneAccessByRoleAndBrand(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	clientA, clientB := admin.createClient("Kopi Lereng"), admin.createClient("Glow Lab")
	brandIDs := map[string]int64{
		"A1": admin.createBrand(clientA.ID, "Kopi Pagi").ID,
		"A2": admin.createBrand(clientA.ID, "Kopi Senja").ID,
		"B1": admin.createBrand(clientB.ID, "Glow Skin").ID,
	}
	sceneIDs := map[string]int64{}
	for name, id := range brandIDs {
		e.seedScene(id, "Dapur", pngFile(t, 300, 300, 1))
		sceneIDs[name] = e.sceneID(id)
	}

	// access: "rw" reads and creates, "r" only reads, "-" holds no assignment on the Brand.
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
	created := 0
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
			access, id, scene := p.access[j], brandIDs[brand], sceneIDs[brand]
			readWant, writeWant := http.StatusNotFound, http.StatusNotFound
			switch access {
			case "r":
				readWant, writeWant = http.StatusOK, http.StatusForbidden
			case "rw":
				readWant, writeWant = http.StatusOK, http.StatusCreated
				created += 2 // one new Scene and one new version
			}
			check := func(what string, got, want int) {
				t.Helper()
				if got != want {
					t.Errorf("%s on %s, %s: status %d, want %d", p.name, brand, what, got, want)
				}
			}
			_, st := who.scenes(id)
			check("list Scenes", st, readWant)
			check("preview", who.scenePreview(id, scene, 1), readWant)
			_, st = who.createScene(id, fmt.Sprintf("Baru %d", i), "new.png", pngFile(t, 300, 300, 2+i))
			check("create a Scene", st, writeWant)
			_, st = who.replaceScene(id, scene, "new.png", pngFile(t, 300, 300, 2+i))
			check("add a version", st, writeWant)

			// Another Brand's Scene, asked for through this Brand, is as missing as an unknown one.
			if access == "-" {
				continue
			}
			for other, otherScene := range sceneIDs {
				if other == brand {
					continue
				}
				check("preview "+other+"'s Scene", who.scenePreview(id, otherScene, 1), http.StatusNotFound)
				_, st = who.replaceScene(id, otherScene, "smuggled.png", pngFile(t, 300, 300, 9))
				check("add a version to "+other+"'s Scene", st, map[string]int{"r": http.StatusForbidden, "rw": http.StatusNotFound}[access])
			}
		}
	}
	// Three seeded Scenes, plus a Scene and a version for each "rw" cell; refused uploads stored nothing.
	if n, v := e.count(`SELECT count(*) FROM scenes`), e.count(`SELECT count(*) FROM scene_versions`); n != 3+created/2 || v != 3+created {
		t.Fatalf("%d Scenes and %d versions, want %d and %d", n, v, 3+created/2, 3+created)
	}
	for _, f := range e.storedFiles() {
		if strings.HasPrefix(f, "quarantine/") {
			t.Errorf("quarantine still holds %s", f)
		}
	}
}

func TestAnotherBrandsSceneIsIndistinguishableFromAMissingOne(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, editor, _ := e.catalogWithEditor()
	other := admin.createBrand(admin.createClient("Glow Lab").ID, "Glow Skin")
	e.seedScene(other.ID, "Dapur", pngFile(t, 300, 300, 1))
	otherScene := e.sceneID(other.ID)

	type reply struct {
		status int
		body   string
	}
	ask := func(path string) reply {
		st := editor.send("GET", path, "", nil, nil, nil)
		return reply{st, editor.body}
	}
	foreign := ask(fmt.Sprintf("%s/%d/versions/1/preview", scenesPath(other.ID), otherScene))
	throughOwn := ask(fmt.Sprintf("%s/%d/versions/1/preview", scenesPath(brandID), otherScene))
	missing := ask(fmt.Sprintf("%s/999999/versions/1/preview", scenesPath(999999)))
	if foreign.status != http.StatusNotFound || foreign != missing || throughOwn != missing {
		t.Errorf("another Brand's Scene %+v, through own Brand %+v, but a missing one answers %+v", foreign, throughOwn, missing)
	}
	if r := ask(scenesPath(brandID) + "/abc/versions/1/preview"); r.status != http.StatusNotFound {
		t.Errorf("a non-numeric Scene: status %d, want 404", r.status)
	}
	if r := ask(fmt.Sprintf("%s/%d/versions/abc/preview", scenesPath(other.ID), otherScene)); r.status != http.StatusNotFound {
		t.Errorf("a non-numeric version: status %d, want 404", r.status)
	}
}

func TestRevocationRefusesTheNextSceneRequest(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, editor, viewer := e.catalogWithEditor()
	scene, _ := editor.createScene(brandID, "Dapur", "a.png", pngFile(t, 300, 300, 1))
	reads := func() [2]int {
		_, list := viewer.scenes(brandID)
		return [2]int{list, viewer.scenePreview(brandID, scene.ID, 1)}
	}
	if got := reads(); got != [2]int{200, 200} {
		t.Fatalf("assigned viewer %v", got)
	}
	if _, err := e.pool.Exec(t.Context(), `DELETE FROM brand_assignments WHERE brand_id = $1 AND role = 'client_viewer'`, brandID); err != nil {
		t.Fatal(err)
	}
	if got := reads(); got != [2]int{404, 404} {
		t.Fatalf("revoked viewer %v, want 404 for each", got)
	}
}

func TestSceneEndpointsRequireSignIn(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, _, _ := e.catalogWithEditor()
	e.seedScene(brandID, "Dapur", pngFile(t, 300, 300, 1))
	scene := e.sceneID(brandID)
	signedOut := e.browser()
	for _, call := range []struct{ method, path string }{
		{"GET", scenesPath(brandID)},
		{"POST", scenesPath(brandID)},
		{"POST", sceneVersionsPath(brandID, scene)},
		{"GET", sceneVersionsPath(brandID, scene) + "/1/preview"},
	} {
		if st := signedOut.send(call.method, call.path, "", nil, nil, nil); st != http.StatusUnauthorized {
			t.Errorf("signed out %s %s: status %d, want 401", call.method, call.path, st)
		}
	}
}

func TestSceneCreationAndNewVersionsAreAudited(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, editor, viewer := e.catalogWithEditor()
	scene, _ := editor.createScene(brandID, "Dapur", "a.png", pngFile(t, 300, 300, 1))
	editor.createScene(brandID, "Rejected", "a.png", []byte("not a picture"))
	editor.replaceScene(brandID, scene.ID, "b.png", pngFile(t, 300, 300, 2))
	editor.replaceScene(brandID, scene.ID, "c.png", []byte("not a picture"))
	viewer.replaceScene(brandID, scene.ID, "d.png", pngFile(t, 300, 300, 3)) // forbidden
	viewer.scenePreview(brandID, scene.ID, 1)                                // reading is not audited

	rows, err := e.pool.Query(t.Context(), `
		SELECT e.action, e.brand_id, e.subject_type, u.email, e.metadata::text
		FROM audit_events e JOIN users u ON u.id = e.actor_user_id
		WHERE e.action LIKE 'scene.%' ORDER BY e.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action, subject, who, meta string
		var brand int64
		if err := rows.Scan(&action, &brand, &subject, &who, &meta); err != nil {
			t.Fatal(err)
		}
		if brand != brandID {
			t.Errorf("%s: brand %d, want %d", action, brand, brandID)
		}
		for _, secret := range []string{"password", "token", "session", "csrf"} {
			if strings.Contains(strings.ToLower(meta), secret) {
				t.Errorf("%s metadata %s mentions %q", action, meta, secret)
			}
		}
		got = append(got, action+" "+subject+" by "+who)
	}
	want := "scene.created scene by editor@mitra.test|scene.version_created scene_version by editor@mitra.test"
	if strings.Join(got, "|") != want {
		t.Fatalf("audit events %q, want %q", strings.Join(got, "|"), want)
	}
}

// seedScene inserts a Scene with version 1 straight into the database and Storage, as a fixture.
func (e *env) seedScene(brandID int64, name string, data []byte) {
	e.t.Helper()
	key := e.seedObject(fmt.Sprintf("brands/%d/scenes/%s", brandID, sha(data)), data)
	if _, err := e.pool.Exec(e.t.Context(), `
		WITH s AS (INSERT INTO scenes (brand_id, name) VALUES ($1, $2) RETURNING id)
		INSERT INTO scene_versions (brand_id, scene_id, version, object_key, original_filename, content_type, size_bytes, sha256, width, height, created_by)
		SELECT $1, id, 1, $3, 'seed.png', 'image/png', $4, $5, 300, 300, (SELECT id FROM users LIMIT 1) FROM s`,
		brandID, name, key, len(data), sha(data)); err != nil {
		e.t.Fatal(err)
	}
}

// seedObject writes data into the filesystem Storage under key and returns the key.
func (e *env) seedObject(key string, data []byte) string {
	e.t.Helper()
	path := filepath.Join(e.files, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o640); err != nil {
		e.t.Fatal(err)
	}
	return key
}

// sceneID is the id of the Brand's only Scene.
func (e *env) sceneID(brandID int64) int64 {
	e.t.Helper()
	var id int64
	if err := e.pool.QueryRow(e.t.Context(), `SELECT id FROM scenes WHERE brand_id = $1`, brandID).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}
