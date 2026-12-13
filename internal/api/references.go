package api

import (
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/catalog"
)

// uploadSlack covers the multipart framing and any extra form fields around the file.
const uploadSlack = 1 << 20

// uploadTime is how long one import may take to arrive; the server's ReadTimeout is for small JSON requests.
const uploadTime = 5 * time.Minute

type referenceJSON struct {
	Version     int32     `json:"version"`
	Kind        string    `json:"kind"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	SHA256      string    `json:"sha256"`
	Width       int32     `json:"width"`
	Height      int32     `json:"height"`
	DurationMs  *int32    `json:"durationMs,omitempty"`
	ImportedBy  string    `json:"importedBy"`
	ImportedAt  time.Time `json:"importedAt"`
}

func toReferenceJSON(f catalog.ReferenceFile) referenceJSON {
	out := referenceJSON{Version: f.Version, Kind: f.Kind, Filename: f.OriginalFilename, ContentType: f.ContentType, Size: f.SizeBytes, SHA256: f.Sha256,
		Width: f.Width, Height: f.Height, ImportedBy: f.ImportedBy, ImportedAt: f.ImportedAt.Time}
	if f.DurationMs.Valid {
		out.DurationMs = &f.DurationMs.Int32
	}
	return out
}

func (s *server) listReferences(w http.ResponseWriter, r *http.Request) {
	canManage, refs, err := s.cat.ListReferences(r.Context(), actor(r), brandID(r), pathID(r, "skuID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []referenceJSON{}
	for _, f := range refs {
		out = append(out, toReferenceJSON(f))
	}
	writeJSON(w, http.StatusOK, map[string]any{"canManage": canManage, "references": out})
}

// importReference streams the multipart field "file" into the Catalog, which checks it before it becomes a version.
func (s *server) importReference(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(uploadTime))
	r.Body = http.MaxBytesReader(w, r.Body, catalog.MaxFileSize+uploadSlack)
	// Read what the client still sends before answering, so a rejection reaches it instead of a reset connection.
	defer io.Copy(io.Discard, r.Body)

	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input")
		return
	}
	for {
		part, err := mr.NextPart()
		if err != nil { // io.EOF: the form has no "file" part
			s.fail(w, r, catalog.ErrInvalidInput)
			return
		}
		if part.FormName() != "file" {
			continue
		}
		f, err := s.cat.ImportReference(r.Context(), actor(r), brandID(r), pathID(r, "skuID"), part.FileName(), part)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, toReferenceJSON(f))
		return
	}
}

// serveReference streams a reference file. The Catalog runs the policy on every call, so there is no URL that
// keeps working after an assignment is revoked. http.ServeContent answers Range requests.
func (s *server) serveReference(download bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		version, err := strconv.ParseInt(chi.URLParam(r, "version"), 10, 32)
		if err != nil {
			s.fail(w, r, access.ErrNotVisible) // not a version number, so it names nothing
			return
		}
		f, body, err := s.cat.OpenReference(r.Context(), actor(r), brandID(r), pathID(r, "skuID"), int32(version), download)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		defer body.Close()
		w.Header().Set("Content-Type", f.ContentType)
		if download {
			disposition := mime.FormatMediaType("attachment", map[string]string{"filename": f.OriginalFilename})
			if disposition == "" {
				disposition = "attachment"
			}
			w.Header().Set("Content-Disposition", disposition)
		}
		http.ServeContent(w, r, "", time.Time{}, body)
	}
}
