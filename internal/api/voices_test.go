package api_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type voiceVersionJSON struct {
	ID          int64  `json:"id"`
	Version     int32  `json:"version"`
	Language    string `json:"language"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	CreatedBy   string `json:"createdBy"`
	CreatedAt   string `json:"createdAt"`
	// Provider and ProviderVoiceID are null (read as "") on a Voice Version saved before voice IDs were asked for.
	Provider        string `json:"provider"`
	ProviderVoiceID string `json:"providerVoiceId"`
}

// testVoiceID is the ElevenLabs voice ID lockVoiceVersion imports with; the samples are fictitious.
const testVoiceID = "TestVoiceNadia01"

type voiceJSON struct {
	ID        int64              `json:"id"`
	Name      string             `json:"name"`
	CreatedAt string             `json:"createdAt"`
	Versions  []voiceVersionJSON `json:"versions"`
}

type voiceListJSON struct {
	CanManage bool        `json:"canManage"`
	Voices    []voiceJSON `json:"voices"`
}

// wavFile is a tiny valid WAV: a RIFF header and seed-dependent samples.
func wavFile(seed byte) []byte {
	data := bytes.Repeat([]byte{seed, seed ^ 0x55}, 400)
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	// fmt chunk: size 16, PCM, mono, 8 kHz, 16-bit
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

func voicesPath(brandID int64) string { return fmt.Sprintf("/api/v1/brands/%d/voices", brandID) }

func (b *browser) createVoiceAt(path, name string) (voiceJSON, int) {
	b.e.t.Helper()
	var v voiceJSON
	st := b.do("POST", path, map[string]string{"name": name}, &v)
	return v, st
}

func (b *browser) createVoice(brandID int64, name string) (voiceJSON, int) {
	b.e.t.Helper()
	return b.createVoiceAt(voicesPath(brandID), name)
}

func (b *browser) lockVoiceVersion(brandID, voiceID int64, language, filename string, content []byte) (voiceVersionJSON, int) {
	b.e.t.Helper()
	return b.importVoiceVersion(brandID, voiceID, map[string]string{"language": language, "providerVoiceId": testVoiceID}, filename, content)
}

func (b *browser) importVoiceVersion(brandID, voiceID int64, fields map[string]string, filename string, content []byte) (voiceVersionJSON, int) {
	b.e.t.Helper()
	return b.importVoiceVersionAt(voicesPath(brandID), voiceID, fields, filename, content)
}

func (b *browser) importVoiceVersionAt(path string, voiceID int64, fields map[string]string, filename string, content []byte) (voiceVersionJSON, int) {
	b.e.t.Helper()
	var v voiceVersionJSON
	st := b.uploadForm(fmt.Sprintf("%s/%d/versions", path, voiceID), fields, filename, content, &v)
	return v, st
}

func (b *browser) voices(brandID int64) (voiceListJSON, int) {
	b.e.t.Helper()
	var l voiceListJSON
	st := b.send("GET", voicesPath(brandID), "", nil, nil, &l)
	return l, st
}

func (b *browser) voiceAudio(brandID, voiceID int64, version int32) int {
	b.e.t.Helper()
	return b.send("GET", fmt.Sprintf("%s/%d/versions/%d/audio", voicesPath(brandID), voiceID, version), "", nil, nil, nil)
}

func TestEditorCreatesAVoiceAndLocksVersionsWithPreviewAudio(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	audio := wavFile(1)

	voice, st := editor.createVoice(brandID, "  Nadia Indonesia ")
	if st != http.StatusCreated || voice.ID == 0 || voice.Name != "Nadia Indonesia" || voice.CreatedAt == "" || len(voice.Versions) != 0 {
		t.Fatalf("create: status %d, %+v", st, voice)
	}
	v1, st := editor.lockVoiceVersion(brandID, voice.ID, "id-ID", "nadia.wav", audio)
	if st != http.StatusCreated || v1.Version != 1 || v1.Language != "id-ID" || v1.Filename != "nadia.wav" || v1.ContentType != "audio/wave" ||
		v1.Size != int64(len(audio)) || v1.SHA256 != sha(audio) || v1.CreatedBy != "editor@mitra.test" || v1.CreatedAt == "" ||
		v1.Provider != "elevenlabs" || v1.ProviderVoiceID != testVoiceID {
		t.Fatalf("version 1: status %d, %+v", st, v1)
	}
	// The audio is stored privately, content-addressed within the Brand, and nothing waits in quarantine.
	if got, want := strings.Join(e.storedFiles(), ","), fmt.Sprintf("brands/%d/voices/%s", brandID, sha(audio)); got != want {
		t.Fatalf("stored objects %q, want %q", got, want)
	}

	// A change is a new version; the locked one stays exactly as it was.
	v2, st := manager.lockVoiceVersion(brandID, voice.ID, "en-US", "nadia-en.wav", wavFile(2))
	if st != http.StatusCreated || v2.Version != 2 || v2.Language != "en-US" {
		t.Fatalf("version 2: status %d, %+v", st, v2)
	}
	for who, b := range map[string]*browser{"Editor": editor, "Account Manager": manager, "Client Viewer": viewer} {
		list, st := b.voices(brandID)
		want1, want2 := v1, v2
		if b == viewer {
			want1.CreatedBy, want2.CreatedBy = "", "" // a Client role gets no staff email
		}
		if st != http.StatusOK || list.CanManage != (b != viewer) || len(list.Voices) != 1 || len(list.Voices[0].Versions) != 2 ||
			list.Voices[0].Versions[0] != want2 || list.Voices[0].Versions[1] != want1 {
			t.Fatalf("%s lists: status %d, %+v", who, st, list)
		}
		if st := b.voiceAudio(brandID, voice.ID, 1); st != http.StatusOK || !bytes.Equal(b.raw, audio) || b.header.Get("Content-Type") != "audio/wave" {
			t.Fatalf("%s plays version 1: status %d, %d bytes, headers %v", who, st, len(b.raw), b.header)
		}
	}
	if st := viewer.voiceAudio(brandID, voice.ID, 3); st != http.StatusNotFound {
		t.Fatalf("a version that does not exist: status %d, want 404", st)
	}
}

func TestVoiceInputIsValidatedAndRefusedFilesLeaveNothingBehind(t *testing.T) {
	e := newEnv(t)
	brandID, _, _, editor, viewer := e.catalogWithEditor()
	voice, _ := editor.createVoice(brandID, "Nadia")

	if _, st := editor.createVoice(brandID, " nadia "); st != http.StatusConflict {
		t.Fatalf("duplicate name ignoring case: status %d, want 409", st)
	}
	if _, st := editor.createVoice(brandID, "  "); st != http.StatusBadRequest {
		t.Fatalf("blank name: status %d, want 400", st)
	}
	for name, c := range map[string]struct {
		language, voiceID string
		content           []byte
		want              int
	}{
		"a language that is not a tag":       {"Bahasa Indonesia", testVoiceID, wavFile(3), http.StatusBadRequest},
		"no language":                        {"", testVoiceID, wavFile(3), http.StatusBadRequest},
		"no ElevenLabs voice ID":             {"id-ID", "  ", wavFile(3), http.StatusBadRequest},
		"a voice ID that is not a vendor ID": {"id-ID", "voices/../x", wavFile(3), http.StatusBadRequest},
		"a voice name with a space":          {"id-ID", "Suara Sekar", wavFile(3), http.StatusBadRequest},
		"a voice name without a space":       {"id-ID", "Sekar", wavFile(3), http.StatusBadRequest},
		"an image":                           {"id-ID", testVoiceID, pngFile(t, 300, 300, 1), http.StatusBadRequest},
		"text":                               {"id-ID", testVoiceID, []byte("not audio"), http.StatusBadRequest},
	} {
		fields := map[string]string{"language": c.language, "providerVoiceId": c.voiceID}
		if _, st := editor.importVoiceVersion(brandID, voice.ID, fields, "x.wav", c.content); st != c.want {
			t.Errorf("%s: status %d, want %d", name, st, c.want)
		}
	}
	if _, st := viewer.lockVoiceVersion(brandID, voice.ID, "id-ID", "x.wav", wavFile(3)); st != http.StatusForbidden {
		t.Errorf("Client Viewer saves a version: status %d, want 403", st)
	}
	if _, st := viewer.createVoice(brandID, "Lain"); st != http.StatusForbidden {
		t.Errorf("Client Viewer creates a Voice: status %d, want 403", st)
	}
	if files := e.storedFiles(); len(files) != 0 {
		t.Errorf("refused uploads left %v", files)
	}
}
