package api

import (
	"net/http"
	"time"

	"github.com/radityaaa43/platform-video/internal/mandate"
)

type mandatePersonJSON struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type generationLimitJSON struct {
	StillsMin              int `json:"stillsMin"`
	StillsMax              int `json:"stillsMax"`
	TalkingTakes           int `json:"talkingTakes"`
	ActionCorrectionRounds int `json:"actionCorrectionRounds"`
}

type mandateVersionJSON struct {
	Version               int                 `json:"version"`
	CreatedAt             string              `json:"createdAt"`
	CreatedBy             *string             `json:"createdBy"`
	ApprovalAndQCRequired bool                `json:"approvalAndQcRequired"`
	ApprovalPolicy        string              `json:"approvalPolicy"`
	SegregationOfDuties   bool                `json:"segregationOfDuties"`
	AutoPublication       bool                `json:"autoPublication"`
	GenerationLimit       generationLimitJSON `json:"generationLimit"`
	BrandApprovers        []mandatePersonJSON `json:"brandApprovers"`
	Publishers            []mandatePersonJSON `json:"publishers"`
}

func toPeopleJSON(ps []mandate.Person) []mandatePersonJSON {
	out := make([]mandatePersonJSON, len(ps))
	for i, p := range ps {
		out[i] = mandatePersonJSON{ID: p.ID, Email: p.Email}
	}
	return out
}

func toMandateVersionJSON(v mandate.Version) mandateVersionJSON {
	out := mandateVersionJSON{
		Version: v.Number, CreatedAt: v.CreatedAt.UTC().Format(time.RFC3339),
		ApprovalAndQCRequired: v.ApprovalAndQCRequired, ApprovalPolicy: v.ApprovalPolicy,
		SegregationOfDuties: v.SegregationOfDuties, AutoPublication: v.AutoPublication,
		GenerationLimit: generationLimitJSON(v.GenerationLimit),
		BrandApprovers:  toPeopleJSON(v.BrandApprovers), Publishers: toPeopleJSON(v.Publishers),
	}
	if v.CreatedBy != "" {
		out.CreatedBy = &v.CreatedBy
	}
	return out
}

func (s *server) getMandate(w http.ResponseWriter, r *http.Request) {
	v, err := s.man.Get(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":           brandJSON{ID: v.Brand.ID, ClientID: v.Brand.ClientID, Name: v.Brand.Name},
		"canManage":       v.CanManage,
		"version":         toMandateVersionJSON(v.Version),
		"accountManagers": append([]string{}, v.AccountManagers...), // never null
		"candidates": map[string]any{
			"brandApprovers": toPeopleJSON(v.Candidates.BrandApprovers),
			"publishers":     toPeopleJSON(v.Candidates.Publishers),
		},
	})
}

func (s *server) listMandateVersions(w http.ResponseWriter, r *http.Request) {
	versions, err := s.man.Versions(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]mandateVersionJSON, len(versions))
	for i, v := range versions {
		out[i] = toMandateVersionJSON(v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": out})
}

func (s *server) changeMandate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseVersion           int                 `json:"baseVersion"`
		ApprovalAndQCRequired bool                `json:"approvalAndQcRequired"`
		ApprovalPolicy        string              `json:"approvalPolicy"`
		SegregationOfDuties   bool                `json:"segregationOfDuties"`
		AutoPublication       bool                `json:"autoPublication"`
		GenerationLimit       generationLimitJSON `json:"generationLimit"`
		BrandApproverIDs      []int64             `json:"brandApproverIds"`
		PublisherIDs          []int64             `json:"publisherIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := s.man.Change(r.Context(), actor(r), brandID(r), mandate.Change{
		BaseVersion: in.BaseVersion, ApprovalAndQCRequired: in.ApprovalAndQCRequired, ApprovalPolicy: in.ApprovalPolicy,
		SegregationOfDuties: in.SegregationOfDuties, AutoPublication: in.AutoPublication,
		GenerationLimit:  mandate.GenerationLimit(in.GenerationLimit),
		BrandApproverIDs: in.BrandApproverIDs, PublisherIDs: in.PublisherIDs,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toMandateVersionJSON(v))
}
