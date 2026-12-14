package api

import (
	"net/http"
	"time"

	"github.com/radityaaa43/platform-video/internal/storyboard"
)

type variantJSON struct {
	ID                  int64 `json:"id"`
	Position            int32 `json:"position"`
	StoryboardVersionID int64 `json:"storyboardVersionId"`
	Version             int32 `json:"version"`
	TotalSeconds        int32 `json:"totalSeconds"`
	Shots               int32 `json:"shots"`
}

type adJSON struct {
	ID          int64         `json:"id"`
	CoreMessage string        `json:"coreMessage"`
	CreatedAt   time.Time     `json:"createdAt"`
	Variants    []variantJSON `json:"variants"`
}

func toAdJSON(a storyboard.AdSummary) adJSON {
	out := adJSON{ID: a.ID, CoreMessage: a.CoreMessage, CreatedAt: a.CreatedAt, Variants: make([]variantJSON, len(a.Variants))}
	for i, v := range a.Variants {
		out.Variants[i] = variantJSON{ID: v.ID, Position: v.Position, StoryboardVersionID: v.StoryboardVersionID, Version: v.Version, TotalSeconds: v.TotalSeconds, Shots: v.Shots}
	}
	return out
}

// estimateJSON is omitted for roles that may not see cost.
type estimateJSON struct {
	Currency         string `json:"currency"`
	SharedMicros     int64  `json:"sharedMicros"`
	PerVariantMicros int64  `json:"perVariantMicros"`
}

