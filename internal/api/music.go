package api

import (
	"io"
	"net/http"
	"time"

	"github.com/radityaaa43/platform-video/internal/catalog"
)

type musicTrackJSON struct {
	ID          int64     `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256"`
	License     string    `json:"license"`
	ValidFrom   time.Time `json:"validFrom"`
	ValidUntil  time.Time `json:"validUntil"`
	CreatedBy   string    `json:"createdBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	PurgeState  string    `json:"purgeState"`
}

func toMusicTrackJSON(t catalog.MusicTrack) musicTrackJSON {
	return musicTrackJSON{ID: t.ID, Filename: t.Filename, ContentType: t.ContentType, Size: t.Size, SHA256: t.SHA256, License: t.LicenseNote,
		ValidFrom: t.ValidFrom, ValidUntil: t.ValidUntil, CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, PurgeState: t.PurgeState}
}

func (s *server) listMusic(w http.ResponseWriter, r *http.Request) {
	lib, err := s.cat.ListMusic(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tracks := []musicTrackJSON{}
	for _, t := range lib.Tracks {
		tracks = append(tracks, toMusicTrackJSON(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"canManage": lib.CanManage, "tracks": tracks})
}

// addMusic takes the multipart text fields "license", "validFrom" and "validUntil" (RFC 3339), which must come before the
// part "file". A missing or unreadable time is left zero, which the Catalog refuses.
func (s *server) addMusic(w http.ResponseWriter, r *http.Request) {
	s.receiveUpload(w, r, func(fields map[string]string, filename string, file io.Reader) (any, error) {
		from, _ := time.Parse(time.RFC3339, fields["validFrom"])
		until, _ := time.Parse(time.RFC3339, fields["validUntil"])
		t, err := s.cat.AddMusic(r.Context(), actor(r), brandID(r), fields["license"], from, until, filename, file)
		return toMusicTrackJSON(t), err
	})
}
