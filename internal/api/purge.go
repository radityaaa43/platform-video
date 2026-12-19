package api

import (
	"net/http"
	"time"

	"github.com/radityaaa43/platform-video/internal/purge"
)

func countsJSON(counts []purge.Count) []map[string]any {
	out := make([]map[string]any, len(counts))
	for i, c := range counts {
		out[i] = map[string]any{"kind": c.Kind, "count": c.Count}
	}
	return out
}

// previewVideoVersionPurge says what the Purge of a Video Version would delete. Agency Admin only.
func (s *server) previewVideoVersionPurge(w http.ResponseWriter, r *http.Request) {
	p, err := s.purge.PreviewVideoVersion(r.Context(), actor(r), brandID(r), pathID(r, "videoVersionID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	posts := make([]map[string]any, len(p.LivePosts))
	for i, l := range p.LivePosts {
		posts[i] = map[string]any{"intentId": l.IntentID, "channel": l.Channel, "handle": l.Handle, "publishedAt": l.PublishedAt.Time, "takedownTask": nil}
		if l.TakedownTaskID.Valid {
			posts[i]["takedownTask"] = map[string]any{"id": l.TakedownTaskID.Int64, "status": l.TakedownStatus.String}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": p.Name, "purgeState": p.State, "objects": countsJSON(p.Objects), "unsentIntents": p.UnsentIntents, "livePosts": posts})
}

// openPurgeTakedownTask opens a Takedown Task for a live Post from the Purge confirmation. Agency Admin only.
func (s *server) openPurgeTakedownTask(w http.ResponseWriter, r *http.Request) {
	id, err := s.pub.OpenPurgeTakedownTask(r.Context(), actor(r), brandID(r), pathID(r, "intentID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "intentId": pathID(r, "intentID"), "status": "open"})
}

// purgeVideoVersion deletes the media of a Video Version once its exact name is typed. Agency Admin only.
func (s *server) purgeVideoVersion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := s.purge.PurgeVideoVersion(r.Context(), actor(r), brandID(r), pathID(r, "videoVersionID"), in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": countsJSON(res.Objects), "objectsRemoved": res.ObjectsRemoved})
}

// previewBrandPurge says what the Purge of a whole Brand would delete. Agency Admin only.
func (s *server) previewBrandPurge(w http.ResponseWriter, r *http.Request) {
	p, err := s.purge.PreviewBrand(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": p.Name, "purgeState": p.State, "objects": countsJSON(p.Objects), "unsentIntents": p.UnsentIntents, "livePosts": []any{}})
}

// purgeBrand deletes every media file of a Brand once its exact name is typed. Agency Admin only.
func (s *server) purgeBrand(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := s.purge.PurgeBrand(r.Context(), actor(r), brandID(r), in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": countsJSON(res.Objects), "objectsRemoved": res.ObjectsRemoved})
}

// purgeReady lists what is due for a Purge: Brands whose Client Retention Policy has passed and Video Versions from day 5 of their Purge
// Deadline. Agency Admin only.
func (s *server) purgeReady(w http.ResponseWriter, r *http.Request) {
	ready, err := s.purge.Ready(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	brands := make([]map[string]any, len(ready.Brands))
	for i, b := range ready.Brands {
		brands[i] = map[string]any{"brandId": b.BrandID, "brandName": b.BrandName, "clientId": b.ClientID, "clientName": b.ClientName,
			"reason": b.Reason, "dueDate": b.DueDate.Format(time.DateOnly)}
	}
	vvs := make([]map[string]any, len(ready.VideoVersions))
	for i, v := range ready.VideoVersions {
		vvs[i] = map[string]any{"brandId": v.BrandID, "brandName": v.BrandName, "clientName": v.ClientName, "videoVersionId": v.ID,
			"version": v.Version, "reason": v.Reason, "purgeDeadline": v.Deadline.UTC().Format(time.RFC3339)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"brands": brands, "videoVersions": vvs})
}
