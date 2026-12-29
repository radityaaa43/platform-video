package api

import (
	"errors"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/assembly"
)

// videoJSON adds a locked Storyboard Version's Video Versions to its response. A role that may not see video gets none.
func (s *server) videoJSON(r *http.Request, out map[string]any) error {
	if out["lockedAt"] == nil {
		return nil
	}
	view, err := s.video.List(r.Context(), actor(r), brandID(r), pathID(r, "versionID"))
	if errors.Is(err, access.ErrForbidden) {
		return nil
	} else if err != nil {
		return err
	}
	versions := make([]map[string]any, len(view.Versions))
	for i, v := range view.Versions {
		versions[i] = videoVersionJSON(brandID(r), v)
	}
	video := map[string]any{"versions": versions, "assembling": view.Assembling, "pending": view.Pending, "canRetry": view.CanRetry, "canFinish": view.CanFinish,
		"awaitingSpeech": append([]assembly.AwaitingSpeech{}, view.AwaitingSpeech...)}
	if f := view.Failure; f != nil {
		failure := map[string]any{"code": f.Code}
		if f.TakeID != 0 {
			failure["takeId"] = f.TakeID
		}
		video["failure"] = failure
	}
	out["video"] = video
	return nil
}

// retryAssembly asks for the assembly of a Storyboard Version again after it gave up. Editor and Account Manager only.
func (s *server) retryAssembly(w http.ResponseWriter, r *http.Request) {
	if err := s.video.Retry(r.Context(), actor(r), brandID(r), pathID(r, "versionID")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// serveVideo streams a Video Version, or its sidecar subtitles ("vtt" or "srt"; the SRT as an attachment). The policy runs
// on every call, so there is no URL that keeps working after an assignment is revoked. http.ServeContent answers Range
// requests, so the player can seek.
func (s *server) serveVideo(sidecar string, download bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, _, err := s.video.Open(r.Context(), actor(r), brandID(r), pathID(r, "videoVersionID"), sidecar, download)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		defer body.Close()
		ext := ".mp4"
		switch sidecar {
		case "vtt":
			w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
		case "srt":
			w.Header().Set("Content-Type", "application/x-subrip")
			ext = ".srt"
		default:
			w.Header().Set("Content-Type", "video/mp4")
		}
		if download {
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "video-version-" + strconv.FormatInt(pathID(r, "videoVersionID"), 10) + ext}))
		}
		http.ServeContent(w, r, "", time.Time{}, body)
	}
}
