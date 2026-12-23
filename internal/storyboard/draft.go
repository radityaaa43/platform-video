package storyboard

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/rights"
)

// ScriptPlanner is the script planner Provider: it drafts the Shots of every Variant from the brief. Every call is
// paid and is made at most once per request; nothing here retries it, and an ambiguous outcome is left to the Editor.
// Tests and development use provider.Fake; PROVIDERS_LIVE=true drafts with provider.Claude (ADR-0015).
type ScriptPlanner interface {
	Name() string
	EstimateScriptMicros(provider.ScriptRequest) int64
	PlanScript(context.Context, provider.ScriptRequest) (provider.Script, error)
}

// ErrPlannerUnavailable means no script planner is configured, so "Draf dengan AI" cannot run.
var ErrPlannerUnavailable = errors.New("no script planner is configured")

// DraftError means the AI draft left nothing behind: no Ad, no Variant, no Shot. Code is "provider_failed" (the
// Provider refused), "outcome_unknown" (it may have run: check before trying again), "invalid_plan" (the draft broke a
// Shot rule) or "claims" (it cites Claims not approved and valid for the SKUs; ClaimIDs lists them).
type DraftError struct {
	Code     string
	ClaimIDs []int64
	Err      error
}

func (e *DraftError) Error() string { return "ai draft " + e.Code }
func (e *DraftError) Unwrap() error { return e.Err }

// drafted is a planner answer that passed every check, ready to be saved with the Ad.
type drafted struct {
	id        int64 // the storyboard_drafts row, committed before the paid call
	script    provider.Script
	planner   string
	estimated int64
}

// draft asks the planner for a storyboard and checks it. It runs before the transaction that saves the Ad, so no
// connection is held during the paid call; a failure is recorded on its own, with the cost known so far.
func (s *Service) draft(ctx context.Context, actor access.Actor, brandID, campaignID int64, in CreateInput) (*drafted, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ManageStoryboards); err != nil {
		return nil, err
	}
	brief, err := q.GetCampaignDraftBrief(ctx, db.GetCampaignDraftBriefParams{ID: campaignID, BrandID: brandID})
	if err != nil {
		return nil, notFound(err)
	}
	if _, err := clean(in); err != nil {
		return nil, err
	}
	if s.Planner == nil {
		return nil, ErrPlannerUnavailable
	}
	skus, err := q.ListCampaignSKUNames(ctx, db.ListCampaignSKUNamesParams{CampaignID: campaignID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	req := provider.ScriptRequest{
		CoreMessage: strings.TrimSpace(in.CoreMessage), Variants: in.Variants, Goal: brief.Goal, Audience: brief.Audience,
		Language: brief.Language, Tone: brief.Tone, CTA: brief.Cta, Target: int(brief.TargetDurationSeconds),
		Character: brief.CharacterName, Subject: brief.Subject, Persona: brief.Persona, Description: brief.PhysicalDescription,
	}
	var products []string
	for _, k := range skus {
		req.SKUs = append(req.SKUs, k.ProductName+" - "+k.Name)
		if !slices.Contains(products, k.ProductName) {
			products = append(products, k.ProductName)
		}
	}
	req.Category = strings.Join(products, ", ")
	scenes, err := q.ListShotSceneChoices(ctx, brandID)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, sc := range scenes { // newest version of each Scene first
		if !seen[sc.SceneID] {
			seen[sc.SceneID] = true
			req.Scenes = append(req.Scenes, provider.ScriptScene{VersionID: sc.ID, Name: sc.Name})
		}
	}
	// A Claim is offered only when it is approved and valid for every SKU of the Campaign.
	offered := map[int64]bool{}
	if len(skus) > 0 {
		rs := &rights.Service{Pool: s.Pool, Now: s.Now}
		all, err := rs.ListClaims(ctx, actor, brandID)
		if err != nil {
			return nil, err
		}
		for _, c := range all.Claims {
			valid := true
			for _, k := range skus {
				v, err := rs.ClaimValidity(ctx, actor, brandID, c.ID, k.ID, time.Time{})
				if err != nil {
					return nil, err
				}
				valid = valid && v.Valid
			}
			if valid {
				offered[c.ID] = true
				req.Claims = append(req.Claims, provider.ScriptClaim{ID: c.ID, Text: c.Versions[0].Text})
			}
		}
	}

	// The operation and its estimate are committed before the paid call, so no later failure can hide the call.
	d := &drafted{planner: s.Planner.Name(), estimated: s.Planner.EstimateScriptMicros(req)}
	if d.id, err = q.InsertStoryboardDraft(ctx, db.InsertStoryboardDraftParams{BrandID: brandID, CampaignID: campaignID, Provider: d.planner, EstimatedCostMicros: d.estimated, CreatedBy: actor.UserID}); err != nil {
		return nil, err
	}
	script, err := s.Planner.PlanScript(ctx, req)
	if err != nil {
		code := "provider_failed"
		if errors.Is(err, provider.ErrAmbiguous) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			code = "outcome_unknown"
		}
		return nil, s.failDraft(ctx, actor, brandID, campaignID, d, &DraftError{Code: code, Err: err})
	}
	d.script = script
	if d.script.CostSource != "provider" {
		d.script.CostSource = "estimate"
	}
	// The Provider charged: commit the actual cost now, whether or not the draft is then accepted and saved.
	if err := q.CompleteStoryboardDraft(context.WithoutCancel(ctx), db.CompleteStoryboardDraftParams{ID: d.id, BrandID: brandID, Model: script.Model, ActualCostMicros: pgtype.Int8{Int64: script.CostMicros, Valid: true}, CostSource: pgtype.Text{String: d.script.CostSource, Valid: true}}); err != nil {
		return nil, err
	}
	if err := checkScript(req, script, offered); err != nil {
		return nil, s.failDraft(ctx, actor, brandID, campaignID, d, err)
	}
	return d, nil
}

