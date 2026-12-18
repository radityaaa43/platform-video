package api

import "net/http"

// getPerformanceReport answers the Posts of a Brand in a period with the latest reading of each metric. Nothing in it is cost or names a
// person.
func (s *server) getPerformanceReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rep, err := s.pub.Report(r.Context(), actor(r), brandID(r), q.Get("from"), q.Get("to"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	variants := make([]map[string]any, len(rep.Variants))
	for n, v := range rep.Variants {
		channels := make([]map[string]any, len(v.Channels))
		for m, c := range v.Channels {
			posts := make([]map[string]any, len(c.Posts))
			for k, p := range c.Posts {
				metrics := make([]map[string]any, len(p.Metrics))
				for j, mr := range p.Metrics {
					metrics[j] = map[string]any{"metric": mr.Metric, "reading": nil}
					if rd := mr.Reading; rd != nil {
						metrics[j]["reading"] = map[string]any{"value": rd.Value, "source": rd.Source, "measuredAt": rd.MeasuredAt}
					}
				}
				posts[k] = map[string]any{"id": p.ID, "channel": p.Channel, "handle": p.Handle, "publishedAt": p.PublishedAt, "externalPostId": p.ExternalPostID, "lastSyncedAt": p.LastSyncedAt, "metrics": metrics}
			}
			channels[m] = map[string]any{"channel": c.Channel, "posts": posts}
		}
		variants[n] = map[string]any{
			"variant":  map[string]any{"id": v.ID, "position": v.Position, "adId": v.AdID, "coreMessage": v.CoreMessage, "campaignId": v.CampaignID, "campaignName": v.CampaignName},
			"channels": channels,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":  brandJSON{ID: rep.Brand.ID, ClientID: rep.Brand.ClientID, Name: rep.Brand.Name},
		"period": map[string]any{"from": rep.From, "to": rep.To},
		// One Deliverable per Variant however many Posts it has.
		"deliverableCount": len(rep.Variants), "postCount": rep.Posts, "variants": variants,
	})
}
