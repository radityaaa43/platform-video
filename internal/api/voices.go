package api

import (
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/catalog"
)

// ownerOf is the Brand named in the path, or the Agency on the /agency routes, which have no {brandID}.
func ownerOf(r *http.Request) catalog.Owner {
	if chi.URLParam(r, "brandID") == "" {
		return catalog.AgencyOwner
	}
	return catalog.Owner{BrandID: brandID(r)}
}

type voiceVersionJSON struct {
	ID          int64     `json:"id"`
	Version     int32     `json:"version"`
	Language    string    `json:"language"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256"`
	CreatedBy   string    `json:"createdBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	PurgeState  string    `json:"purgeState"`
	// null on a version saved before voice IDs were asked for
	Provider        *string `json:"provider"`
	ProviderVoiceID *string `json:"providerVoiceId"`
}

type voiceJSON struct {
	ID        int64              `json:"id"`
	Name      string             `json:"name"`
	CreatedAt time.Time          `json:"createdAt"`
	Versions  []voiceVersionJSON `json:"versions"`
}

func toVoiceVersionJSON(v catalog.VoiceVersion) voiceVersionJSON {
	return voiceVersionJSON{ID: v.ID, Version: v.Version, Language: v.Language, Filename: v.Filename, ContentType: v.ContentType, Size: v.Size,
		SHA256: v.SHA256, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt, PurgeState: v.PurgeState, Provider: orNull(v.Provider), ProviderVoiceID: orNull(v.ProviderVoiceID)}
}

func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toVoiceJSON(v catalog.Voice) voiceJSON {
	out := voiceJSON{ID: v.ID, Name: v.Name, CreatedAt: v.CreatedAt, Versions: []voiceVersionJSON{}}
	for _, ver := range v.Versions {
		out.Versions = append(out.Versions, toVoiceVersionJSON(ver))
	}
	return out
}

func (s *server) listVoices(w http.ResponseWriter, r *http.Request) {
	owner := ownerOf(r)
	lib, err := s.cat.ListVoices(r.Context(), actor(r), owner)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	voices := []voiceJSON{}
	for _, v := range lib.Voices {
		voices = append(voices, toVoiceJSON(v))
	}
	if owner.Agency {
		writeJSON(w, http.StatusOK, map[string]any{"voices": voices})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":     brandJSON{ID: lib.Brand.ID, ClientID: lib.Brand.ClientID, Name: lib.Brand.Name},
		"canManage": lib.CanManage,
		"voices":    voices,
	})
}

func (s *server) createVoice(w http.ResponseWriter, r *http.Request) {
	var body nameBody
	if !decode(w, r, &body) {
		return
	}
	v, err := s.cat.CreateVoice(r.Context(), actor(r), ownerOf(r), body.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toVoiceJSON(v))
}

// lockVoiceVersion takes the multipart text fields "language" and "providerVoiceId", which must come before the part "file".
func (s *server) lockVoiceVersion(w http.ResponseWriter, r *http.Request) {
	s.receiveUpload(w, r, func(fields map[string]string, filename string, file io.Reader) (any, error) {
		v, err := s.cat.LockVoiceVersion(r.Context(), actor(r), ownerOf(r), pathID(r, "voiceID"), fields["language"], fields["providerVoiceId"], filename, file)
		return toVoiceVersionJSON(v), err
	})
}

// previewVoiceVersion streams the preview audio; the Catalog runs the policy on every call.
func (s *server) previewVoiceVersion(w http.ResponseWriter, r *http.Request) {
	version, err := strconv.ParseInt(chi.URLParam(r, "version"), 10, 32)
	if err != nil {
		s.fail(w, r, access.ErrNotVisible) // not a version number, so it names nothing
		return
	}
	contentType, body, err := s.cat.OpenVoiceVersion(r.Context(), actor(r), ownerOf(r), pathID(r, "voiceID"), int32(version))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", contentType)
	http.ServeContent(w, r, "", time.Time{}, body)
}
