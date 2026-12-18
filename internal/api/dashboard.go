package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/radityaaa43/platform-video/internal/campaign"
)

// dashboardFilter reads clientId, brandId, ownerId, deadline (YYYY-MM-DD) and held (true or false) from the query; false when one is invalid.
func dashboardFilter(w http.ResponseWriter, r *http.Request) (campaign.DashboardFilter, bool) {
	q := r.URL.Query()
	var f campaign.DashboardFilter
	for name, dst := range map[string]*int64{"clientId": &f.ClientID, "brandId": &f.BrandID, "ownerId": &f.OwnerID} {
		if v := q.Get(name); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input")
				return f, false
			}
			*dst = n
		}
	}
	if v := q.Get("deadline"); v != "" {
		d, err := time.Parse(time.DateOnly, v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input")
			return f, false
		}
		f.Deadline = d
	}
	switch q.Get("held") {
	case "", "false":
	case "true":
		f.Held = true
	default:
		writeError(w, http.StatusBadRequest, "invalid_input")
		return f, false
	}
	return f, true
}

// getDashboardCampaigns answers GET /dashboard/campaigns: the Campaigns of the caller's Brand Assignments under the filter, and the
// approved Deliverable and published Post totals over those rows.
func (s *server) getDashboardCampaigns(w http.ResponseWriter, r *http.Request) {
	f, ok := dashboardFilter(w, r)
	if !ok {
		return
	}
	d, err := s.camp.Dashboard(r.Context(), actor(r), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type row struct {
		ID                    int64  `json:"id"`
		Name                  string `json:"name"`
		BrandID               int64  `json:"brandId"`
		BrandName             string `json:"brandName"`
		ClientID              int64  `json:"clientId"`
		ClientName            string `json:"clientName"`
		Deadline              string `json:"deadline"`
		DeliverableTarget     int32  `json:"deliverableTarget"`
		DeliverablesDelivered int32  `json:"deliverablesDelivered"`
		Held                  bool   `json:"held"`
	}
	campaigns := make([]row, len(d.Campaigns))
	for i, c := range d.Campaigns {
		campaigns[i] = row{c.ID, c.Name, c.BrandID, c.BrandName, c.ClientID, c.ClientName, c.Deadline.Time.Format(time.DateOnly), c.DeliverableTarget, c.DeliverablesDelivered, c.Held}
	}
	owners := make([]map[string]any, len(d.Owners))
	for i, o := range d.Owners {
		owners[i] = map[string]any{"id": o.ID, "email": o.Email}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"campaigns": campaigns,
		"totals":    map[string]any{"approvedDeliverables": d.ApprovedDeliverables, "publishedPosts": d.PublishedPosts},
		"owners":    owners,
	})
}

// getDashboardDeliverables answers GET /dashboard/deliverables: the Variants behind the approved Deliverable total.
func (s *server) getDashboardDeliverables(w http.ResponseWriter, r *http.Request) {
	f, ok := dashboardFilter(w, r)
	if !ok {
		return
	}
	rows, err := s.camp.DashboardDeliverables(r.Context(), actor(r), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(rows))
	for i, v := range rows {
		out[i] = map[string]any{"variantId": v.VariantID, "variantPosition": v.VariantPosition, "adId": v.AdID, "coreMessage": v.CoreMessage,
			"campaignId": v.CampaignID, "campaignName": v.CampaignName, "brandId": v.BrandID, "brandName": v.BrandName}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deliverables": out})
}

// getDashboardPosts answers GET /dashboard/posts: the Posts behind the published Post total.
func (s *server) getDashboardPosts(w http.ResponseWriter, r *http.Request) {
	f, ok := dashboardFilter(w, r)
	if !ok {
		return
	}
	rows, err := s.camp.DashboardPosts(r.Context(), actor(r), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(rows))
	for i, p := range rows {
		out[i] = map[string]any{"intentId": p.IntentID, "channel": p.Channel, "handle": p.Handle, "publishedAt": p.PublishedAt.Time,
			"variantId": p.VariantID, "variantPosition": p.VariantPosition, "adId": p.AdID, "coreMessage": p.CoreMessage,
			"campaignId": p.CampaignID, "campaignName": p.CampaignName, "brandId": p.BrandID, "brandName": p.BrandName}
	}
	writeJSON(w, http.StatusOK, map[string]any{"posts": out})
}
