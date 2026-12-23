package api_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type referenceJSON struct {
	Version     int32  `json:"version"`
	Kind        string `json:"kind"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	Width       int32  `json:"width"`
	Height      int32  `json:"height"`
	DurationMs  *int32 `json:"durationMs"`
	ImportedBy  string `json:"importedBy"`
	ImportedAt  string `json:"importedAt"`
}

type referenceListJSON struct {
	CanManage  bool            `json:"canManage"`
	References []referenceJSON `json:"references"`
}

// Fixtures. Images come from the standard library; video comes from FFmpeg, which CI installs.

// pic is a w x h picture whose bytes depend on seed, so two seeds give two different files.
func pic(w, h, seed int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x + seed), G: uint8(y * seed), B: uint8(seed * 40), A: 255})
		}
	}
	return img
}

func encode(t *testing.T, enc func(io.Writer) error) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := enc(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngFile(t *testing.T, w, h, seed int) []byte {
	return encode(t, func(wr io.Writer) error { return png.Encode(wr, pic(w, h, seed)) })
}

func jpegFile(t *testing.T, w, h, seed int) []byte {
	return encode(t, func(wr io.Writer) error { return jpeg.Encode(wr, pic(w, h, seed), nil) })
}

var (
	videoMu    sync.Mutex
	videoCache = map[string][]byte{}
)

// video renders an MP4 with FFmpeg once per test run. args are the encoder options after the lavfi source.
func video(t *testing.T, name, source string, args ...string) []byte {
	t.Helper()
	videoMu.Lock()
	defer videoMu.Unlock()
	if b, ok := videoCache[name]; ok {
		return b
	}
	out := filepath.Join(t.TempDir(), name+".mp4")
	cmd := exec.Command("ffmpeg", append([]string{"-v", "error", "-y", "-f", "lavfi", "-i", source}, append(args, out)...)...)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg (needed to build video fixtures; CI installs it): %v\n%s", err, msg)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	videoCache[name] = b
	return b
}

// goodVideo is a 2 second 320x256 H.264 MP4.
func goodVideo(t *testing.T) []byte {
	return video(t, "good", "testsrc=size=320x256:rate=10:duration=2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart")
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// upload sends file as the multipart field "file" and decodes a 201 into out.
func (b *browser) upload(path, filename string, content []byte, out any) int {
	b.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filename}))
	h.Set("Content-Type", "application/octet-stream")
	part, _ := mw.CreatePart(h)
	part.Write(content)
	mw.Close()
	return b.send("POST", path, mw.FormDataContentType(), &body, nil, out)
}

// send is do for requests that are not JSON: it also keeps the raw response body and header.
func (b *browser) send(method, path, contentType string, body io.Reader, headers map[string]string, out any) int {
	b.e.t.Helper()
	req, _ := http.NewRequest(method, b.e.srv.URL+path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Origin", b.e.srv.URL)
	if b.csrf != "" {
		req.Header.Set("X-CSRF-Token", b.csrf)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := b.c.Do(req)
	if err != nil {
		b.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b.header = res.Header
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		b.e.t.Fatal(err)
	}
	b.raw = raw
	b.body = string(raw)
	b.e.checkContract(req, res, raw)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			b.e.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return res.StatusCode
}

func refsPath(brandID, skuID int64) string {
	return fmt.Sprintf("/api/v1/brands/%d/skus/%d/references", brandID, skuID)
}

func (b *browser) importRef(brandID, skuID int64, filename string, content []byte) (referenceJSON, int) {
	b.e.t.Helper()
	var r referenceJSON
	st := b.upload(refsPath(brandID, skuID), filename, content, &r)
	return r, st
}

func (b *browser) references(brandID, skuID int64) (referenceListJSON, int) {
	b.e.t.Helper()
	var l referenceListJSON
	st := b.send("GET", refsPath(brandID, skuID), "", nil, nil, &l)
	return l, st
}

// content fetches a preview ("preview") or download ("download"), optionally a byte range such as "bytes=0-9".
func (b *browser) content(brandID, skuID int64, version int32, how, byteRange string) int {
	b.e.t.Helper()
	hdr := map[string]string{}
	if byteRange != "" {
		hdr["Range"] = byteRange
	}
	return b.send("GET", fmt.Sprintf("%s/%d/%s", refsPath(brandID, skuID), version, how), "", nil, hdr, nil)
}

// storedFiles lists the objects in the filesystem Storage, relative to its directory.
func (e *env) storedFiles() []string {
	e.t.Helper()
	var files []string
	err := filepath.WalkDir(e.files, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(e.files, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return files
}

// catalogWithEditor is a Brand with one SKU, an Editor and a Client Viewer.
func (e *env) catalogWithEditor() (brandID, skuID int64, admin, editor, viewer *browser) {
	e.t.Helper()
	admin = e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	_, skuID = e.seedCatalog(brand.ID)
	editor = e.joined(admin, brand.ID, "editor@mitra.test", "editor")
	viewer = e.joined(admin, brand.ID, "viewer@kopi.test", "client_viewer")
	return brand.ID, skuID, admin, editor, viewer
}

func TestEditorImportsAnImageAndAssignedUsersPreviewAndDownloadIt(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, _, editor, viewer := e.catalogWithEditor()
	data := pngFile(t, 320, 256, 3)

	ref, st := editor.importRef(brandID, skuID, "rose-02 front.png", data)
	if st != http.StatusCreated || ref.Version != 1 || ref.Kind != "image" || ref.ContentType != "image/png" || ref.Filename != "rose-02 front.png" ||
		ref.Size != int64(len(data)) || ref.SHA256 != sha(data) || ref.Width != 320 || ref.Height != 256 || ref.DurationMs != nil ||
		ref.ImportedBy != "editor@mitra.test" || ref.ImportedAt == "" {
		t.Fatalf("import: status %d, %+v", st, ref)
	}
	// The final object key is content-addressed within the Brand, and nothing is left in quarantine.
	if got, want := strings.Join(e.storedFiles(), ","), fmt.Sprintf("brands/%d/references/%s", brandID, sha(data)); got != want {
		t.Fatalf("stored objects %q, want %q", got, want)
	}

	for who, b := range map[string]*browser{"Editor": editor, "Client Viewer": viewer} {
		list, st := b.references(brandID, skuID)
		want := ref
		if b == viewer {
			want.ImportedBy = "" // Client roles do not see staff emails
		}
		if st != http.StatusOK || list.CanManage != (b == editor) || len(list.References) != 1 || list.References[0] != want {
			t.Fatalf("%s lists: status %d, %+v", who, st, list)
		}
		if st := b.content(brandID, skuID, 1, "preview", ""); st != http.StatusOK || !bytes.Equal(b.raw, data) ||
			b.header.Get("Content-Type") != "image/png" || strings.Contains(b.header.Get("Content-Disposition"), "attachment") ||
			b.header.Get("Accept-Ranges") != "bytes" {
			t.Fatalf("%s previews: status %d, %d bytes, headers %v", who, st, len(b.raw), b.header)
		}
		if st := b.content(brandID, skuID, 1, "download", ""); st != http.StatusOK || !bytes.Equal(b.raw, data) || b.header.Get("Content-Type") != "image/png" {
			t.Fatalf("%s downloads: status %d, %d bytes", who, st, len(b.raw))
		}
		_, params, err := mime.ParseMediaType(b.header.Get("Content-Disposition"))
		if err != nil || !strings.HasPrefix(b.header.Get("Content-Disposition"), "attachment") || params["filename"] != "rose-02 front.png" {
			t.Fatalf("%s download disposition %q (%v)", who, b.header.Get("Content-Disposition"), err)
		}
	}
	if st := viewer.content(brandID, skuID, 2, "preview", ""); st != http.StatusNotFound {
		t.Fatalf("a version that does not exist: status %d, want 404", st)
	}
}

func TestEachImportIsANewImmutableVersion(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, _, editor, _ := e.catalogWithEditor()
	first, second := pngFile(t, 300, 300, 1), jpegFile(t, 400, 300, 2)

	if r, st := editor.importRef(brandID, skuID, "a.png", first); st != http.StatusCreated || r.Version != 1 {
		t.Fatalf("first import: status %d, %+v", st, r)
	}
	if r, st := editor.importRef(brandID, skuID, "b.jpg", second); st != http.StatusCreated || r.Version != 2 || r.ContentType != "image/jpeg" || r.Width != 400 {
		t.Fatalf("second import: status %d, %+v", st, r)
	}
	// The same bytes again are still a new version: an import never overwrites or deduplicates.
	if r, st := editor.importRef(brandID, skuID, "a-again.png", first); st != http.StatusCreated || r.Version != 3 {
		t.Fatalf("repeated import: status %d, %+v", st, r)
	}

	list, _ := editor.references(brandID, skuID)
	var versions []string
	for _, r := range list.References {
		versions = append(versions, fmt.Sprintf("%d:%s:%s", r.Version, r.Filename, r.SHA256[:8]))
	}
	want := []string{"3:a-again.png:" + sha(first)[:8], "2:b.jpg:" + sha(second)[:8], "1:a.png:" + sha(first)[:8]}
	if strings.Join(versions, " ") != strings.Join(want, " ") {
		t.Fatalf("versions %v, want %v (newest first)", versions, want)
	}
	for v, data := range map[int32][]byte{1: first, 2: second, 3: first} {
		if st := editor.content(brandID, skuID, v, "download", ""); st != http.StatusOK || !bytes.Equal(editor.raw, data) {
			t.Fatalf("version %d no longer downloads its own bytes: status %d", v, st)
		}
	}
}

func TestConcurrentImportsGetDistinctVersions(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, _, editor, _ := e.catalogWithEditor()
	second := e.browser() // the same Editor on a second device
	if st := second.signIn("editor@mitra.test", adminPassword); st != http.StatusOK {
		t.Fatalf("second sign in: status %d", st)
	}
	var wg sync.WaitGroup
	statuses := make([]int, 2)
	versions := make([]int32, 2)
	for i, b := range []*browser{editor, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, st := b.importRef(brandID, skuID, "x.png", pngFile(t, 300, 300, i+1))
			statuses[i], versions[i] = st, r.Version
		}()
	}
	wg.Wait()
	if statuses[0] != http.StatusCreated || statuses[1] != http.StatusCreated || versions[0] == versions[1] {
		t.Fatalf("concurrent imports: statuses %v, versions %v", statuses, versions)
	}
}

func TestRangeRequestsSeekWithinAPreviewAndADownload(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, _, editor, viewer := e.catalogWithEditor()
	data := goodVideo(t)
	ref, st := editor.importRef(brandID, skuID, "rose-02.mp4", data)
	if st != http.StatusCreated || ref.Kind != "video" || ref.ContentType != "video/mp4" || ref.Width != 320 || ref.Height != 256 ||
		ref.DurationMs == nil || *ref.DurationMs < 1900 || *ref.DurationMs > 2100 || ref.SHA256 != sha(data) {
		t.Fatalf("import video: status %d, %+v", st, ref)
	}

	size := len(data)
	for _, how := range []string{"preview", "download"} {
		for _, c := range []struct {
			header string
			from   int
			to     int // inclusive
		}{
			{"bytes=100-199", 100, 199},
			{"bytes=" + fmt.Sprint(size-50) + "-", size - 50, size - 1},
			{"bytes=-30", size - 30, size - 1},
			{"bytes=0-0", 0, 0},
		} {
			if st := viewer.content(brandID, skuID, 1, how, c.header); st != http.StatusPartialContent ||
				!bytes.Equal(viewer.raw, data[c.from:c.to+1]) ||
				viewer.header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", c.from, c.to, size) {
				t.Errorf("%s %s: status %d, Content-Range %q, %d bytes", how, c.header, st, viewer.header.Get("Content-Range"), len(viewer.raw))
			}
		}
		if st := viewer.content(brandID, skuID, 1, how, fmt.Sprintf("bytes=%d-", size+10)); st != http.StatusRequestedRangeNotSatisfiable {
			t.Errorf("%s past the end: status %d, want 416", how, st)
		}
	}
}

func TestRejectedImportsAnswer400WithAReasonAndLeaveNothingBehind(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, _, editor, _ := e.catalogWithEditor()
	longVideo := video(t, "long", "color=c=blue:size=256x256:rate=1:duration=61", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p")
	oldCodec := video(t, "mpeg4", "testsrc=size=320x256:rate=10:duration=1", "-c:v", "mpeg4")
	gifFile := encode(t, func(w io.Writer) error { return gif.Encode(w, pic(300, 300, 1), nil) })
	oversized := append(pngFile(t, 300, 300, 1), make([]byte, 50<<20)...)

	for _, c := range []struct {
		why, filename string
		content       []byte
		code          string
	}{
		{"larger than the size limit", "huge.png", oversized, "file_too_large"},
		{"text named .png", "notes.png", []byte("this is not a picture"), "unsupported_type"},
		{"a PNG named .mp4 is judged by its content, and an unsupported type is refused", "disguised.mp4", gifFile, "unsupported_type"},
		{"an empty file", "empty.png", nil, "unsupported_type"},
		{"an image smaller than 256 px", "tiny.png", pngFile(t, 100, 100, 1), "invalid_image"},
		{"a PNG signature without an image", "broken.png", append([]byte("\x89PNG\r\n\x1a\n"), "garbage"...), "invalid_image"},
		{"a video with an unsupported codec", "old.mp4", oldCodec, "invalid_video"},
		{"a video longer than 60 s", "long.mp4", longVideo, "invalid_video"},
		{"a truncated video", "cut.mp4", goodVideo(t)[:64], "invalid_video"},
	} {
		_, st := editor.importRef(brandID, skuID, c.filename, c.content)
		if st != http.StatusBadRequest || !strings.Contains(editor.body, `"`+c.code+`"`) {
			t.Errorf("%s: status %d, body %s, want 400 %s", c.why, st, editor.body, c.code)
		}
	}
	// No file at all.
	if st := editor.send("POST", refsPath(brandID, skuID), "application/json", strings.NewReader("{}"), nil, nil); st != http.StatusBadRequest {
		t.Errorf("a request without a file: status %d, want 400", st)
	}

	if files := e.storedFiles(); len(files) != 0 {
		t.Errorf("rejected uploads left objects behind: %v", files)
	}
	if n := e.count(`SELECT count(*) FROM reference_files`); n != 0 {
		t.Errorf("rejected uploads created %d versions", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action LIKE 'reference.%'`); n != 0 {
		t.Errorf("rejected uploads were audited as imports: %d events", n)
	}
	// A rejection does not spend a version number.
	if r, st := editor.importRef(brandID, skuID, "ok.png", pngFile(t, 300, 300, 1)); st != http.StatusCreated || r.Version != 1 {
		t.Fatalf("import after rejections: status %d, %+v", st, r)
	}
}

