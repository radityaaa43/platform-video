package api_test

import (
	"net/http"
	"strings"
	"testing"
)

// A master portrait records whether it shows a real person: the answer has no default, a yes needs a licence or consent
// note, and both are audited. Angle references and a Character without a portrait are not asked.
func TestMasterPortraitRecordsConsentForARealPerson(t *testing.T) {
	const note = "Model release #7, Character portrait use"
	e := newEnv(t)
	brandID, _, _, editor, viewer := e.catalogWithEditor()
	portrait := pngFile(t, 512, 640, 1)

	refused := []map[string]string{
		{},
		{"realPerson": "maybe"},
		{"realPerson": "yes"},
		{"realPerson": "yes", "licenseNote": "   "},
		{"realPerson": "yes", "licenseNote": strings.Repeat("x", 1001)},
	}
	for _, fields := range refused {
		fields["name"] = "Nadia"
		if st := editor.uploadForm(charactersPath(brandID), fields, "nadia.png", portrait, nil); st != http.StatusBadRequest {
			t.Errorf("create with %.60v: status %d, want 400", fields, st)
		}
	}

	var c characterJSON
	if st := editor.uploadForm(charactersPath(brandID), map[string]string{"name": "Nadia", "realPerson": "yes", "licenseNote": " " + note + " "}, "nadia.png", portrait, &c); st != http.StatusCreated {
		t.Fatalf("create: status %d", st)
	}
	m := c.Versions[0].Master
	if m == nil || m.ShowsRealPerson == nil || !*m.ShowsRealPerson || m.LicenseNote != note {
		t.Fatalf("created master %+v", m)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.created' AND metadata->>'shows_real_person' = 'yes' AND metadata->>'license_note' = $1`, note); n != 1 {
		t.Errorf("%d audited creations with the note, want 1", n)
	}

	path := versionPath(brandID, c.ID, 1) + "/images"
	for _, fields := range refused {
		fields["kind"] = "master"
		if st := editor.uploadForm(path, fields, "new.png", pngFile(t, 512, 640, 2), nil); st != http.StatusBadRequest {
			t.Errorf("replace with %.60v: status %d, want 400", fields, st)
		}
	}
	// Replacing the master replaces the answer: the old note does not stay on the new photo.
	var v characterVersionJSON
	if st := editor.uploadForm(path, map[string]string{"kind": "master", "realPerson": "no", "licenseNote": "ignored"}, "new.png", pngFile(t, 512, 640, 2), &v); st != http.StatusCreated {
		t.Fatalf("replace: status %d", st)
	}
	if v.Master.ShowsRealPerson == nil || *v.Master.ShowsRealPerson || v.Master.LicenseNote != "" {
		t.Errorf("replaced master %+v", v.Master)
	}
	if st := editor.uploadForm(path, map[string]string{"kind": "master", "realPerson": "yes", "licenseNote": note}, "third.png", pngFile(t, 512, 640, 3), &v); st != http.StatusCreated {
		t.Fatalf("replace with a note: status %d", st)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'character.image_added' AND metadata->>'license_note' = $1`, note); n != 1 {
		t.Errorf("%d audited replacements with the note, want 1", n)
	}

	// A Client role sees the answer, never the note.
	list, st := viewer.characters(brandID)
	if st != http.StatusOK {
		t.Fatalf("viewer list: status %d", st)
	}
	if m := list.Characters[0].Versions[0].Master; m.ShowsRealPerson == nil || !*m.ShowsRealPerson || m.LicenseNote != "" {
		t.Errorf("viewer master %+v", m)
	}

	// A portrait recorded before the question keeps working and has no answer.
	e.exec(`UPDATE character_images SET shows_real_person = NULL, license_note = NULL WHERE kind = 'master'`)
	list, _ = editor.characters(brandID)
	if m := list.Characters[0].Versions[0].Master; m == nil || m.ShowsRealPerson != nil || m.LicenseNote != "" {
		t.Errorf("old master %+v", m)
	}

	if st := editor.uploadForm(path, map[string]string{"kind": "angle"}, "side.png", pngFile(t, 300, 300, 4), nil); st != http.StatusCreated {
		t.Errorf("angle without an answer: status %d", st)
	}
	if st := editor.uploadForm(charactersPath(brandID), map[string]string{"name": "Rani"}, "", nil, nil); st != http.StatusCreated {
		t.Errorf("Character without a portrait: status %d", st)
	}
}
