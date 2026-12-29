package api

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/radityaaa43/platform-video/internal/publication"
	"github.com/radityaaa43/platform-video/internal/tiktok"
)

// intentJSON is a Publication Intent with why it was held, the Takedown Tasks it caused and each send attempt. No token is part of it.
func intentJSON(i publication.Intent) map[string]any {
	holds := make([]map[string]any, len(i.Holds))
	for n, h := range i.Holds {
		holds[n] = map[string]any{"reason": h.Reason, "createdAt": h.CreatedAt}
	}
	tasks := make([]map[string]any, len(i.Takedowns))
	for n, t := range i.Takedowns {
		tasks[n] = map[string]any{"id": t.ID, "reasons": t.Reasons, "externalPostId": t.ExternalPostID, "status": t.Status, "createdAt": t.CreatedAt}
		if t.CompletedAt != nil {
			tasks[n]["completedAt"] = *t.CompletedAt
		}
	}
	attempts := make([]map[string]any, len(i.Attempts))
	for n, a := range i.Attempts {
		attempts[n] = map[string]any{"number": a.Number, "operationId": a.OperationID, "startedAt": a.StartedAt}
		if a.Outcome != "" {
			attempts[n]["outcome"] = a.Outcome
		}
		if a.FinishedAt != nil {
			attempts[n]["finishedAt"] = *a.FinishedAt
		}
	}
	out := map[string]any{
		"id": i.ID, "packageId": i.PackageID, "packageVersionId": i.PackageVersionID, "version": i.Version,
		"account":     map[string]any{"id": i.AccountID, "channel": i.Channel, "handle": i.Handle},
		"variant":     map[string]any{"id": i.VariantID, "position": i.VariantPosition, "adId": i.AdID, "coreMessage": i.CoreMessage, "campaignId": i.CampaignID, "campaignName": i.CampaignName},
		"localTime":   i.LocalTime.Time.Format("2006-01-02T15:04"),
		"timeZone":    i.TimeZone,
		"scheduledAt": i.ScheduledAt.Time.UTC(), "status": i.Status, "publicationStatus": i.PublicationStatus(), "operationId": i.OperationID, "createdAt": i.CreatedAt.Time,
		"holds": holds, "takedownTasks": tasks, "attempts": attempts, "automatic": i.Automatic,
	}
	if i.ExternalPostID.Valid {
		out["externalPostId"] = i.ExternalPostID.String
	}
	if i.PublishedAt.Valid {
		out["publishedAt"] = i.PublishedAt.Time.UTC()
	}
	if m := i.ManualProof; m != nil {
		out["manualProof"] = map[string]any{"postLink": m.PostLink, "postedAt": m.PostedAt.UTC(), "recordedAt": m.RecordedAt.UTC()}
	}
	return out
}

// scheduleIntent plans the newest version of a package for its account at a local time.
func (s *server) scheduleIntent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		LocalTime string `json:"localTime"`
		TimeZone  string `json:"timeZone"`
	}
	if !decode(w, r, &in) {
		return
	}
	i, err := s.pub.Schedule(r.Context(), actor(r), brandID(r), pathID(r, "packageID"), publication.ScheduleInput{LocalTime: in.LocalTime, TimeZone: in.TimeZone})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, intentJSON(i))
}

// rescheduleIntent moves a scheduled intent to another local time.
func (s *server) rescheduleIntent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		LocalTime string `json:"localTime"`
		TimeZone  string `json:"timeZone"`
	}
	if !decode(w, r, &in) {
		return
	}
	i, err := s.pub.Reschedule(r.Context(), actor(r), brandID(r), pathID(r, "intentID"), publication.ScheduleInput{LocalTime: in.LocalTime, TimeZone: in.TimeZone})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, intentJSON(i))
}

// cancelIntent ends an intent before its post is sent.
func (s *server) cancelIntent(w http.ResponseWriter, r *http.Request) {
	i, err := s.pub.Cancel(r.Context(), actor(r), brandID(r), pathID(r, "intentID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, intentJSON(i))
}

func (s *server) listIntents(w http.ResponseWriter, r *http.Request) {
	list, err := s.pub.ListIntents(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	intents := make([]map[string]any, len(list.Intents))
	for n, i := range list.Intents {
		intents[n] = intentJSON(i)
	}
	writeJSON(w, http.StatusOK, map[string]any{"brand": brandJSON{ID: list.Brand.ID, ClientID: list.Brand.ClientID, Name: list.Brand.Name}, "canSchedule": list.CanSchedule, "autoPublication": list.AutoPublication, "intents": intents})
}

// retryIntent asks the publish worker to settle an uncertain or failed intent; the answer is 202 because the worker does it.
func (s *server) retryIntent(w http.ResponseWriter, r *http.Request) {
	i, err := s.pub.Retry(r.Context(), actor(r), brandID(r), pathID(r, "intentID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, intentJSON(i))
}

// completeTakedown records that a person took the material of a Takedown Task down.
func (s *server) completeTakedown(w http.ResponseWriter, r *http.Request) {
	i, err := s.pub.CompleteTakedown(r.Context(), actor(r), brandID(r), pathID(r, "taskID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, intentJSON(i))
}

// sweepLive opens a Takedown Task for live posts that just lost a Claim or a Usage Grant. The revocation has happened already, so
// a failure here is logged, not answered; the publish worker's own sweep tries again.
func (s *server) sweepLive(r *http.Request) {
	if err := s.pub.SweepLive(r.Context(), brandID(r)); err != nil {
		slog.ErrorContext(r.Context(), "sweeping live posts", "brand_id", brandID(r), "error", err)
	}
}

// downloadUploadPackage streams the upload-ready package of a manual channel (video, caption, SRT, instructions) as a zip. The policy and
// revalidation run on every call.
func (s *server) downloadUploadPackage(w http.ResponseWriter, r *http.Request) {
	p, err := s.pub.UploadPackage(r.Context(), actor(r), brandID(r), pathID(r, "intentID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := s.video.OpenFile(r.Context(), p.Video.Uri, p.Video.SizeBytes)
	defer body.Close()
	var srt io.Reader // stays a nil interface when the video has no SRT
	if p.Video.SrtUri != "" {
		f, _, err := s.video.OpenSidecar(r.Context(), p.Video.SrtUri) // before the headers, so a failure is still an answer
		if err != nil {
			s.fail(w, r, err)
			return
		}
		defer f.Close()
		srt = f
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="paket-posting-%d.zip"`, pathID(r, "intentID")))
	if err := tiktok.WriteUploadPackage(w, body, srt, p.Caption, p.CoverMs); err != nil {
		slog.ErrorContext(r.Context(), "writing an upload package", "intent_id", pathID(r, "intentID"), "error", err) // the answer has begun: it cannot change
	}
}

// recordUploadProof records the post link and time of a package the Publisher uploaded by hand; the intent becomes published.
func (s *server) recordUploadProof(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PostLink string `json:"postLink"`
		PostedAt string `json:"postedAt"`
	}
	if !decode(w, r, &in) {
		return
	}
	i, err := s.pub.RecordUploadProof(r.Context(), actor(r), brandID(r), pathID(r, "intentID"), in.PostLink, in.PostedAt)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, intentJSON(i))
}
