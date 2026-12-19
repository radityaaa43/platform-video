package api

import "net/http"

// getWorkQueue is the work waiting for the signed-in person, in the Brands they are assigned to.
func (s *server) getWorkQueue(w http.ResponseWriter, r *http.Request) {
	items, err := s.work.Queue(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(items))
	for i, it := range items {
		m := map[string]any{"kind": it.Kind, "count": it.Count, "brandId": it.BrandID, "brandName": it.BrandName}
		if it.VariantID != 0 { // QC items point at the queue page, not at a Variant
			m["campaignId"], m["campaignName"], m["adId"], m["variantId"], m["variantPosition"] = it.CampaignID, it.CampaignName, it.AdID, it.VariantID, it.VariantPosition
		}
		if it.More {
			m["more"] = true
		}
		if it.ShotID != 0 {
			m["shotId"], m["shotPosition"] = it.ShotID, it.ShotPosition
		}
		if it.VideoVersionID != 0 {
			m["videoVersionId"], m["videoVersion"] = it.VideoVersionID, it.VideoVersion
		}
		out[i] = m
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}
