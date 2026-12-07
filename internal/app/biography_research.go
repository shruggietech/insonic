// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/library"
)

const biographyWork = "speakers.biography-research"
const biographySetting = "speaker-biography-research"

type biographyPolicy struct {
	Mode          string                    `json:"mode"`
	StaleDays     int                       `json:"stale_days"`
	MaxRunCalls   int                       `json:"max_run_calls"`
	MaxRunMS      int                       `json:"max_run_ms"`
	Configuration *biography.ResearchConfig `json:"configuration,omitempty"`
}

type biographyPolicyInput struct {
	Expected *int64                    `json:"expected_revision"`
	Mode     string                    `json:"mode"`
	Stale    int                       `json:"stale_days,omitempty"`
	Calls    int                       `json:"max_run_calls,omitempty"`
	TimeMS   int                       `json:"max_run_ms,omitempty"`
	Config   *biography.ResearchConfig `json:"configuration,omitempty"`
}

type biographySelection struct {
	RecordingID  string   `json:"recording_id,omitempty"`
	SpeakerIDs   []string `json:"speaker_ids,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	ExpectedPlan string   `json:"expected_plan,omitempty"`
}

type biographyElectionSubject struct {
	SpeakerID string `json:"speaker_id"`
	Expected  int64  `json:"expected_biography_revision"`
	Name      string `json:"name"`
}

type biographyPersonResult struct {
	SpeakerID string                   `json:"speaker_id"`
	State     string                   `json:"state"`
	Revision  int64                    `json:"revision,omitempty"`
	Error     string                   `json:"error,omitempty"`
	Usage     *biography.ResearchUsage `json:"usage,omitempty"`
}

type biographyElection struct {
	Selection     biographySelection         `json:"selection"`
	Mode          string                     `json:"mode"`
	Configuration *biography.ResearchConfig  `json:"configuration,omitempty"`
	MaxRunCalls   int                        `json:"max_run_calls"`
	MaxRunMS      int                        `json:"max_run_ms"`
	Subjects      []biographyElectionSubject `json:"subjects"`
	Items         []biographyPersonResult    `json:"items"`
	PlanDigest    string                     `json:"plan_digest,omitempty"`
}

func biographyMode(mode string) bool {
	return slices.Contains([]string{"off", "saved-only", "missing-or-stale"}, mode)
}

func (a *App) biographyPolicy(ctx context.Context, recordingID string) (policy biographyPolicy, localMode string, revision int64, err error) {
	policy = biographyPolicy{Mode: "off", StaleDays: 180, MaxRunCalls: 12, MaxRunMS: 600000}
	raw, defaultRevision, err := a.Catalog.NamedSetting(ctx, biographySetting)
	if err != nil {
		return policy, "", 0, err
	}
	if len(raw) != 0 && strictPayload(raw, &policy) != nil {
		return policy, "", 0, contracts.Fail("conflict")
	}
	if recordingID == "" {
		return policy, policy.Mode, defaultRevision, nil
	}
	localMode, revision, err = a.biographyRecordingMode(ctx, recordingID)
	if err == nil && localMode != "inherit" {
		policy.Mode = localMode
	}
	return policy, localMode, revision, err
}

func (a *App) biographyRecordingMode(ctx context.Context, recordingID string) (string, int64, error) {
	raw, revision, err := a.Catalog.NamedSetting(ctx, biographySetting+"-"+recordingID)
	if err != nil {
		return "", 0, err
	}
	localMode := "inherit"
	if len(raw) != 0 && strictPayload(raw, &localMode) != nil {
		return "", 0, contracts.Fail("conflict")
	}
	return localMode, revision, nil
}

func (a *App) biographyPolicyRequest(req contracts.Request) (any, error) {
	if req.ItemID != "" {
		if _, err := a.Catalog.Library(a.ctx, req.ItemID); err != nil {
			return nil, err
		}
	}
	if len(req.Data) != 0 {
		var input biographyPolicyInput
		if strictPayload(req.Data, &input) != nil || input.Expected == nil || *input.Expected < 0 {
			return nil, contracts.Fail("invalid_request")
		}
		key := biographySetting
		var value any
		if req.ItemID != "" {
			if !(input.Mode == "inherit" || biographyMode(input.Mode)) || input.Config != nil || input.Stale != 0 || input.Calls != 0 || input.TimeMS != 0 {
				return nil, contracts.Fail("invalid_request")
			}
			key += "-" + req.ItemID
			value = input.Mode
		} else {
			if !biographyMode(input.Mode) || input.Stale < 0 || input.Stale > 3650 || input.Calls < 0 || input.Calls > 60 || input.TimeMS < 0 || input.TimeMS > 1200000 {
				return nil, contracts.Fail("invalid_request")
			}
			policy := biographyPolicy{Mode: input.Mode, StaleDays: input.Stale, MaxRunCalls: input.Calls, MaxRunMS: input.TimeMS}
			if policy.StaleDays == 0 {
				policy.StaleDays = 180
			}
			if policy.MaxRunCalls == 0 {
				policy.MaxRunCalls = 12
			}
			if policy.MaxRunMS == 0 {
				policy.MaxRunMS = 600000
			}
			if input.Config != nil {
				config, err := biography.NormalizeResearchConfig(*input.Config)
				if err != nil {
					return nil, err
				}
				policy.Configuration = &config
			}
			if policy.Mode == "missing-or-stale" && policy.Configuration == nil {
				return nil, contracts.Fail("invalid_request")
			}
			value = policy
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		if _, err = a.Catalog.PutNamedSetting(a.ctx, req.RequestID, key, *input.Expected, raw); err != nil {
			return nil, err
		}
	}
	policy, mode, rev, err := a.biographyPolicy(a.ctx, req.ItemID)
	return map[string]any{"policy": policy, "selected_mode": mode, "revision": rev}, err
}

func (a *App) biographyPlan(ctx context.Context, selection biographySelection) (biographyElection, error) {
	policy, _, _, err := a.biographyPolicy(ctx, selection.RecordingID)
	if err != nil {
		return biographyElection{}, err
	}
	if selection.Mode != "" {
		policy.Mode = selection.Mode
	}
	plan := newBiographyElection(selection, policy)
	speakers := selection.SpeakerIDs
	if selection.RecordingID != "" {
		roster, rosterErr := a.Catalog.Roster(ctx, selection.RecordingID)
		if rosterErr != nil {
			return plan, rosterErr
		}
		if len(speakers) == 0 {
			for _, person := range roster.Members {
				speakers = append(speakers, person.ID)
			}
		}
	}
	err = a.addBiographyPeople(ctx, &plan, speakers, policy, make(map[string]bool))
	plan.PlanDigest = digestJSON(plan)
	return plan, err
}

func newBiographyElection(selection biographySelection, policy biographyPolicy) biographyElection {
	selection.ExpectedPlan = ""
	return biographyElection{Selection: selection, Mode: policy.Mode, Configuration: policy.Configuration,
		MaxRunCalls: policy.MaxRunCalls, MaxRunMS: policy.MaxRunMS,
		Subjects: []biographyElectionSubject{}, Items: []biographyPersonResult{}}
}

func (a *App) addBiographyPeople(ctx context.Context, plan *biographyElection, ids []string, policy biographyPolicy, seen map[string]bool) error {
	cutoff := time.Now().UTC().AddDate(0, 0, -policy.StaleDays)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if len(plan.Items) == 100 {
			return contracts.Fail("input_limit")
		}
		identity, err := a.Catalog.Speaker(ctx, id)
		if err != nil {
			return err
		}
		item := biographyPersonResult{SpeakerID: id, State: "off"}
		if policy.Mode != "off" {
			saved, err := a.Catalog.SpeakerBiography(ctx, id)
			if err != nil && contracts.SafeError(err).Code != "not_found" {
				return err
			}
			item.Revision, item.State = saved.Revision, "missing"
			if saved.Revision != 0 {
				item.State = "saved"
			}
			refresh := policy.Mode == "refresh"
			if policy.Mode == "missing-or-stale" {
				refresh, err = a.biographyStale(ctx, saved, cutoff)
				if err != nil {
					return err
				}
			}
			if refresh {
				item.State = "research"
				if policy.Configuration == nil {
					item.State = "provider-not-configured"
				} else if (len(plan.Subjects)+1)*policy.Configuration.MaxProviderCalls > plan.MaxRunCalls {
					item.State = "deferred-budget"
				} else {
					plan.Subjects = append(plan.Subjects, biographyElectionSubject{id, saved.Revision, identity.Speaker.Name})
				}
			}
		}
		plan.Items = append(plan.Items, item)
	}
	return nil
}

func (a *App) biographyStale(ctx context.Context, saved catalog.SpeakerBiography, cutoff time.Time) (bool, error) {
	if saved.Revision == 0 {
		return true, nil
	}
	var record struct {
		UpdatedAt string `json:"updated_at"`
	}
	_ = json.Unmarshal(saved.Biography, &record)
	updated, _ := time.Parse(time.RFC3339, record.UpdatedAt)
	refreshed, err := a.Catalog.SpeakerBiographyResearch(ctx, saved.ID)
	if err != nil {
		return false, err
	}
	if t, parseErr := time.Parse(time.RFC3339, refreshed.RefreshedAt); parseErr == nil && t.After(updated) {
		updated = t
	}
	return updated.Before(cutoff), nil
}

func (a *App) biographyElectionRequest(req contracts.Request) (any, error) {
	var input biographySelection
	if strictPayload(req.Data, &input) != nil || len(input.SpeakerIDs) > 100 || (input.RecordingID == "" && len(input.SpeakerIDs) == 0) ||
		(input.RecordingID != "" && !contracts.ValidID(input.RecordingID)) ||
		(input.Mode != "" && input.Mode != "refresh" && !biographyMode(input.Mode)) ||
		(input.ExpectedPlan != "" && len(input.ExpectedPlan) != 64) {
		return nil, contracts.Fail("invalid_request")
	}
	for _, id := range input.SpeakerIDs {
		if !contracts.ValidID(id) {
			return nil, contracts.Fail("invalid_request")
		}
	}
	if req.Operation == biographyWork {
		if prior, err := a.Catalog.Work(a.ctx, req.RequestID); err == nil {
			var frozen biographyElection
			if prior.Kind != biographyWork || strictPayload(prior.Payload, &frozen) != nil || frozen.Selection.RecordingID != input.RecordingID || frozen.Selection.Mode != input.Mode || !slices.Equal(frozen.Selection.SpeakerIDs, input.SpeakerIDs) || (input.ExpectedPlan != "" && frozen.PlanDigest != input.ExpectedPlan) {
				return nil, contracts.Fail("conflict")
			}
			return biographyWorkView(prior), nil
		} else if contracts.SafeError(err).Code != "not_found" {
			return nil, err
		}
	}
	plan, err := a.biographyPlan(a.ctx, input)
	if err != nil {
		return nil, err
	}
	if input.ExpectedPlan != "" && input.ExpectedPlan != plan.PlanDigest {
		return nil, contracts.Condition("conflict", "revision_stale")
	}
	if req.Operation != biographyWork || len(plan.Subjects) == 0 {
		return plan, nil
	}
	work, err := a.enqueueBiography(a.ctx, req.RequestID, plan)
	if err == nil {
		a.recoverWork()
	}
	return biographyWorkView(work), err
}

func (a *App) enqueueBiography(ctx context.Context, id string, plan biographyElection) (catalog.Work, error) {
	raw, err := json.Marshal(plan)
	if err != nil {
		return catalog.Work{}, err
	}
	return a.Catalog.EnqueueWork(ctx, id, biographyWork, raw)
}

func (a *App) enqueueImportBiographies(ctx context.Context, claim catalog.Work, result library.ImportResult) library.ImportResult {
	id := library.DerivedID(claim.ID, "speaker-biography-research")
	if work, err := a.Catalog.Work(ctx, id); err == nil && work.Kind == biographyWork {
		result.BiographyWorkID = id
		return result
	}
	policy, _, _, err := a.biographyPolicy(ctx, "")
	if err != nil {
		result.BiographyState = "policy-unavailable"
		return result
	}
	if policy.Configuration == nil {
		return result
	}
	plan := newBiographyElection(biographySelection{}, policy)
	seen := make(map[string]bool)
	for _, item := range result.Items {
		if (item.State != "admitted" && item.State != "replaced") || !contracts.ValidID(item.MediaID) {
			continue
		}
		mode, _, err := a.biographyRecordingMode(ctx, item.MediaID)
		if err != nil {
			result.BiographyState = "policy-unavailable"
			continue
		}
		effective := policy
		if mode != "inherit" {
			effective.Mode = mode
		}
		if effective.Mode != "missing-or-stale" {
			continue
		}
		roster, err := a.Catalog.Roster(ctx, item.MediaID)
		if err != nil && contracts.SafeError(err).Code == "not_found" {
			continue
		}
		if err != nil {
			result.BiographyState = "roster-unavailable"
			continue
		}
		ids := make([]string, 0, len(roster.Members))
		for _, speaker := range roster.Members {
			ids = append(ids, speaker.ID)
		}
		if err = a.addBiographyPeople(ctx, &plan, ids, effective, seen); err != nil {
			result.BiographyState = "selection-incomplete"
			break
		}
	}
	if len(plan.Subjects) > 0 {
		plan.Mode = "missing-or-stale"
		plan.PlanDigest = digestJSON(plan)
		if _, err := a.enqueueBiography(ctx, id, plan); err == nil {
			result.BiographyWorkID = id
		} else {
			result.BiographyState = "research-not-queued"
		}
	}
	return result
}

func (a *App) processBiographyResearch(parent context.Context, claim catalog.Work) (any, error) {
	var plan biographyElection
	if strictPayload(claim.Payload, &plan) != nil || plan.Configuration == nil || len(plan.Subjects) == 0 ||
		plan.MaxRunCalls < 2 || plan.MaxRunCalls > 60 || plan.MaxRunMS < 1 || plan.MaxRunMS > 1200000 {
		return nil, contracts.Fail("invalid_request")
	}
	config, err := biography.NormalizeResearchConfig(*plan.Configuration)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(plan.MaxRunMS)*time.Millisecond)
	defer cancel()
	items := make(map[string]*biographyPersonResult, len(plan.Items))
	for i := range plan.Items {
		items[plan.Items[i].SpeakerID] = &plan.Items[i]
	}
	var firstFailure error
	var secret []byte
	defer func() { clear(secret) }()
	for _, subject := range plan.Subjects {
		item := items[subject.SpeakerID]
		if item == nil {
			return nil, contracts.Fail("invalid_request")
		}
		accepted, exists, err := a.Catalog.AcceptedSpeakerBiographyResearch(parent, claim.ID, subject.SpeakerID)
		if err == nil && exists {
			item.State, item.Revision = "accepted", accepted.Revision
			continue
		}
		if err == nil && ctx.Err() != nil {
			err = contracts.Fail("unavailable")
		}
		if err == nil && secret == nil {
			if a.secrets == nil {
				err = contracts.Fail("unavailable")
			} else {
				secret, err = a.secrets.Resolve(ctx, config.CredentialID)
			}
		}
		if err == nil {
			researcher := biography.Researcher{Token: secret, Client: a.hostedClient, FetchSource: a.biographyFetch,
				BeforeCall: func(ctx context.Context, _ biography.ResearchCall) error {
					_, reserveErr := a.Catalog.ReserveSpeakerBiographyCall(ctx, claim, subject.SpeakerID, config.MaxProviderCalls, plan.MaxRunCalls)
					return reserveErr
				}}
			observation, researchErr := researcher.Research(ctx, config, biography.ResearchSubject{SpeakerID: subject.SpeakerID, Name: subject.Name})
			item.Usage = &observation.Usage
			err = researchErr
			if err == nil {
				var raw json.RawMessage
				raw, err = json.Marshal(observation.Document)
				if err == nil {
					accepted, err = a.Catalog.CommitSpeakerBiographyResearch(ctx, claim, subject.SpeakerID, subject.Expected, raw)
				}
			}
		}
		if err == nil {
			item.State, item.Revision = "accepted", accepted.Revision
		} else {
			item.State, item.Error = "failed", contracts.SafeError(err).Code
			if firstFailure == nil {
				firstFailure = err
			}
		}
	}
	result := map[string]any{"items": plan.Items, "max_run_calls": plan.MaxRunCalls, "max_run_ms": plan.MaxRunMS,
		"adapter": config.Adapter, "model": config.Model}
	return result, firstFailure
}

func biographyWorkView(work catalog.Work) any {
	view, ok := workView(work).(map[string]any)
	if !ok {
		return nil
	}
	var plan biographyElection
	if strictPayload(work.Payload, &plan) == nil && plan.Configuration != nil {
		view["research"] = map[string]any{"mode": plan.Mode, "configuration": plan.Configuration,
			"max_run_ms": plan.MaxRunMS, "max_run_calls": plan.MaxRunCalls, "items": plan.Items, "plan_digest": plan.PlanDigest}
	}
	return view
}
