package api

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

// listQCTakes is the QC queue of the Brands where the user is a QC Reviewer.
func (s *server) listQCTakes(w http.ResponseWriter, r *http.Request) {
	items, more, err := s.qc.Queue(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(items))
	for i, t := range items {
		refs := []map[string]any{characterReference(t.BrandID.Int64, t.CharacterID, t.CharacterName, t.CharacterVersion, t.PortraitID)}
		if t.ReferenceVersion != 0 {
			refs = append(refs, skuReference(t.BrandID.Int64, t.SkuID, t.SkuName, t.ReferenceVersion, t.ReferenceKind, t.ReferenceAvailable))
		}
		out[i] = map[string]any{"id": t.ID, "kind": t.Kind, "brandId": t.BrandID.Int64, "brandName": t.BrandName, "clientName": t.ClientName, "campaignName": t.CampaignName,
			"coreMessage": t.CoreMessage, "shotId": t.ShotID.Int64, "shotRole": t.ShotRole, "framing": t.Framing, "action": t.Action, "dialogue": t.Dialogue,
			"durationSeconds": t.DurationSeconds, "source": t.Source, "durationMs": t.DurationMs, "createdAt": t.CreatedAt.Time, "canReview": t.CanReview,
			"shotPosition": t.ShotPosition, "variantPosition": t.VariantPosition, "takeNumber": t.TakeNumber, "talking": t.Talking, "references": refs}
		if t.PosterUri != "" {
			out[i]["posterUrl"] = posterURL("takes", t.BrandID.Int64, t.ID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"takes": out, "more": more})
}

// characterReference is the pinned Character Version a QC Reviewer compares faces with. Its link goes to the Character's own
// preview route, which runs the policy; it has none when portraitID is 0.
func characterReference(brandID, characterID int64, name string, version int32, portraitID int64) map[string]any {
	ref := map[string]any{"kind": "character", "name": name, "version": version, "media": "image"}
	if portraitID != 0 {
		ref["previewUrl"] = fmt.Sprintf("/api/v1/brands/%d/characters/%d/versions/%d/images/%d/preview", brandID, characterID, version, portraitID)
	}
	return ref
}

// skuReference is the pinned SKU reference file a QC Reviewer compares colour and logo with; media is its kind, image or video.
func skuReference(brandID, skuID int64, name string, version int32, media string, available bool) map[string]any {
	ref := map[string]any{"kind": "sku", "name": name, "version": version, "media": media}
	if available {
		ref["previewUrl"] = fmt.Sprintf("/api/v1/brands/%d/skus/%d/references/%d/preview", brandID, skuID, version)
	}
	return ref
}

func (s *server) recordTakeReview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Aspects map[string]string `json:"aspects"`
		Notes   string            `json:"notes"`
	}
	if !decode(w, r, &in) {
		return
	}
	rv, err := s.qc.Record(r.Context(), actor(r), brandID(r), pathID(r, "takeID"), in.Aspects, in.Notes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": rv.ID, "takeId": rv.TakeID, "kind": "human", "result": rv.Result, "mandateVersion": rv.MandateVersion})
}

func (s *server) selectTake(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TakeID               int64   `json:"takeId"`
		StoryboardVersionIDs []int64 `json:"storyboardVersionIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.StoryboardVersionIDs) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_input")
		return
	}
	shotID := pathID(r, "shotID")
	if err := s.qc.Select(r.Context(), actor(r), brandID(r), shotID, in.TakeID, in.StoryboardVersionIDs); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shotId": shotID, "takeId": in.TakeID, "storyboardVersionIds": in.StoryboardVersionIDs})
}

// serveTake streams a video Take or keyframe still for the QC pane and the Take tab. The policy runs on every call, no URL outlives a
// revoked assignment, and http.ServeContent answers Range requests so the player can seek. The file is all it sends.
func (s *server) serveTake(w http.ResponseWriter, r *http.Request) {
	body, mime, err := s.qc.Open(r.Context(), actor(r), brandID(r), pathID(r, "takeID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", mime)
	http.ServeContent(w, r, "", time.Time{}, body)
}

// posterURL is where a Take's or Video Version's poster is served, under the same policy as its video. Only a row that has
// a poster gets one: the caller leaves the field out of the others.
func posterURL(area string, brandID, id int64) string {
	return fmt.Sprintf("/api/v1/brands/%d/%s/%d/poster", brandID, area, id)
}

// servePoster sends the JPEG that open found for the Take or Video Version, or the failure the policy gave.
func (s *server) servePoster(w http.ResponseWriter, r *http.Request, body io.ReadSeekCloser, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeContent(w, r, "", time.Time{}, body)
}

func (s *server) serveTakePoster(w http.ResponseWriter, r *http.Request) {
	body, err := s.qc.OpenPoster(r.Context(), actor(r), brandID(r), pathID(r, "takeID"))
	s.servePoster(w, r, body, err)
}

func (s *server) serveVideoPoster(w http.ResponseWriter, r *http.Request) {
	body, err := s.video.OpenPoster(r.Context(), actor(r), brandID(r), pathID(r, "videoVersionID"))
	s.servePoster(w, r, body, err)
}
