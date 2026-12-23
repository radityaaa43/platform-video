package api

import (
	"context"
	"net/http"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/notification"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/storyboard"
)

// Producer is what the API asks of production: queue a lock's Render Jobs, add an attempt at one Shot, and extend a
// stopped Shot's Generation Limit. cmd/api passes an insert-only production.Runner; the jobs are worked by cmd/worker.
type Producer interface {
	storyboard.Starter
	Regenerate(ctx context.Context, actor access.Actor, brandID, versionID, shotID int64, expressiveness string) (production.Attempt, error)
	ExtendLimit(ctx context.Context, actor access.Actor, brandID, shotID int64, step string, attempts int, expressiveness string) (production.Attempt, error)
}

func attemptJSON(a production.Attempt) map[string]any {
	out := map[string]any{"outcome": a.Outcome, "step": a.Step}
	if a.RenderJobID != 0 {
		out["renderJobId"], out["estimatedMicros"] = a.RenderJobID, a.EstimatedMicros
	}
	return out
}

// regenerateShot is Selective Regeneration: one more attempt at one Shot, or its stop at the Generation Limit. The body
// is optional; a talking Shot may ask for the calmer expressiveness "low".
func (s *server) regenerateShot(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Production == nil {
		writeError(w, http.StatusServiceUnavailable, "production_unavailable")
		return
	}
	var in struct {
		Expressiveness string `json:"expressiveness"`
	}
	if r.ContentLength != 0 && !decode(w, r, &in) {
		return
	}
	a, err := s.cfg.Production.Regenerate(r.Context(), actor(r), brandID(r), pathID(r, "versionID"), pathID(r, "shotID"), in.Expressiveness)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, attemptJSON(a))
}

// extendLimit is an Editor's audited extension of a stopped Shot's Generation Limit; it resumes the Shot.
func (s *server) extendLimit(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Production == nil {
		writeError(w, http.StatusServiceUnavailable, "production_unavailable")
		return
	}
	var in struct {
		Step           string `json:"step"`
		Attempts       int    `json:"attempts"`
		Expressiveness string `json:"expressiveness"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, err := s.cfg.Production.ExtendLimit(r.Context(), actor(r), brandID(r), pathID(r, "shotID"), in.Step, in.Attempts, in.Expressiveness)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, attemptJSON(a))
}

func (s *server) listNotifications(w http.ResponseWriter, r *http.Request) {
	in, err := s.notes.List(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items := make([]map[string]any, len(in.Items))
	for i, n := range in.Items {
		items[i] = notificationJSON(n)
	}
	writeJSON(w, http.StatusOK, map[string]any{"unread": in.Unread, "notifications": items})
}

func notificationJSON(n notification.Item) map[string]any {
	out := map[string]any{"id": n.ID, "kind": n.Kind, "brandId": n.BrandID, "brandName": n.BrandName, "campaignId": n.CampaignID, "campaignName": n.CampaignName, "adId": n.AdID, "variantId": n.VariantID,
		"variantPosition": n.VariantPosition, "createdAt": n.CreatedAt, "readAt": n.ReadAt}
	switch n.Kind {
	case notification.GenerationLimitReached:
		out["versionId"], out["shotId"], out["shotPosition"], out["step"] = n.VersionID, n.ShotID, n.ShotPosition, n.Step
	case notification.TakeFailed:
		out["versionId"], out["shotId"], out["shotPosition"] = n.VersionID, n.ShotID, n.ShotPosition
	case notification.PurgeDeadline:
		out["videoVersionId"], out["videoVersion"], out["stage"] = n.VideoVersionID, n.VideoVersion, n.Stage
	case notification.VideoFailed:
		out["videoVersionId"], out["videoVersion"] = n.VideoVersionID, n.VideoVersion
	default:
		out["packageId"], out["channel"], out["accountHandle"] = n.PackageID, n.Channel, n.AccountHandle
		if n.IntentID != 0 {
			out["intentId"] = n.IntentID
		}
	}
	return out
}

func (s *server) readNotification(w http.ResponseWriter, r *http.Request) {
	if err := s.notes.MarkRead(r.Context(), actor(r), pathID(r, "notificationID")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
