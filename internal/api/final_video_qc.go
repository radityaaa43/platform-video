package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/radityaaa43/platform-video/internal/assembly"
	"github.com/radityaaa43/platform-video/internal/catalog"
)

// listFinalQC is the Final Video QC queue of the Brands where the user is a QC Reviewer.
func (s *server) listFinalQC(w http.ResponseWriter, r *http.Request) {
	items, more, err := s.qc.FinalQueue(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(items))
	for i, v := range items {
		item := map[string]any{"id": v.ID, "brandId": v.BrandID, "brandName": v.BrandName, "clientName": v.ClientName, "campaignName": v.CampaignName,
			"coreMessage": v.CoreMessage, "storyboardVersionId": v.StoryboardVersionID, "variantPosition": v.VariantPosition, "version": v.Version,
			"origin": v.Origin, "durationMs": v.DurationMs, "sizeBytes": v.SizeBytes, "createdAt": v.CreatedAt.Time, "canReview": v.CanReview}
		if v.PosterUri != "" {
			item["posterUrl"] = posterURL("video-versions", v.BrandID, v.ID)
		}
		refs := []map[string]any{characterReference(v.BrandID, v.CharacterID, v.CharacterName, v.CharacterVersion, v.PortraitID)}
		for _, k := range v.SKUs {
			refs = append(refs, skuReference(v.BrandID, k.SkuID, k.SkuName, k.Version, k.Kind, k.Available))
		}
		item["references"] = refs
		if v.Origin == "external" {
			var ext assembly.ExternalFinish
			if err := json.Unmarshal(v.Manifest, &ext); err != nil {
				s.fail(w, r, err)
				return
			}
			item["external"] = externalJSON(&ext)
		}
		out[i] = item
	}
	writeJSON(w, http.StatusOK, map[string]any{"videoVersions": out, "more": more})
}

// recordFinalReview records one Final Video QC decision: the seven aspects and the notes, which a FAIL needs, as the signed-in reviewer.
func (s *server) recordFinalReview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Aspects map[string]string `json:"aspects"`
		Notes   string            `json:"notes"`
	}
	if !decode(w, r, &in) {
		return
	}
	rv, err := s.qc.RecordFinal(r.Context(), actor(r), brandID(r), pathID(r, "videoVersionID"), in.Aspects, in.Notes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": rv.ID, "videoVersionId": rv.VideoVersionID, "kind": "human", "result": rv.Result,
		"mandateVersion": rv.MandateVersion, "packageable": rv.Result == "PASS"})
}

// uploadExternalFinish takes the multipart form: "assets" and "claimIds" (JSON texts) before the "file" part.
func (s *server) uploadExternalFinish(w http.ResponseWriter, r *http.Request) {
	s.receiveUpload(w, r, func(fields map[string]string, filename string, file io.Reader) (any, error) {
		assets, claimIDs := []assembly.DeclaredAsset{}, []int64{}
		for field, into := range map[string]any{"assets": &assets, "claimIds": &claimIDs} {
			if text := fields[field]; text != "" && json.Unmarshal([]byte(text), into) != nil {
				return nil, catalog.ErrInvalidInput
			}
		}
		vv, err := s.video.UploadExternalFinish(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), filename, assets, claimIDs, file)
		if err != nil {
			return nil, err
		}
		return videoVersionJSON(brandID(r), vv), nil
	})
}

func externalJSON(e *assembly.ExternalFinish) map[string]any {
	assets := make([]map[string]any, len(e.Assets))
	for i, a := range e.Assets {
		assets[i] = map[string]any{"label": a.Label, "license": a.License}
	}
	claims := make([]map[string]any, len(e.Claims))
	for i, c := range e.Claims {
		claims[i] = map[string]any{"id": c.ID, "text": c.Text}
	}
	return map[string]any{"assets": assets, "claims": claims, "width": e.Width, "height": e.Height}
}

// videoVersionJSON is a Video Version as the Variant page lists it: the manifest of an assembled one, the declarations of
// an External Finish, its Final Video QC decision, and whether it may go into a Publication Package.
func videoVersionJSON(brandID int64, v assembly.VideoVersion) map[string]any {
	out := map[string]any{"id": v.ID, "version": v.Version, "origin": v.Origin, "checksum": v.Checksum, "sizeBytes": v.SizeBytes, "durationMs": v.DurationMs,
		"createdAt": v.CreatedAt, "packageable": v.Packageable()}
	if v.External != nil {
		out["external"] = externalJSON(v.External)
	} else {
		out["manifest"] = v.Manifest
	}
	if v.HasPoster && v.PurgeState == "available" {
		out["posterUrl"] = posterURL("video-versions", brandID, v.ID)
	}
	if v.HasSRT && v.PurgeState == "available" {
		out["srtUrl"] = fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/subtitles.srt", brandID, v.ID)
	}
	out["purgeState"] = v.PurgeState
	if v.PurgedAt != nil {
		out["purgedAt"], out["purgedBy"] = v.PurgedAt, v.PurgedBy
	}
	if v.PurgeDeadline != nil {
		out["purgeDeadline"] = v.PurgeDeadline
	}
	if c := v.QC; c != nil {
		qc := map[string]any{"id": c.ID, "kind": c.Kind, "result": c.Result, "mandateVersion": c.MandateVersion, "notes": c.Notes, "aspects": c.Aspects, "createdAt": c.CreatedAt}
		if c.Reviewer != "" {
			qc["reviewer"] = c.Reviewer
		}
		if len(c.Reasons) > 0 {
			qc["reasons"] = c.Reasons
		}
		out["qc"] = qc
	}
	if len(v.QCHeld) > 0 {
		out["qcHeld"] = v.QCHeld
	}
	return out
}
