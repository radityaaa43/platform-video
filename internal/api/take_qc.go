package api

import "net/http"

// listQCTakes is the QC queue of the Brands where the user is a QC Reviewer.
func (s *server) listQCTakes(w http.ResponseWriter, r *http.Request) {
	items, more, err := s.qc.Queue(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(items))
	for i, t := range items {
		out[i] = map[string]any{"id": t.ID, "brandId": t.BrandID.Int64, "brandName": t.BrandName, "clientName": t.ClientName, "campaignName": t.CampaignName,
			"coreMessage": t.CoreMessage, "shotId": t.ShotID.Int64, "shotRole": t.ShotRole, "framing": t.Framing, "action": t.Action, "dialogue": t.Dialogue,
			"durationSeconds": t.DurationSeconds, "source": t.Source, "durationMs": t.DurationMs, "createdAt": t.CreatedAt.Time, "canReview": t.CanReview,
			"shotPosition": t.ShotPosition, "variantPosition": t.VariantPosition, "takeNumber": t.TakeNumber, "talking": t.Talking}
	}
	writeJSON(w, http.StatusOK, map[string]any{"takes": out, "more": more})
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
		TakeID int64 `json:"takeId"`
	}
	if !decode(w, r, &in) {
		return
	}
	shotID := pathID(r, "shotID")
	if err := s.qc.Select(r.Context(), actor(r), brandID(r), shotID, in.TakeID); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shotId": shotID, "takeId": in.TakeID})
}
