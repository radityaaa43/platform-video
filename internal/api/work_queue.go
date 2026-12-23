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
		if it.CampaignID != 0 { // QC items point at the queue page, not at a Campaign
			m["campaignId"], m["campaignName"] = it.CampaignID, it.CampaignName
		}
		if it.VariantID != 0 {
			m["adId"], m["variantId"], m["variantPosition"] = it.AdID, it.VariantID, it.VariantPosition
		}
		if it.PackageID != 0 {
			m["packageId"], m["coreMessage"], m["channel"], m["accountHandle"] = it.PackageID, it.CoreMessage, it.Channel, it.AccountHandle
		}
		if it.IntentID != 0 {
			m["intentId"] = it.IntentID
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
