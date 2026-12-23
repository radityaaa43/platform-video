package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/publication"
)

func accountJSON(a publication.Account) map[string]any {
	out := map[string]any{"id": a.ID, "channel": a.Channel, "handle": a.Handle, "mode": a.Mode, "createdAt": a.CreatedAt}
	if a.TokenExpiresAt != nil {
		out["tokenExpiresAt"] = *a.TokenExpiresAt
	}
	return out
}

// listAccounts lists the Brand's accounts to every role that may see its packages.
func (s *server) listAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.pub.ListAccounts(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	accounts := make([]map[string]any, len(list.Accounts))
	for i, a := range list.Accounts {
		accounts[i] = accountJSON(a)
	}
	writeJSON(w, http.StatusOK, map[string]any{"brand": brandJSON{ID: list.Brand.ID, ClientID: list.Brand.ClientID, Name: list.Brand.Name}, "canManage": list.CanManage, "canConnect": list.CanConnect, "accounts": accounts})
}

// recordAccount records an account by hand. Account Manager only.
func (s *server) recordAccount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Channel string `json:"channel"`
		Handle  string `json:"handle"`
		Mode    string `json:"mode"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, err := s.pub.RecordAccount(r.Context(), actor(r), brandID(r), in.Channel, in.Handle, in.Mode)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, accountJSON(a))
}

// packageJSON is the newest version of a Publication Package. aiDisclosure is always true: no request can change it.
func packageJSON(p publication.Package) map[string]any {
	claims := make([]map[string]any, len(p.Claims))
	for i, c := range p.Claims {
		claims[i] = map[string]any{"id": c.ID, "version": c.Version, "text": c.Text}
	}
	out := map[string]any{
		"id": p.ID, "videoVersionId": p.VideoVersionID, "videoVersionNumber": p.VideoVersionNumber, "storyboardVersionId": p.StoryboardVersionID, "durationMs": p.DurationMs,
		"account": map[string]any{"id": p.AccountID, "channel": p.Channel, "handle": p.Handle, "mode": p.Mode},
		"variant": map[string]any{"id": p.VariantID, "position": p.VariantPosition, "adId": p.AdID, "coreMessage": p.CoreMessage, "campaignId": p.CampaignID, "campaignName": p.CampaignName},
		"version": p.Version, "status": p.Status, "publicationStatus": p.PublicationStatus(), "caption": p.Caption, "captionSource": p.CaptionSource, "claims": claims, "coverMs": p.CoverMs,
		"aiDisclosure": p.AiDisclosure, "createdAt": p.CreatedAt.Time,
	}
	if p.SubmittedAt.Valid {
		out["submittedAt"] = p.SubmittedAt.Time
	}
	if a := p.Approval; a != nil {
		decisions := make([]map[string]any, len(a.Decisions))
		for i, d := range a.Decisions {
			decisions[i] = map[string]any{"approver": d.Approver, "decision": d.Decision, "comment": d.Comment, "mandateVersion": d.MandateVersion, "decidedAt": d.DecidedAt}
		}
		out["approval"] = map[string]any{"state": a.State, "policy": a.Policy, "mandateVersion": a.MandateVersion, "canDecide": a.CanDecide, "decisions": decisions}
	}
	return out
}

// listPackages lists the Brand's packages, narrowed to a Variant's by ?storyboardVersionId=.
func (s *server) listPackages(w http.ResponseWriter, r *http.Request) {
	var version int64
	if v := r.URL.Query().Get("storyboardVersionId"); v != "" {
		var err error
		if version, err = strconv.ParseInt(v, 10, 64); err != nil || version < 1 {
			writeError(w, http.StatusBadRequest, "invalid_input")
			return
		}
	}
	list, err := s.pub.List(r.Context(), actor(r), brandID(r), version)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	packages := make([]map[string]any, len(list.Packages))
	for i, p := range list.Packages {
		packages[i] = packageJSON(p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"brand": brandJSON{ID: list.Brand.ID, ClientID: list.Brand.ClientID, Name: list.Brand.Name}, "canManage": list.CanManage, "autoPublication": list.AutoPublication, "autoSubmit": list.AutoSubmit, "packages": packages})
}

// editPackage sets the caption, the Claims it cites and the cover: in place on a draft (200), as the next version when the
// newest one is submitted (201).
func (s *server) editPackage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Caption  string  `json:"caption"`
		ClaimIDs []int64 `json:"claimIds"`
		CoverMs  int     `json:"coverMs"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, created, err := s.pub.Edit(r.Context(), actor(r), brandID(r), pathID(r, "packageID"), publication.EditInput{Caption: in.Caption, ClaimIDs: in.ClaimIDs, CoverMs: in.CoverMs})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, packageJSON(p))
}