func (s *server) listAds(w http.ResponseWriter, r *http.Request) {
	l, err := s.sb.List(r.Context(), actor(r), brandID(r), pathID(r, "campaignID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ads := make([]adJSON, len(l.Ads))
	for i, a := range l.Ads {
		ads[i] = toAdJSON(a)
	}
	out := map[string]any{"brand": brandJSON{ID: l.Brand.ID, ClientID: l.Brand.ClientID, Name: l.Brand.Name}, "canManage": l.CanManage, "ads": ads}
	if l.Estimate != nil {
		out["estimate"] = estimateJSON(*l.Estimate)
	}
	writeJSON(w, http.StatusOK, out)
}

func adViewJSON(v storyboard.AdView) map[string]any {
	skus := make([]campaignSKUJSON, len(v.SKUs))
	for i, k := range v.SKUs {
		skus[i] = campaignSKUJSON(k)
	}
	return map[string]any{
		"brand": brandJSON{ID: v.Brand.ID, ClientID: v.Brand.ClientID, Name: v.Brand.Name}, "canManage": v.CanManage,
		"campaign":  map[string]any{"id": v.CampaignID, "name": v.CampaignName, "targetDurationSeconds": v.TargetSeconds},
		"ad":        toAdJSON(v.Ad),
		"character": campaignCharacterJSON(v.Character), "skus": skus,
	}
}

func (s *server) getAd(w http.ResponseWriter, r *http.Request) {
	v, err := s.sb.Get(r.Context(), actor(r), brandID(r), pathID(r, "campaignID"), pathID(r, "adID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, adViewJSON(v))
}

func (s *server) createAd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CoreMessage string `json:"coreMessage"`
		Mode        string `json:"mode"`
		Variants    int    `json:"variants"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := s.sb.Create(r.Context(), actor(r), brandID(r), pathID(r, "campaignID"), storyboard.CreateInput{CoreMessage: in.CoreMessage, Mode: in.Mode, Variants: in.Variants})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, adViewJSON(v))
}

type assetJSON struct {
	ID       int64  `json:"id"`
	Version  int32  `json:"version"`
	Kind     string `json:"kind"`
	Filename string `json:"filename,omitempty"`
}

type sceneRefJSON struct {
	VersionID int64  `json:"versionId"`
	SceneID   int64  `json:"sceneId"`
	Name      string `json:"name"`
	Version   int32  `json:"version"`
}

type shotJSON struct {
	ID              int64            `json:"id"`
	VariantID       *int64           `json:"variantId"`
	Role            string           `json:"role"`
	Position        int32            `json:"position"`
	UsedBy          int32            `json:"usedBy"`
	DurationSeconds int32            `json:"durationSeconds"`
	Framing         string           `json:"framing"`
	Action          string           `json:"action"`
	Dialogue        string           `json:"dialogue"`
	AudioMode       string           `json:"audioMode"`
	ProductionRoute string           `json:"productionRoute"`
	SuggestedRoute  string           `json:"suggestedRoute"`
	RouteChosen     bool             `json:"routeChosen"`
	SKU             *campaignSKUJSON `json:"sku"`
	SKUAsset        *assetJSON       `json:"skuAsset"`
	Scene           *sceneRefJSON    `json:"scene"`
	SourceAssets    []assetJSON      `json:"sourceAssets"`
}

func toShotJSON(s storyboard.Shot) shotJSON {
	out := shotJSON{
		ID: s.ID, VariantID: s.VariantID, Role: s.Role, Position: s.Position, UsedBy: s.UsedBy, DurationSeconds: s.DurationSeconds,
		Framing: s.Framing, Action: s.Action, Dialogue: s.Dialogue, AudioMode: s.AudioMode, ProductionRoute: s.ProductionRoute,
		SuggestedRoute: s.SuggestedRoute, RouteChosen: s.RouteChosen, SourceAssets: make([]assetJSON, len(s.SourceAssets)),
	}
	if s.SKU != nil {
		k := campaignSKUJSON(*s.SKU)
		out.SKU = &k
	}
	if s.SKUAsset != nil {
		a := assetJSON(*s.SKUAsset)
		out.SKUAsset = &a
	}
	if s.Scene != nil {
		sc := sceneRefJSON(*s.Scene)
		out.Scene = &sc
	}
	for i, a := range s.SourceAssets {
		out.SourceAssets[i] = assetJSON(a)
	}
	return out
}

func (s *server) getStoryboardVersion(w http.ResponseWriter, r *http.Request) {
	v, err := s.sb.Version(r.Context(), actor(r), brandID(r), pathID(r, "versionID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, versionJSON(v))
}

func versionJSON(v storyboard.VersionView) map[string]any {
	shots := make([]shotJSON, len(v.Shots))
	for i, sh := range v.Shots {
		shots[i] = toShotJSON(sh)
	}
	out := map[string]any{
		"brand": brandJSON{ID: v.Brand.ID, ClientID: v.Brand.ClientID, Name: v.Brand.Name}, "canManage": v.CanManage,
		"id": v.ID, "version": v.Version, "variantId": v.VariantID, "variantPosition": v.VariantPosition, "adId": v.AdID,
		"coreMessage": v.CoreMessage, "campaignId": v.CampaignID, "campaignName": v.CampaignName,
		"targetSeconds": v.TargetSeconds, "totalSeconds": v.TotalSeconds, "shots": shots, "draftedByAi": v.DraftedByAI,
	}
	if d := v.Draft; d != nil {
		out["draft"] = map[string]any{"provider": d.Provider, "model": d.Model, "currency": "USD", "estimatedMicros": d.EstimatedMicros, "actualMicros": d.ActualMicros}
	}
	if o := v.Options; o != nil {
		skus := make([]map[string]any, len(o.SKUs))
		for i, k := range o.SKUs {
			assets := make([]assetJSON, len(k.Assets))
			for j, a := range k.Assets {
				assets[j] = assetJSON(a)
			}
			skus[i] = map[string]any{"id": k.ID, "name": k.Name, "productName": k.ProductName, "assets": assets}
		}
		scenes := make([]map[string]any, len(o.Scenes))
		for i, sc := range o.Scenes {
			versions := make([]sceneRefJSON, len(sc.Versions))
			for j, ver := range sc.Versions {
				versions[j] = sceneRefJSON(ver)
			}
			scenes[i] = map[string]any{"id": sc.ID, "name": sc.Name, "versions": versions}
		}
		out["options"] = map[string]any{"skus": skus, "scenes": scenes}
	}
	return out
}

type shotInput struct {
	DurationSeconds int     `json:"durationSeconds"`
	Framing         string  `json:"framing"`
	Action          string  `json:"action"`
	Dialogue        string  `json:"dialogue"`
	AudioMode       string  `json:"audioMode"`
	ProductionRoute string  `json:"productionRoute"`
	SKUID           *int64  `json:"skuId"`
	SKUAssetID      *int64  `json:"skuAssetId"`
	SceneVersionID  *int64  `json:"sceneVersionId"`
	SourceAssetIDs  []int64 `json:"sourceAssetIds"`
}

func (s *server) updateShot(w http.ResponseWriter, r *http.Request) {
	var in shotInput
	if !decode(w, r, &in) {
		return
	}
	sh, err := s.sb.UpdateShot(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), pathID(r, "shotID"), storyboard.ShotInput(in))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toShotJSON(sh))
}

func (s *server) duplicateShot(w http.ResponseWriter, r *http.Request) {
	sh, err := s.sb.DuplicateShot(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), pathID(r, "shotID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toShotJSON(sh))
}

func (s *server) reorderShots(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ShotIDs []int64 `json:"shotIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := s.sb.Reorder(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), in.ShotIDs)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, versionJSON(v))
}