// failDraft closes the operation as failed, with its audit entry, then returns err. The actual cost, if the Provider
// answered, is already on the row.
func (s *Service) failDraft(ctx context.Context, actor access.Actor, brandID, campaignID int64, d *drafted, err *DraftError) error {
	ctx = context.WithoutCancel(ctx) // the record must survive a client that gave up
	rec := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.FailStoryboardDraft(ctx, db.FailStoryboardDraftParams{ID: d.id, BrandID: brandID, FailureCode: pgtype.Text{String: err.Code, Valid: true}}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "storyboard.draft_failed", Brand: brandID, SubjectType: "campaign", SubjectID: campaignID, Metadata: map[string]string{"code": err.Code}})
	})
	if rec != nil {
		return rec
	}
	return err
}

// checkScript refuses a draft that breaks a Shot rule, or cites a Claim that was not offered (not approved, or not
// valid for the SKU). Nothing is saved from a refused draft. The seconds are not checked: fitScript corrects them.
func checkScript(req provider.ScriptRequest, sc provider.Script, offered map[int64]bool) *DraftError {
	bad := &DraftError{Code: "invalid_plan"}
	if sc.CostMicros < 0 || len(sc.Variants) != req.Variants || len(sc.Shared) != 3 {
		return bad
	}
	scenes := map[int64]bool{}
	for _, s := range req.Scenes {
		scenes[s.VersionID] = true
	}
	var cited []int64
	check := func(s provider.ScriptShot, role string) bool {
		cited = append(cited, s.ClaimIDs...)
		return s.Role == role && slices.Contains(framings, s.Framing) && slices.Contains(audioModes, s.AudioMode) &&
			utf8.RuneCountInString(s.Action) <= 1000 && utf8.RuneCountInString(s.Dialogue) <= 1000 && (s.SceneVersionID == 0 || scenes[s.SceneVersionID])
	}
	for i, role := range []string{"product_reveal", "demonstration", "result_detail"} {
		if !check(sc.Shared[i], role) {
			return bad
		}
	}
	hooks, ctas := map[string]bool{}, map[string]bool{}
	for _, v := range sc.Variants {
		if !check(v.Hook, "hook") || !check(v.CTA, "cta") {
			return bad
		}
		hooks[strings.ToLower(strings.TrimSpace(v.Hook.Dialogue))] = true
		ctas[strings.ToLower(strings.TrimSpace(v.CTA.Dialogue))] = true
	}
	if len(hooks) != req.Variants || len(ctas) != req.Variants { // each Variant tests its own opening and ending
		return bad
	}
	slices.Sort(cited)
	cited = slices.Compact(cited)
	if notApproved := slices.DeleteFunc(cited, func(id int64) bool { return offered[id] }); len(notApproved) > 0 {
		return &DraftError{Code: "claims", ClaimIDs: notApproved}
	}
	return nil
}

// fitScript makes every Variant of a checked draft total target seconds, whatever the planner answered. The shared Shots
// are fitted with the first Variant's hook and CTA; each other Variant then meets the target with its own two alone.
// A Campaign targets 5 to 180 seconds (campaigns.target_duration_seconds), which five Shots always reach.
func fitScript(target int, sc *provider.Script) {
	all := []*int{&sc.Variants[0].Hook.Seconds}
	for i := range sc.Shared {
		all = append(all, &sc.Shared[i].Seconds)
	}
	spread(target, append(all, &sc.Variants[0].CTA.Seconds)...)
	for _, s := range sc.Shared {
		target -= s.Seconds
	}
	for i := range sc.Variants[1:] {
		v := &sc.Variants[i+1]
		spread(target, &v.Hook.Seconds, &v.CTA.Seconds)
	}
}

// Draft is what an AI draft cost; only Agency staff roles get it (access.ReadProduction).
type Draft struct {
	Provider, Model               string
	EstimatedMicros, ActualMicros int64
}