func TestReferenceAccessByRoleAndBrand(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	clientA, clientB := admin.createClient("Kopi Lereng"), admin.createClient("Glow Lab")
	brandIDs := map[string]int64{
		"A1": admin.createBrand(clientA.ID, "Kopi Pagi").ID,
		"A2": admin.createBrand(clientA.ID, "Kopi Senja").ID,
		"B1": admin.createBrand(clientB.ID, "Glow Skin").ID,
	}
	skuIDs := map[string]int64{}
	data := pngFile(t, 300, 300, 1)
	for name, id := range brandIDs {
		_, skuIDs[name] = e.seedCatalog(id)
		e.seedReference(id, skuIDs[name], data)
	}

	// access: "rw" reads and imports, "r" only reads, "-" holds no assignment on the Brand.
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
	imports := 0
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
			access, id, sku := p.access[j], brandIDs[brand], skuIDs[brand]
			readWant, importWant := http.StatusNotFound, http.StatusNotFound
			switch access {
			case "r":
				readWant, importWant = http.StatusOK, http.StatusForbidden
			case "rw":
				readWant, importWant = http.StatusOK, http.StatusCreated
				imports++
			}
			check := func(what string, got, want int) {
				t.Helper()
				if got != want {
					t.Errorf("%s on %s, %s: status %d, want %d", p.name, brand, what, got, want)
				}
			}
			_, st := who.references(id, sku)
			check("list references", st, readWant)
			check("preview", who.content(id, sku, 1, "preview", ""), readWant)
			check("download", who.content(id, sku, 1, "download", ""), readWant)
			rangeWant := readWant
			if readWant == http.StatusOK {
				rangeWant = http.StatusPartialContent
			}
			check("range", who.content(id, sku, 1, "preview", "bytes=0-9"), rangeWant)
			_, st = who.importRef(id, sku, "new.png", pngFile(t, 300, 300, 2+i))
			check("import", st, importWant)

			// Another Brand's SKU, asked for through this Brand, is as missing as an unknown one.
			if access == "-" {
				continue
			}
			for other, otherSKU := range skuIDs {
				if other == brand {
					continue
				}
				check("list "+other+"'s references", func() int { _, st := who.references(id, otherSKU); return st }(), http.StatusNotFound)
				check("preview "+other+"'s reference", who.content(id, otherSKU, 1, "preview", ""), http.StatusNotFound)
				check("download "+other+"'s reference", who.content(id, otherSKU, 1, "download", ""), http.StatusNotFound)
				_, st = who.importRef(id, otherSKU, "smuggled.png", pngFile(t, 300, 300, 9))
				check("import into "+other+"'s SKU", st, map[string]int{"r": http.StatusForbidden, "rw": http.StatusNotFound}[access])
			}
		}
	}
	// Three seeds plus one import for each "rw" cell; refused imports stored nothing, not even in quarantine.
	if got := e.count(`SELECT count(*) FROM reference_files`); got != 3+imports {
		t.Fatalf("%d reference files, want %d", got, 3+imports)
	}
	for _, f := range e.storedFiles() {
		if strings.HasPrefix(f, "quarantine/") {
			t.Errorf("quarantine still holds %s", f)
		}
	}
}

