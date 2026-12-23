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

type sceneVersionJSON struct {
	Version     int32     `json:"version"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256"`
	Width       int32     `json:"width"`
	Height      int32     `json:"height"`
	UsageCount  int32     `json:"usageCount"`
	CreatedBy   string    `json:"createdBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	PurgeState  string    `json:"purgeState"`
}

type sceneJSON struct {
	ID        int64              `json:"id"`
	Name      string             `json:"name"`
	CreatedAt time.Time          `json:"createdAt"`
	Versions  []sceneVersionJSON `json:"versions"`
}

func toSceneVersionJSON(v catalog.SceneVersion) sceneVersionJSON {
	return sceneVersionJSON{Version: v.Version, Filename: v.OriginalFilename, ContentType: v.ContentType, Size: v.SizeBytes, SHA256: v.Sha256,
		Width: v.Width, Height: v.Height, UsageCount: v.UsageCount, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt.Time, PurgeState: v.PurgeState}
}

func toSceneJSON(s catalog.Scene) sceneJSON {
	out := sceneJSON{ID: s.ID, Name: s.Name, CreatedAt: s.CreatedAt.Time, Versions: []sceneVersionJSON{}}
	for _, v := range s.Versions {
		out.Versions = append(out.Versions, toSceneVersionJSON(v))
	}
	return out
}

func (s *server) listScenes(w http.ResponseWriter, r *http.Request) {
	lib, err := s.cat.ListScenes(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	scenes := []sceneJSON{}
	for _, sc := range lib.Scenes {
		scenes = append(scenes, toSceneJSON(sc))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":     brandJSON{ID: lib.Brand.ID, ClientID: lib.Brand.ClientID, Name: lib.Brand.Name},
		"canManage": lib.CanManage,
		"scenes":    scenes,
	})
}

// createScene takes the multipart text field "name", which must come before the part "file".
func (s *server) createScene(w http.ResponseWriter, r *http.Request) {
	s.receiveUpload(w, r, func(fields map[string]string, filename string, file io.Reader) (any, error) {
		sc, err := s.cat.CreateScene(r.Context(), actor(r), brandID(r), fields["name"], filename, file)
		return toSceneJSON(sc), err
	})
}

func (s *server) addSceneVersion(w http.ResponseWriter, r *http.Request) {
	s.receiveUpload(w, r, func(_ map[string]string, filename string, file io.Reader) (any, error) {
		v, err := s.cat.AddSceneVersion(r.Context(), actor(r), brandID(r), pathID(r, "sceneID"), filename, file)
		return toSceneVersionJSON(v), err
	})
}

// previewScene streams a Scene image. The Catalog runs the policy on every call, so there is no URL that keeps
// working after an assignment is revoked.
func (s *server) previewScene(w http.ResponseWriter, r *http.Request) {
	version, err := strconv.ParseInt(chi.URLParam(r, "version"), 10, 32)
	if err != nil {
		s.fail(w, r, access.ErrNotVisible) // not a version number, so it names nothing
		return
	}
	v, body, err := s.cat.OpenSceneVersion(r.Context(), actor(r), brandID(r), pathID(r, "sceneID"), int32(version))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", v.ContentType)
	http.ServeContent(w, r, "", time.Time{}, body)
}
