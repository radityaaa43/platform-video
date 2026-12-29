package api

import (
	"io"
	"net/http"
	"time"

	"github.com/radityaaa43/platform-video/internal/cost"
	"github.com/radityaaa43/platform-video/internal/storyboard"
)

type variantJSON struct {
	ID                  int64        `json:"id"`
	Position            int32        `json:"position"`
	StoryboardVersionID int64        `json:"storyboardVersionId"`
	Version             int32        `json:"version"`
	TotalSeconds        int32        `json:"totalSeconds"`
	Shots               int32        `json:"shots"`
	Cost                *cost.Totals `json:"cost,omitempty"`
	State               string       `json:"state"`
	Video               *videoJSON   `json:"video,omitempty"`
	PublicationStatus   string       `json:"publicationStatus,omitempty"`
}

// videoJSON is where a Variant's newest Video Version stands; QC, Approval and Publication are left out until they exist.
type videoJSON struct {
	ID          int64  `json:"id"`
	Version     int32  `json:"version"`
	PosterURL   string `json:"posterUrl,omitempty"`
	QC          string `json:"qc,omitempty"`
	Approval    string `json:"approval,omitempty"`
	Publication string `json:"publication,omitempty"`
}

type adJSON struct {
	ID          int64         `json:"id"`
	CoreMessage string        `json:"coreMessage"`
	CreatedAt   time.Time     `json:"createdAt"`
	Variants    []variantJSON `json:"variants"`
	Cost        *cost.Shared  `json:"cost,omitempty"`
}

func toAdJSON(brandID int64, a storyboard.AdSummary) adJSON {
	out := adJSON{ID: a.ID, CoreMessage: a.CoreMessage, CreatedAt: a.CreatedAt, Variants: make([]variantJSON, len(a.Variants)), Cost: a.Cost}
	for i, v := range a.Variants {
		out.Variants[i] = variantJSON{ID: v.ID, Position: v.Position, StoryboardVersionID: v.StoryboardVersionID, Version: v.Version, TotalSeconds: v.TotalSeconds, Shots: v.Shots, Cost: v.Cost, State: v.State, PublicationStatus: v.PublicationStatus}
		if sv := v.Video; sv != nil {
			out.Variants[i].Video = &videoJSON{ID: sv.ID, Version: sv.Version, QC: sv.QC, Approval: sv.Approval, Publication: sv.Publication}
			if sv.HasPoster {
				out.Variants[i].Video.PosterURL = posterURL("video-versions", brandID, sv.ID)
			}
		}
	}
	return out
}

// estimateJSON is omitted for roles that may not create a storyboard.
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
		ads[i] = toAdJSON(l.Brand.ID, a)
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
		"ad":        toAdJSON(v.Brand.ID, v.Ad),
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
	ParentShotID    *int64           `json:"parentShotId"`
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
	Claims          []claimRefJSON   `json:"claims"`
	ProductState    *string          `json:"productState"`
	Version         int32            `json:"version"`
}

type claimRefJSON struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

