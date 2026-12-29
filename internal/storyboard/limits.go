package storyboard

import (
	"context"
	"strings"

	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// ShotProduction is where a Shot stands against its Generation Limit, and what one more attempt would cost. The estimate
// is information only and never gates the attempt (ADR 0013). Step is the limit's step type, or "voice" when the speech
// failed and comes first; no limit counts speech, so Limit is 0.
type ShotProduction struct {
	ShotID                     int64
	Step                       string
	Attempts, Limit            int
	AwaitingExtension          bool
	RegenerationEstimateMicros int64
}

// shotProductions fills the Generation Limit state of each Shot that makes something here (on Real Footage, only speech to buy again).
func (s *Service) shotProductions(ctx context.Context, q *db.Queries, brandID, versionID int64, shots []Shot, jobs []RenderJob, takes []Take) ([]ShotProduction, error) {
	m, err := mandate.InForce(ctx, q, brandID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListVersionShotLimits(ctx, db.ListVersionShotLimitsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	extra, awaiting := map[[2]any]int{}, map[int64]string{}
	for _, r := range rows {
		extra[[2]any{r.ShotID, r.Step}] = int(r.ExtraAttempts)
		if r.AwaitingExtension {
			awaiting[r.ShotID] = r.Step
		}
	}
	e := s.estimator()
	out := []ShotProduction{}
	for _, sh := range shots {
		plan := production.PlanFor(sh.ProductionRoute, sh.AudioMode)
		attempts := map[string]int{}
		still, audio, voicing := false, false, false
		for _, j := range jobs {
			if j.ShotID != sh.ID {
				continue
			}
			switch j.Step {
			case production.StepKeyframe:
				attempts[production.LimitKeyframe]++
			case production.StepVoice:
				attempts[production.StepVoice]++
				audio = audio || j.Status == "succeeded"
				voicing = voicing || j.Status != "succeeded" && j.Status != "failed" && j.Status != "cancelled"
			case production.StepTalkingVideo:
				attempts[production.LimitTalking]++
			default:
				attempts[production.LimitAction]++
			}
		}
		for _, t := range takes {
			still = still || t.ShotID == sh.ID && t.passedStill()
		}
		step := production.NextStep(plan, still, audio)
		if a, ok := awaiting[sh.ID]; ok {
			step = a
		}
		retryVoice := plan.Voice && attempts[production.StepVoice] > 0 && !audio && !voicing
		if retryVoice { // the speech comes first, even on a Shot stopped at another step's limit
			step = production.StepVoice
		}
		if step == "" {
			continue
		}
		est := e.EstimateKeyframeMicros(provider.Keyframe{})
		switch step {
		case production.LimitAction:
			est = e.EstimateActionMicros(provider.ActionVideo{Route: plan.Action, DurationSeconds: int(sh.DurationSeconds)})
		case production.LimitTalking:
			est = e.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: int64(sh.DurationSeconds) * 1000})
		}
		limit := production.Allowed(m.GenerationLimit, step) + extra[[2]any{sh.ID, step}]
		if retryVoice {
			est = e.EstimateVoiceMicros(provider.Speech{Model: provider.ElevenLabsModel, Text: strings.TrimSpace(sh.Dialogue)})
			limit = 0
		}
		out = append(out, ShotProduction{ShotID: sh.ID, Step: step, Attempts: attempts[step], AwaitingExtension: awaiting[sh.ID] == step,
			Limit: limit, RegenerationEstimateMicros: est})
	}
	return out, nil
}