func (s *server) submitPackage(w http.ResponseWriter, r *http.Request) {
	p, err := s.pub.Submit(r.Context(), actor(r), brandID(r), pathID(r, "packageID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, packageJSON(p))
}

// draftCaption asks the caption Provider for the draft version's caption. One request is one paid call.
func (s *server) draftCaption(w http.ResponseWriter, r *http.Request) {
	p, err := s.pub.DraftCaption(r.Context(), actor(r), brandID(r), pathID(r, "packageID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, packageJSON(p))
}

// getPackage is one package with the script of its video: what a Brand Approver reads before deciding.
func (s *server) getPackage(w http.ResponseWriter, r *http.Request) {
	d, err := s.pub.Get(r.Context(), actor(r), brandID(r), pathID(r, "packageID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := packageJSON(d.Package)
	script := make([]map[string]any, len(d.Script))
	for i, l := range d.Script {
		script[i] = map[string]any{"position": l.Position, "role": l.Role, "text": l.Text}
	}
	out["script"] = script
	out["brand"] = brandJSON{ID: d.Brand.ID, ClientID: d.Brand.ClientID, Name: d.Brand.Name}
	writeJSON(w, http.StatusOK, out)
}

// decidePackage records a Brand Approver's decision on the newest version of a package.
func (s *server) decidePackage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
		Comment  string `json:"comment"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, err := s.pub.Decide(r.Context(), actor(r), brandID(r), pathID(r, "packageID"), in.Decision, in.Comment)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, packageJSON(p))
}

// submitVideoPackages submits the named draft packages of one Video Version, each as the Editor read it.
func (s *server) submitVideoPackages(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Packages []struct {
			PackageID int64   `json:"packageId"`
			Version   int32   `json:"version"`
			Caption   string  `json:"caption"`
			ClaimIDs  []int64 `json:"claimIds"`
			CoverMs   int     `json:"coverMs"`
		} `json:"packages"`
	}
	if !decode(w, r, &in) {
		return
	}
	seen := make([]publication.Seen, len(in.Packages))
	for i, p := range in.Packages {
		seen[i] = publication.Seen{PackageID: p.PackageID, Version: p.Version, EditInput: publication.EditInput{Caption: p.Caption, ClaimIDs: p.ClaimIDs, CoverMs: p.CoverMs}}
	}
	results, err := s.pub.SubmitVideo(r.Context(), actor(r), brandID(r), pathID(r, "videoVersionID"), seen)
	s.writeResults(w, r, results, err)
}

// decideVideoPackages records one decision of a Brand Approver on the named packages of one Video Version.
func (s *server) decideVideoPackages(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
		Comment  string `json:"comment"`
		Packages []struct {
			PackageID int64 `json:"packageId"`
			Version   int32 `json:"version"`
		} `json:"packages"`
	}
	if !decode(w, r, &in) {
		return
	}
	seen := make([]publication.Seen, len(in.Packages))
	for i, p := range in.Packages {
		if p.Version < 1 { // 0 would mean "whatever is newest"
			s.fail(w, r, publication.ErrInvalidInput)
			return
		}
		seen[i] = publication.Seen{PackageID: p.PackageID, Version: p.Version}
	}
	results, err := s.pub.DecideVideo(r.Context(), actor(r), brandID(r), pathID(r, "videoVersionID"), seen, in.Decision, in.Comment)
	s.writeResults(w, r, results, err)
}

// writeResults answers what happened to each package, in id order.
func (s *server) writeResults(w http.ResponseWriter, r *http.Request, results []publication.Result, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(results))
	for i, res := range results {
		out[i] = map[string]any{"outcome": res.Outcome, "package": packageJSON(res.Package)}
		if res.Code != "" {
			out[i]["error"] = res.Code
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

// servePackageVideo streams the video of a package, or its WebVTT subtitles, to whoever may read the package. The policy
// runs on every call; http.ServeContent answers Range requests so the player can seek.
func (s *server) servePackageVideo(subtitles bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := s.pub.Video(r.Context(), actor(r), brandID(r), pathID(r, "packageID"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if subtitles {
			if v.SubtitlesUri == "" { // an External Finish has no sidecar file
				s.fail(w, r, access.ErrNotVisible)
				return
			}
			body, _, err := s.video.OpenSidecar(r.Context(), v.SubtitlesUri)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			defer body.Close()
			w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
			http.ServeContent(w, r, "", time.Time{}, body)
			return
		}
		body := s.video.OpenFile(r.Context(), v.Uri, v.SizeBytes)
		defer body.Close()
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, "", time.Time{}, body)
	}
}