func TestAnotherBrandsReferenceIsIndistinguishableFromAMissingOne(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, admin, editor, _ := e.catalogWithEditor()
	other := admin.createBrand(admin.createClient("Glow Lab").ID, "Glow Skin")
	_, otherSKU := e.seedCatalog(other.ID)
	e.seedReference(other.ID, otherSKU, pngFile(t, 300, 300, 1))
	e.seedReference(brandID, skuID, pngFile(t, 300, 300, 2))

	type reply struct {
		status int
		body   string
	}
	ask := func(path, byteRange string) reply {
		hdr := map[string]string{}
		if byteRange != "" {
			hdr["Range"] = byteRange
		}
		st := editor.send("GET", path, "", nil, hdr, nil)
		return reply{st, editor.body}
	}
	for _, how := range []string{"preview", "download"} {
		for _, byteRange := range []string{"", "bytes=0-9"} {
			foreign := ask(fmt.Sprintf("%s/1/%s", refsPath(other.ID, otherSKU), how), byteRange)
			throughOwn := ask(fmt.Sprintf("%s/1/%s", refsPath(brandID, otherSKU), how), byteRange)
			missing := ask(fmt.Sprintf("%s/1/%s", refsPath(999999, 999999), how), byteRange)
			if foreign.status != http.StatusNotFound || foreign != missing || throughOwn != missing {
				t.Errorf("%s %q: another Brand's reference %+v, through own Brand %+v, but a missing one answers %+v", how, byteRange, foreign, throughOwn, missing)
			}
		}
	}
	if r := ask(refsPath(brandID, skuID)+"/abc/preview", ""); r.status != http.StatusNotFound {
		t.Errorf("a non-numeric version: status %d, want 404", r.status)
	}
}

