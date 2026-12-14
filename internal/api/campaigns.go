package api

import (
	"net/http"
	"time"

	"github.com/radityaaa43/platform-video/internal/campaign"
	"github.com/radityaaa43/platform-video/internal/cost"
)

type campaignCharacterJSON struct {
	VersionID   int64  `json:"versionId"`
	CharacterID int64  `json:"characterId"`
	Name        string `json:"name"`
	Version     int32  `json:"version"`
	AgencyOwned bool   `json:"agencyOwned"`
}

type campaignSKUJSON struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ProductName string `json:"productName"`
}

type campaignJSON struct {
	ID                    int64                 `json:"id"`
	Name                  string                `json:"name"`
	Goal                  string                `json:"goal"`
	Audience              string                `json:"audience"`
	Channels              []string              `json:"channels"`
	TargetDurationSeconds int32                 `json:"targetDurationSeconds"`
	Language              string                `json:"language"`
	Tone                  string                `json:"tone"`
	CTA                   string                `json:"cta"`
	Deadline              string                `json:"deadline"`
	DeliverableTarget     int32                 `json:"deliverableTarget"`
	DeliverablesDelivered int32                 `json:"deliverablesDelivered"`
	DefaultCharacter      campaignCharacterJSON `json:"defaultCharacter"`
	SKUs                  []campaignSKUJSON     `json:"skus"`
	CreatedAt             time.Time             `json:"createdAt"`
	UpdatedAt             time.Time             `json:"updatedAt"`
	Cost                  *cost.Shared          `json:"cost,omitempty"`
}

func toCampaignCharacterJSON(c campaign.Character) campaignCharacterJSON {
	return campaignCharacterJSON(c)
}

func toCampaignSKUsJSON(skus []campaign.SKU) []campaignSKUJSON {
	out := make([]campaignSKUJSON, len(skus))
	for i, k := range skus {
		out[i] = campaignSKUJSON(k)
	}
	return out
}

func toCampaignJSON(c campaign.Campaign) campaignJSON {
	return campaignJSON{
		ID: c.ID, Name: c.Name, Goal: c.Goal, Audience: c.Audience, Channels: c.Channels,
		TargetDurationSeconds: c.TargetDurationSeconds, Language: c.Language, Tone: c.Tone, CTA: c.CTA,
		Deadline: c.Deadline.Format(time.DateOnly), DeliverableTarget: c.DeliverableTarget, DeliverablesDelivered: c.DeliverablesDelivered,
		DefaultCharacter: toCampaignCharacterJSON(c.DefaultCharacter), SKUs: toCampaignSKUsJSON(c.SKUs),
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, Cost: c.Cost,
	}
}

func (s *server) listCampaigns(w http.ResponseWriter, r *http.Request) {
	v, err := s.camp.List(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	campaigns := make([]campaignJSON, len(v.Campaigns))
	for i, c := range v.Campaigns {
		campaigns[i] = toCampaignJSON(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":     brandJSON{ID: v.Brand.ID, ClientID: v.Brand.ClientID, Name: v.Brand.Name},
		"canManage": v.CanManage,
		"campaigns": campaigns,
	})
}

func (s *server) getCampaign(w http.ResponseWriter, r *http.Request) {
	v, err := s.camp.Get(r.Context(), actor(r), brandID(r), pathID(r, "campaignID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":     brandJSON{ID: v.Brand.ID, ClientID: v.Brand.ClientID, Name: v.Brand.Name},
		"canManage": v.CanManage,
		"campaign":  toCampaignJSON(v.Campaigns[0]),
	})
}

func (s *server) campaignOptions(w http.ResponseWriter, r *http.Request) {
	o, err := s.camp.Options(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	characters := make([]campaignCharacterJSON, len(o.Characters))
	for i, c := range o.Characters {
		characters[i] = toCampaignCharacterJSON(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"characters": characters, "skus": toCampaignSKUsJSON(o.SKUs)})
}

type campaignInput struct {
	Name                      string   `json:"name"`
	Goal                      string   `json:"goal"`
	Audience                  string   `json:"audience"`
	Channels                  []string `json:"channels"`
	TargetDurationSeconds     int      `json:"targetDurationSeconds"`
	Language                  string   `json:"language"`
	Tone                      string   `json:"tone"`
	CTA                       string   `json:"cta"`
	Deadline                  string   `json:"deadline"`
	DeliverableTarget         int      `json:"deliverableTarget"`
	DefaultCharacterVersionID int64    `json:"defaultCharacterVersionId"`
	SKUIDs                    []int64  `json:"skuIds"`
}

func (s *server) createCampaign(w http.ResponseWriter, r *http.Request) {
	var in campaignInput
	if !decode(w, r, &in) {
		return
	}
	c, err := s.camp.Create(r.Context(), actor(r), brandID(r), campaign.Input(in))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCampaignJSON(c))
}

func (s *server) updateCampaign(w http.ResponseWriter, r *http.Request) {
	var in campaignInput
	if !decode(w, r, &in) {
		return
	}
	c, err := s.camp.Update(r.Context(), actor(r), brandID(r), pathID(r, "campaignID"), campaign.Input(in))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCampaignJSON(c))
}
