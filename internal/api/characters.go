package api

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/catalog"
)

type characterImageJSON struct {
	ID          int64     `json:"id"`
	Kind        string    `json:"kind"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256"`
	Width       int32     `json:"width"`
	Height      int32     `json:"height"`
	CreatedBy   string    `json:"createdBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	PurgeState  string    `json:"purgeState"`

	ShowsRealPerson *bool  `json:"showsRealPerson,omitempty"`
	LicenseNote     string `json:"licenseNote,omitempty"`
}

type characterCheckJSON struct {
	ID             int64     `json:"id"`
	Check          string    `json:"check"`
	SceneID        int64     `json:"sceneId,omitempty"`
	SceneName      string    `json:"sceneName,omitempty"`
	Setting        string    `json:"setting,omitempty"`
	VoiceVersionID int64     `json:"voiceVersionId,omitempty"`
	VoiceName      string    `json:"voiceName,omitempty"`
	VoiceVersion   int32     `json:"voiceVersion,omitempty"`
	Filename       string    `json:"filename,omitempty"`
	ContentType    string    `json:"contentType,omitempty"`
	Size           int64     `json:"size,omitempty"`
	RecordedBy     string    `json:"recordedBy"`
	RecordedAt     time.Time `json:"recordedAt"`
	PurgeState     string    `json:"purgeState"`
}

type gateGapJSON struct {
	Check   string `json:"check"`
	Message string `json:"message"`
}

type characterVersionJSON struct {
	ID        int64                `json:"id"`
	Version   int32                `json:"version"`
	Locked    bool                 `json:"locked"`
	LockedAt  *time.Time           `json:"lockedAt,omitempty"`
	LockedBy  string               `json:"lockedBy,omitempty"`
	CreatedBy string               `json:"createdBy,omitempty"`
	CreatedAt time.Time            `json:"createdAt"`
	Master    *characterImageJSON  `json:"master,omitempty"`
	Angles    []characterImageJSON `json:"angles"`
	Checks    []characterCheckJSON `json:"checks"`
	Missing   []gateGapJSON        `json:"missing"`

	Subject             string  `json:"subject"`
	Pronouns            string  `json:"pronouns"`
	PhysicalDescription *string `json:"physicalDescription,omitempty"` // absent for Client roles

	Prompts *[]filledPromptJSON `json:"prompts,omitempty"` // absent for Client roles; empty until subject and pronouns are set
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
	CreatedBy string                 `json:"createdBy,omitempty"`
	CreatedAt time.Time              `json:"createdAt"`
	Versions  []characterVersionJSON `json:"versions"`
}

func toCharacterImageJSON(i catalog.CharacterImage) characterImageJSON {
	return characterImageJSON{ID: i.ID, Kind: i.Kind, Filename: i.Filename, ContentType: i.ContentType, Size: i.Size, SHA256: i.SHA256,
		Width: i.Width, Height: i.Height, CreatedBy: i.CreatedBy, CreatedAt: i.CreatedAt, PurgeState: i.PurgeState,
		ShowsRealPerson: i.ShowsRealPerson, LicenseNote: i.LicenseNote}
}

func toGapsJSON(gaps []catalog.GateGap) []gateGapJSON {
	out := []gateGapJSON{}
	for _, g := range gaps {
		out = append(out, gateGapJSON{Check: g.Check, Message: g.Message})
	}
	return out
}

func toCharacterVersionJSON(v catalog.CharacterVersion) characterVersionJSON {
	out := characterVersionJSON{ID: v.ID, Version: v.Version, Locked: v.Locked, LockedBy: v.LockedBy, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt,
		Angles: []characterImageJSON{}, Checks: []characterCheckJSON{}, Missing: toGapsJSON(v.Missing),
		Subject: v.Subject, Pronouns: v.Pronouns, PhysicalDescription: v.PhysicalDescription}
	if v.Locked {
		out.LockedAt = &v.LockedAt
	}
	if v.Master != nil {
		m := toCharacterImageJSON(*v.Master)
		out.Master = &m
	}
	if v.Prompts != nil {
		prompts := []filledPromptJSON{}
		for _, p := range v.Prompts {
			prompts = append(prompts, filledPromptJSON{TemplateID: p.TemplateID, Version: p.Version, Step: p.Step, Model: p.Model, Settings: p.Settings, Text: p.Text})
		}
		out.Prompts = &prompts
	}
	for _, a := range v.Angles {
		out.Angles = append(out.Angles, toCharacterImageJSON(a))
	}
	for _, k := range v.Checks {
		out.Checks = append(out.Checks, characterCheckJSON{ID: k.ID, Check: k.Check, SceneID: k.SceneID, SceneName: k.SceneName, Setting: k.Setting, VoiceVersionID: k.VoiceVersionID,
			VoiceName: k.VoiceName, VoiceVersion: k.VoiceVersion, Filename: k.Filename, ContentType: k.ContentType, Size: k.Size, RecordedBy: k.RecordedBy, RecordedAt: k.RecordedAt, PurgeState: k.PurgeState})
	}
	return out
}

func toCharacterJSON(c catalog.Character) characterJSON {
	out := characterJSON{ID: c.ID, Name: c.Name, Persona: c.Persona, CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt, Versions: []characterVersionJSON{}}
	for _, v := range c.Versions {
		out.Versions = append(out.Versions, toCharacterVersionJSON(v))
	}
	return out
}

func (s *server) listCharacters(w http.ResponseWriter, r *http.Request) {
	owner := ownerOf(r)
	lib, err := s.cat.ListCharacters(r.Context(), actor(r), owner)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	chars := []characterJSON{}
	for _, c := range lib.Characters {
		chars = append(chars, toCharacterJSON(c))
	}
	if owner.Agency {
		writeJSON(w, http.StatusOK, map[string]any{"characters": chars})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":      brandJSON{ID: lib.Brand.ID, ClientID: lib.Brand.ClientID, Name: lib.Brand.Name},
		"canManage":  lib.CanManage,
		"characters": chars,
	})
}

// portraitConsent reads the answer about a master portrait from the multipart text fields.
func portraitConsent(fields map[string]string) catalog.PortraitConsent {
	return catalog.PortraitConsent{RealPerson: fields["realPerson"], LicenseNote: fields["licenseNote"]}
}

// createCharacter takes the multipart text fields "name", "persona" and, with a portrait, "realPerson" and
// "licenseNote", which come before the optional part "file".
func (s *server) createCharacter(w http.ResponseWriter, r *http.Request) {
	s.receiveForm(w, r, true, func(fields map[string]string, filename string, file io.Reader) (any, error) {
		c, err := s.cat.CreateCharacter(r.Context(), actor(r), ownerOf(r), fields["name"], fields["persona"], portraitConsent(fields), filename, file)
		return toCharacterJSON(c), err
	})
}

// versionNumber reads the {version} path segment; one that is not a number names no version.
func versionNumber(r *http.Request) (int32, error) {
	v, err := strconv.ParseInt(chi.URLParam(r, "version"), 10, 32)
	if err != nil {
		return 0, access.ErrNotVisible
	}
	return int32(v), nil
}

// withVersion reads the version from the path, then runs handle; an unparsable one is a 404.
func (s *server) withVersion(w http.ResponseWriter, r *http.Request, handle func(version int32)) {
	version, err := versionNumber(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	handle(version)
}

func (s *server) addCharacterImage(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		s.receiveUpload(w, r, func(fields map[string]string, filename string, file io.Reader) (any, error) {
			v, err := s.cat.AddCharacterImage(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, fields["kind"], portraitConsent(fields), filename, file)
			return toCharacterVersionJSON(v), err
		})
	})
}

// recordCharacterCheck takes a multipart form for file evidence, or JSON for the Voice Version check.
func (s *server) recordCharacterCheck(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		characterID, check := pathID(r, "characterID"), chi.URLParam(r, "check")
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			var body struct {
				VoiceVersionID int64 `json:"voiceVersionId"`
			}
			if !decode(w, r, &body) {
				return
			}
			if check != "voice_version" {
				s.fail(w, r, catalog.ErrInvalidInput) // only the Voice Version check is evidenced by a reference
				return
			}
			v, err := s.cat.RecordVoiceCheck(r.Context(), actor(r), ownerOf(r), characterID, version, body.VoiceVersionID)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			writeJSON(w, http.StatusCreated, toCharacterVersionJSON(v))
			return
		}
		s.receiveUpload(w, r, func(fields map[string]string, filename string, file io.Reader) (any, error) {
			sceneID, _ := strconv.ParseInt(fields["sceneId"], 10, 64)
			v, err := s.cat.RecordFileCheck(r.Context(), actor(r), ownerOf(r), characterID, version, check, sceneID, fields["setting"], filename, file)
			return toCharacterVersionJSON(v), err
		})
	})
}

// setCharacterIdentity sets a draft version's subject, pronouns and physical description.
func (s *server) setCharacterIdentity(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		var body struct {
			Subject             string `json:"subject"`
			Pronouns            string `json:"pronouns"`
			PhysicalDescription string `json:"physicalDescription"`
		}
		if !decode(w, r, &body) {
			return
		}
		v, err := s.cat.SetCharacterIdentity(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, body.Subject, body.Pronouns, body.PhysicalDescription)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, toCharacterVersionJSON(v))
	})
}

func (s *server) lockCharacterVersion(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		v, err := s.cat.LockCharacterVersion(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, toCharacterVersionJSON(v))
	})
}

// serveCharacterFile streams an image or an evidence file; the Catalog runs the policy on every call.
func (s *server) serveCharacterFile(open func(r *http.Request, version int32) (string, io.ReadSeekCloser, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.withVersion(w, r, func(version int32) {
			contentType, body, err := open(r, version)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			defer body.Close()
			w.Header().Set("Content-Type", contentType)
			http.ServeContent(w, r, "", time.Time{}, body)
		})
	}
}

func (s *server) previewCharacterImage() http.HandlerFunc {
	return s.serveCharacterFile(func(r *http.Request, version int32) (string, io.ReadSeekCloser, error) {
		return s.cat.OpenCharacterImage(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, pathID(r, "imageID"))
	})
}

func (s *server) previewCharacterEvidence() http.HandlerFunc {
	return s.serveCharacterFile(func(r *http.Request, version int32) (string, io.ReadSeekCloser, error) {
		return s.cat.OpenCharacterEvidence(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, pathID(r, "checkID"))
	})
}

type characterStudyJSON struct {
	ID              int64     `json:"id"`
	Source          string    `json:"source"`
	Status          string    `json:"status"`
	FailureCode     string    `json:"failureCode,omitempty"`
	TemplateID      string    `json:"templateId"`
	TemplateVersion int       `json:"templateVersion"`
	Model           string    `json:"model"`
	Settings        string    `json:"settings"`
	Prompt          string    `json:"prompt"`
	EstimatedMicros int64     `json:"estimatedMicros"`
	ActualMicros    *int64    `json:"actualMicros,omitempty"`
	SHA256          string    `json:"sha256,omitempty"`
	ContentType     string    `json:"contentType,omitempty"`
	Description     string    `json:"description,omitempty"`
	Chosen          bool      `json:"chosen"`
	SkinEvidence    bool      `json:"skinEvidence"`
	PurgeState      string    `json:"purgeState"`
	CreatedBy       string    `json:"createdBy"`
	CreatedAt       time.Time `json:"createdAt"`
}

func toStudiesJSON(s catalog.Studies) map[string]any {
	out := []characterStudyJSON{}
	for _, st := range s.Studies {
		out = append(out, characterStudyJSON{ID: st.ID, Source: st.Source, Status: st.Status, FailureCode: st.FailureCode, TemplateID: st.TemplateID,
			TemplateVersion: st.TemplateVersion, Model: st.Model, Settings: st.Settings, Prompt: st.Prompt, EstimatedMicros: st.EstimatedMicros,
			ActualMicros: st.ActualMicros, SHA256: st.SHA256, ContentType: st.ContentType, Description: st.Description, Chosen: st.Chosen, SkinEvidence: st.SkinEvidence, PurgeState: st.PurgeState,
			CreatedBy: st.CreatedBy, CreatedAt: st.CreatedAt})
	}
	body := map[string]any{"studies": out}
	if s.EstimateMicros != nil {
		body["estimateMicros"] = *s.EstimateMicros
	}
	if s.LipSyncEstimateMicros != nil {
		body["lipSyncEstimateMicros"] = *s.LipSyncEstimateMicros
	}
	if s.VoiceDescriptionEstimateMicros != nil {
		body["voiceDescriptionEstimateMicros"] = *s.VoiceDescriptionEstimateMicros
	}
	if s.VoiceDesignEstimateMicrosPerKChar != nil {
		body["voiceDesignEstimateMicrosPerKChar"] = *s.VoiceDesignEstimateMicrosPerKChar
	}
	if s.TraitsEstimateMicros != nil {
		body["traitsEstimateMicros"] = *s.TraitsEstimateMicros
	}
	return body
}

func (s *server) listCharacterStudies(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		st, err := s.cat.ListStudies(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, toStudiesJSON(st))
	})
}

func (s *server) generateCharacterStudies(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		var body struct {
			Source  string `json:"source"`
			Count   int    `json:"count"`
			SceneID int64  `json:"sceneId"`
			Setting string `json:"setting"`
			// A voice design's: the voice-description Study it designs from, and the preview text with its language.
			StudyID     int64  `json:"studyId"`
			Language    string `json:"language"`
			PreviewText string `json:"previewText"`
			// A lip-sync Study's: the Voice Version that speaks, and the Scene test whose image it animates (0: the master portrait).
			VoiceVersionID int64 `json:"voiceVersionId"`
			SceneCheckID   int64 `json:"sceneCheckId"`
		}
		if !decode(w, r, &body) {
			return
		}
		st, err := s.cat.GenerateStudies(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, body.Source, body.Count, body.SceneID, body.Setting,
			catalog.VoiceDesignInput{StudyID: body.StudyID, Language: body.Language, PreviewText: body.PreviewText},
			catalog.LipSyncInput{VoiceVersionID: body.VoiceVersionID, SceneCheckID: body.SceneCheckID})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, toStudiesJSON(st))
	})
}

// extractCharacterTraits takes the multipart text field "licenseNote", which comes before the part "file": the reference
// photo Step 02 reads.
func (s *server) extractCharacterTraits(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		s.receiveUpload(w, r, func(fields map[string]string, filename string, file io.Reader) (any, error) {
			st, err := s.cat.ExtractTraits(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, fields["licenseNote"], filename, file)
			return toStudiesJSON(st), err
		})
	})
}

func (s *server) chooseCharacterStudy(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		v, err := s.cat.ChooseStudy(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, pathID(r, "studyID"), r.URL.Query().Get("as"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, toCharacterVersionJSON(v))
	})
}

func (s *server) saveCharacterStudyVoice(w http.ResponseWriter, r *http.Request) {
	s.withVersion(w, r, func(version int32) {
		var body struct {
			Name string `json:"name"`
		}
		if !decode(w, r, &body) {
			return
		}
		v, err := s.cat.SaveStudyVoice(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, pathID(r, "studyID"), body.Name)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, toCharacterVersionJSON(v))
	})
}

func (s *server) previewCharacterStudy() http.HandlerFunc {
	return s.serveCharacterFile(func(r *http.Request, version int32) (string, io.ReadSeekCloser, error) {
		return s.cat.OpenStudyImage(r.Context(), actor(r), ownerOf(r), pathID(r, "characterID"), version, pathID(r, "studyID"))
	})
}