func TestRevocationRefusesTheNextReferenceRequest(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, admin, editor, viewer := e.catalogWithEditor()
	if _, st := editor.importRef(brandID, skuID, "rose.mp4", goodVideo(t)); st != http.StatusCreated {
		t.Fatalf("import: status %d", st)
	}
	reads := func(b *browser) map[string]int {
		_, list := b.references(brandID, skuID)
		return map[string]int{
			"list":     list,
			"preview":  b.content(brandID, skuID, 1, "preview", ""),
			"download": b.content(brandID, skuID, 1, "download", ""),
			"range":    b.content(brandID, skuID, 1, "preview", "bytes=100-199"),
		}
	}
	want := map[string]int{"list": 200, "preview": 200, "download": 200, "range": 206}
	if got := reads(viewer); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("assigned viewer %v, want %v", got, want)
	}

	// Revoking the assignment refuses the very next request of every kind, a Range request included.
	if _, err := e.pool.Exec(t.Context(), `DELETE FROM brand_assignments WHERE brand_id = $1 AND role = 'client_viewer'`, brandID); err != nil {
		t.Fatal(err)
	}
	if got := reads(viewer); fmt.Sprint(got) != fmt.Sprint(map[string]int{"list": 404, "preview": 404, "download": 404, "range": 404}) {
		t.Fatalf("revoked viewer %v, want all 404", got)
	}

	// A disabled user is signed out everywhere.
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET disabled_at = now() WHERE email = 'editor@mitra.test'`); err != nil {
		t.Fatal(err)
	}
	if got := reads(editor); fmt.Sprint(got) != fmt.Sprint(map[string]int{"list": 401, "preview": 401, "download": 401, "range": 401}) {
		t.Fatalf("disabled editor %v, want all 401", got)
	}
	_ = admin
}

func TestReferenceEndpointsRequireSignIn(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, _, _, _ := e.catalogWithEditor()
	e.seedReference(brandID, skuID, pngFile(t, 300, 300, 1))
	signedOut := e.browser()
	for _, call := range []struct{ method, path string }{
		{"GET", refsPath(brandID, skuID)},
		{"POST", refsPath(brandID, skuID)},
		{"GET", refsPath(brandID, skuID) + "/1/preview"},
		{"GET", refsPath(brandID, skuID) + "/1/download"},
	} {
		if st := signedOut.send(call.method, call.path, "", nil, nil, nil); st != http.StatusUnauthorized {
			t.Errorf("signed out %s %s: status %d, want 401", call.method, call.path, st)
		}
	}
}

func TestImportsAndDownloadsAreAudited(t *testing.T) {
	e := newEnv(t)
	brandID, skuID, _, editor, viewer := e.catalogWithEditor()
	data := pngFile(t, 300, 300, 1)
	editor.importRef(brandID, skuID, "rose.png", data)
	editor.importRef(brandID, skuID, "reject.png", []byte("not a picture"))
	viewer.content(brandID, skuID, 1, "preview", "")
	viewer.content(brandID, skuID, 1, "download", "")
	viewer.content(brandID, skuID, 1, "download", "bytes=0-9")
	viewer.content(brandID, skuID, 7, "download", "") // a missing version is not a download

	rows, err := e.pool.Query(t.Context(), `
		SELECT e.action, e.brand_id, e.subject_type, e.subject_id, u.email, e.metadata::text
		FROM audit_events e JOIN users u ON u.id = e.actor_user_id
		WHERE e.action LIKE 'reference.%' ORDER BY e.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action, subject, who, meta string
		var brand, subjectID int64
		if err := rows.Scan(&action, &brand, &subject, &subjectID, &who, &meta); err != nil {
			t.Fatal(err)
		}
		if brand != brandID || subject != "reference_file" || subjectID == 0 {
			t.Errorf("%s: brand %d, subject %s %d", action, brand, subject, subjectID)
		}
		for _, secret := range []string{"password", "token", "session", "csrf"} {
			if strings.Contains(strings.ToLower(meta), secret) {
				t.Errorf("%s metadata %s mentions %q", action, meta, secret)
			}
		}
		got = append(got, action+" by "+who)
	}
	want := "reference.imported by editor@mitra.test|reference.downloaded by viewer@kopi.test|reference.downloaded by viewer@kopi.test"
	if strings.Join(got, "|") != want {
		t.Fatalf("audit events %q, want %q", strings.Join(got, "|"), want)
	}
}

// seedReference inserts a reference file version 1 straight into the database and Storage, as a fixture.
func (e *env) seedReference(brandID, skuID int64, data []byte) {
	e.t.Helper()
	key := fmt.Sprintf("brands/%d/references/%s", brandID, sha(data))
	path := filepath.Join(e.files, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o640); err != nil {
		e.t.Fatal(err)
	}
	cfg, _ := png.DecodeConfig(bytes.NewReader(data))
	if _, err := e.pool.Exec(e.t.Context(), `
		INSERT INTO reference_files (brand_id, sku_id, version, kind, object_key, original_filename, content_type, size_bytes, sha256, width, height, imported_by)
		VALUES ($1, $2, 1, 'image', $3, 'seed.png', 'image/png', $4, $5, $6, $7, (SELECT id FROM users LIMIT 1))`,
		brandID, skuID, key, len(data), sha(data), cfg.Width, cfg.Height); err != nil {
		e.t.Fatal(err)
	}
}
