package api

import (
	"errors"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/radityaaa43/platform-video/internal/access"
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
		versions[i] = map[string]any{"id": v.ID, "version": v.Version, "checksum": v.Checksum, "sizeBytes": v.SizeBytes, "durationMs": v.DurationMs,
			"createdAt": v.CreatedAt, "manifest": v.Manifest}
	}
	video := map[string]any{"versions": versions, "assembling": view.Assembling, "canRetry": view.CanRetry}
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

// serveVideo streams a Video Version, or its WebVTT subtitles. The policy runs on every call, so there is no URL that
// keeps working after an assignment is revoked. http.ServeContent answers Range requests, so the player can seek.
func (s *server) serveVideo(subtitles, download bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, _, err := s.video.Open(r.Context(), actor(r), brandID(r), pathID(r, "videoVersionID"), subtitles, download)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		defer body.Close()
		if subtitles {
			w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
		} else {
			w.Header().Set("Content-Type", "video/mp4")
		}
		if download {
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "video-version-" + strconv.FormatInt(pathID(r, "videoVersionID"), 10) + ".mp4"}))
		}
		http.ServeContent(w, r, "", time.Time{}, body)
	}
}
