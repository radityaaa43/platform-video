package api

import (
	"encoding/json"
	"net/http"

	"github.com/radityaaa43/platform-video/internal/publication"
)

// postJSON is a Post (a live Publication Intent) with the latest reading of each metric. No cost is part of it.
func postJSON(p publication.Post) map[string]any {
	metrics := make([]map[string]any, len(p.Metrics))
	for n, m := range p.Metrics {
		metrics[n] = map[string]any{"metric": m.Metric, "reading": nil}
		if r := m.Reading; r != nil {
			reading := map[string]any{"value": r.Value, "source": r.Source, "measuredAt": r.MeasuredAt, "recordedAt": r.RecordedAt}
			if r.EnteredBy != "" {
				reading["enteredBy"] = r.EnteredBy
			}
			if r.Adapter != "" {
				reading["adapter"] = r.Adapter
			}
			metrics[n]["reading"] = reading
		}
	}
	return map[string]any{
		"brand": brandJSON{ID: p.Brand.ID, ClientID: p.Brand.ClientID, Name: p.Brand.Name}, "canEnterMetrics": p.CanEnterMetrics,
		"post": intentJSON(p.Intent), "metrics": metrics,
	}
}

func (s *server) getPost(w http.ResponseWriter, r *http.Request) {
	p, err := s.pub.GetPost(r.Context(), actor(r), brandID(r), pathID(r, "intentID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, postJSON(p))
}

// recordMetrics appends the Metric Snapshots of one manual entry; the answer is the Post with its new latest readings.
func (s *server) recordMetrics(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MeasuredAt string                     `json:"measuredAt"`
		Metrics    map[string]json.RawMessage `json:"metrics"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, err := s.pub.RecordMetrics(r.Context(), actor(r), brandID(r), pathID(r, "intentID"), publication.MetricsInput{MeasuredAt: in.MeasuredAt, Metrics: in.Metrics})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, postJSON(p))
}