func toShotJSON(s storyboard.Shot) shotJSON {
	out := shotJSON{
		ID: s.ID, VariantID: s.VariantID, ParentShotID: s.ParentShotID, Role: s.Role, Position: s.Position, UsedBy: s.UsedBy, DurationSeconds: s.DurationSeconds,
		Framing: s.Framing, Action: s.Action, Dialogue: s.Dialogue, AudioMode: s.AudioMode, ProductionRoute: s.ProductionRoute,
		SuggestedRoute: s.SuggestedRoute, RouteChosen: s.RouteChosen, SourceAssets: make([]assetJSON, len(s.SourceAssets)),
		Claims: make([]claimRefJSON, len(s.Claims)), ProductState: s.ProductState, Version: s.Version,
	}
	for i, c := range s.Claims {
		out.Claims[i] = claimRefJSON(c)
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
	out := versionJSON(v)
	if err := s.videoJSON(r, out); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// importFootage stores an uploaded licensed clip as a Take of a Real Footage Shot; the form carries the license note.
func (s *server) importFootage(w http.ResponseWriter, r *http.Request) {
	s.receiveUpload(w, r, func(fields map[string]string, filename string, file io.Reader) (any, error) {
		t, err := s.prod.ImportFootage(r.Context(), actor(r), brandID(r), pathID(r, "shotID"), filename, fields["license"], file)
		return map[string]any{"id": t.ID, "shotId": t.ShotID.Int64, "kind": t.Kind, "source": t.Source, "createdAt": t.CreatedAt.Time, "purgeState": "available"}, err
	})
}

// lockGapsJSON lists unmet Step 06 conditions; the 409 of a refused lock and a draft's lockGaps share it.
func lockGapsJSON(gaps []storyboard.GateGap) []map[string]any {
	out := []map[string]any{}
	for _, g := range gaps {
		gap := map[string]any{"check": g.Check, "message": g.Message}
		if g.ShotID != 0 {
			gap["shotId"] = g.ShotID
		}
		out = append(out, gap)
	}
	return out
}

func versionJSON(v storyboard.VersionView) map[string]any {
	shots := make([]shotJSON, len(v.Shots))
	for i, sh := range v.Shots {
		shots[i] = toShotJSON(sh)
	}
	out := map[string]any{
		"brand": brandJSON{ID: v.Brand.ID, ClientID: v.Brand.ClientID, Name: v.Brand.Name}, "canManage": v.CanManage,
		"id": v.ID, "version": v.Version, "orderVersion": v.OrderVersion, "variantId": v.VariantID, "variantPosition": v.VariantPosition, "adId": v.AdID,
		"coreMessage": v.CoreMessage, "campaignId": v.CampaignID, "campaignName": v.CampaignName,
		"targetSeconds": v.TargetSeconds, "totalSeconds": v.TotalSeconds, "shots": shots, "lockedAt": v.LockedAt, "lockedBy": nil, "plan": planJSON(v.Plan),
	}
	if v.LockedBy != "" {
		out["lockedBy"] = v.LockedBy
	}
	if v.DraftedByAI != nil {
		out["draftedByAi"] = *v.DraftedByAI
	}
	if v.LockGaps != nil {
		out["lockGaps"] = lockGapsJSON(v.LockGaps)
	}
	if p := v.Production; p != nil {
		out["production"] = productionJSON(v.Brand.ID, p)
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
		claims := make([]claimRefJSON, len(o.Claims))
		for i, c := range o.Claims {
			claims[i] = claimRefJSON(c)
		}
		out["options"] = map[string]any{"skus": skus, "scenes": scenes, "claims": claims}
	}
	return out
}

func productionJSON(brandID int64, p *storyboard.Production) map[string]any {
	jobs := make([]map[string]any, len(p.RenderJobs))
	for i, j := range p.RenderJobs {
		jobs[i] = map[string]any{"id": j.ID, "shotId": j.ShotID, "variantId": j.VariantID, "step": j.Step, "status": j.Status, "provider": j.Provider,
			"currency": "USD", "estimatedMicros": j.EstimatedMicros}
		if j.ActualMicros != nil {
			jobs[i]["actualMicros"] = *j.ActualMicros
		}
		if j.FailureCode != "" {
			jobs[i]["failureCode"] = j.FailureCode
		}
		if j.TakeID != 0 {
			jobs[i]["takeId"] = j.TakeID
		}
	}
	takes := make([]map[string]any, len(p.Takes))
	for i, t := range p.Takes {
		takes[i] = map[string]any{"id": t.ID, "shotId": t.ShotID, "kind": t.Kind, "source": t.Source, "createdAt": t.CreatedAt, "selected": t.Selected, "purgeState": t.PurgeState}
		if t.QC != "" {
			takes[i]["qc"] = t.QC
		}
		if len(t.QCFailed) > 0 {
			takes[i]["qcFailed"] = t.QCFailed
		}
		if t.QCNotes != "" {
			takes[i]["qcNotes"] = t.QCNotes
		}
		if len(t.QCReasons) > 0 {
			takes[i]["qcReasons"] = t.QCReasons
		}
		if len(t.QCHeld) > 0 {
			takes[i]["qcHeld"] = t.QCHeld
		}
		if t.RenderJobID != 0 {
			takes[i]["renderJobId"] = t.RenderJobID
		}
		if t.HasPoster {
			takes[i]["posterUrl"] = posterURL("takes", brandID, t.ID)
		}
	}
	shots := make([]map[string]any, len(p.Shots))
	for i, sh := range p.Shots {
		shots[i] = map[string]any{"shotId": sh.ShotID, "step": sh.Step, "attempts": sh.Attempts, "limit": sh.Limit, "awaitingExtension": sh.AwaitingExtension,
			"regenerationMicros": sh.RegenerationEstimateMicros}
	}
	others := make([]map[string]any, len(p.OtherVariants))
	for i, o := range p.OtherVariants {
		others[i] = map[string]any{"shotId": o.ShotID, "storyboardVersionId": o.VersionID, "variantPosition": o.VariantPosition, "version": o.Version}
		if o.SelectedTakeID != 0 {
			others[i]["selectedTakeId"] = o.SelectedTakeID
		}
	}
	return map[string]any{"renderJobs": jobs, "takes": takes, "pending": p.Pending, "shots": shots, "canExtendLimit": p.CanExtendLimit, "otherVariants": others}
}

func planJSON(p storyboard.Plan) map[string]any {
	shots := make([]map[string]any, len(p.Shots))
	for i, sh := range p.Shots {
		shots[i] = map[string]any{"shotId": sh.ShotID, "position": sh.Position, "notChargedAgain": sh.NotChargedAgain, "renderJobs": sh.RenderJobs}
		if sh.EstimatedMicros != nil {
			shots[i]["estimatedMicros"] = *sh.EstimatedMicros
		}
	}
	out := map[string]any{"renderJobs": p.RenderJobs, "shots": shots}
	if p.Estimate != nil {
		out["estimate"] = map[string]any{"currency": p.Estimate.Currency, "micros": p.Estimate.Micros}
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
	ClaimIDs        []int64 `json:"claimIds"`
	ProductState    *string `json:"productState"`
	BaseVersion     int32   `json:"baseVersion"`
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
	status := http.StatusOK
	if sh.ID != pathID(r, "shotID") {
		status = http.StatusCreated // a fork of a used Shot
	}
	writeJSON(w, status, toShotJSON(sh))
}

func (s *server) spreadDuration(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Shots []storyboard.ShotBase `json:"shots"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := s.sb.Spread(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), in.Shots)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, versionJSON(v))
}

func (s *server) lockStoryboardVersion(w http.ResponseWriter, r *http.Request) {
	v, err := s.sb.Lock(r.Context(), actor(r), brandID(r), pathID(r, "versionID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, versionJSON(v))
}

func (s *server) duplicateShot(w http.ResponseWriter, r *http.Request) {
	sh, err := s.sb.DuplicateShot(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), pathID(r, "shotID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toShotJSON(sh))
}

func (s *server) removeShot(w http.ResponseWriter, r *http.Request) {
	if err := s.sb.RemoveShot(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), pathID(r, "shotID")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) reorderShots(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseVersion int32   `json:"baseVersion"`
		ShotIDs     []int64 `json:"shotIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := s.sb.Reorder(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), in.BaseVersion, in.ShotIDs)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, versionJSON(v))
}
