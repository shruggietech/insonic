// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/shruggietech/insonic/internal/contracts"
)

const (
	biographyResearchWorkKind = "speakers.biography-research"
	biographyCallCountsKey    = "biography_call_counts"
	maxBiographyRunCalls      = 4096
	minBiographyResearchCalls = 2 // Search, then a structured extraction.
)

type biographyResearchElection struct {
	Subjects []struct {
		SpeakerID string `json:"speaker_id"`
		Revision  int64  `json:"expected_biography_revision"`
	} `json:"subjects"`
	Configuration struct {
		MaxCalls int `json:"max_provider_calls"`
	} `json:"configuration"`
	MaxRunCalls int `json:"max_run_calls"`
}

func biographyResearchWork(w Work) (election biographyResearchElection, err error) {
	if w.Kind != biographyResearchWorkKind || json.Unmarshal(w.Payload, &election) != nil ||
		len(election.Subjects) == 0 || election.Configuration.MaxCalls < 1 || election.Configuration.MaxCalls > maxBiographyRunCalls ||
		election.MaxRunCalls < 1 || election.MaxRunCalls > maxBiographyRunCalls {
		return election, contracts.Fail("invalid_request")
	}
	seen := make(map[string]bool, len(election.Subjects))
	for _, subject := range election.Subjects {
		if !contracts.ValidID(subject.SpeakerID) || subject.Revision < 0 || seen[subject.SpeakerID] {
			return election, contracts.Fail("invalid_request")
		}
		seen[subject.SpeakerID] = true
	}
	return election, nil
}

func (election biographyResearchElection) subjectRevision(id string) (int64, error) {
	for _, subject := range election.Subjects {
		if subject.SpeakerID == id {
			return subject.Revision, nil
		}
	}
	return 0, contracts.Fail("conflict")
}

type SpeakerBiographyCallCounts struct {
	SpeakerCalls int `json:"speaker_calls"`
	RunCalls     int `json:"run_calls"`
}

type biographyResearchCalls struct {
	BySpeaker   map[string]int                      `json:"by_speaker"`
	LastAttempt map[string]biographyResearchAttempt `json:"last_attempt"`
	RunCalls    int                                 `json:"run_calls"`
}

type biographyResearchAttempt struct {
	Generation int64 `json:"generation"`
	Calls      int   `json:"calls"`
}

func (c biographyResearchCalls) counts(speakerID string) SpeakerBiographyCallCounts {
	return SpeakerBiographyCallCounts{SpeakerCalls: c.BySpeaker[speakerID], RunCalls: c.RunCalls}
}

func biographyCalls(w Work, election biographyResearchElection) (biographyResearchCalls, error) {
	var values map[string]json.RawMessage
	out := biographyResearchCalls{BySpeaker: map[string]int{}, LastAttempt: map[string]biographyResearchAttempt{}}
	if strict(w.Result, &values) != nil {
		return out, contracts.Fail("invalid_request")
	}
	if raw, ok := values[biographyCallCountsKey]; ok && strict(raw, &out) != nil {
		return out, contracts.Fail("invalid_request")
	}
	total := 0
	for speakerID, n := range out.BySpeaker {
		current := out.LastAttempt[speakerID]
		if _, err := election.subjectRevision(speakerID); err != nil || n < 1 || n > election.MaxRunCalls ||
			current.Generation < 1 || current.Generation > w.Generation || current.Calls < 1 ||
			current.Calls > election.Configuration.MaxCalls || current.Calls > n {
			return out, contracts.Fail("invalid_request")
		}
		total += n
	}
	if total != out.RunCalls || total > election.MaxRunCalls || out.BySpeaker == nil ||
		out.LastAttempt == nil || len(out.LastAttempt) != len(out.BySpeaker) {
		return out, contracts.Fail("invalid_request")
	}
	return out, nil
}

// Preserve the charged attempt counts when a job records progress, failure or
// retry. Workers cannot change those counts through their status result.
func biographyCallResult(result json.RawMessage, calls biographyResearchCalls) (json.RawMessage, error) {
	var obj map[string]json.RawMessage
	if strict(result, &obj) != nil {
		return nil, contracts.Fail("invalid_request")
	}
	if calls.RunCalls == 0 {
		delete(obj, biographyCallCountsKey)
	} else {
		if obj == nil {
			obj = map[string]json.RawMessage{}
		}
		obj[biographyCallCountsKey], _ = json.Marshal(calls)
	}
	return json.Marshal(obj)
}

func keepBiographyCalls(w Work, result json.RawMessage) (json.RawMessage, error) {
	election, err := biographyResearchWork(w)
	if err != nil {
		return nil, err
	}
	calls, err := biographyCalls(w, election)
	if err != nil {
		return nil, err
	}
	return biographyCallResult(result, calls)
}

func (s *Store) SpeakerBiographyCallCounts(ctx context.Context, claim Work, speakerID string) (SpeakerBiographyCallCounts, error) {
	w, err := s.Work(ctx, claim.ID)
	if err != nil {
		return SpeakerBiographyCallCounts{}, err
	}
	election, err := biographyResearchWork(w)
	if err != nil {
		return SpeakerBiographyCallCounts{}, err
	}
	if speakerID != "" {
		if _, err = election.subjectRevision(speakerID); err != nil {
			return SpeakerBiographyCallCounts{}, err
		}
	}
	calls, err := biographyCalls(w, election)
	return calls.counts(speakerID), err
}

// ReserveSpeakerBiographyCall burns one slot before dispatch. The accepted
// reservation remains charged if the provider's outcome is unknown.
func (s *Store) ReserveSpeakerBiographyCall(ctx context.Context, claim Work, speakerID string, maxPerSpeaker, maxRun int) (SpeakerBiographyCallCounts, error) {
	var result SpeakerBiographyCallCounts
	err := s.write(ctx, func(tx *sql.Tx, rev int64) error {
		w, err := s.workAuthority(ctx, tx, claim)
		if err != nil {
			return err
		}
		election, err := biographyResearchWork(w)
		if err != nil {
			return err
		}
		expected, err := election.subjectRevision(speakerID)
		if err != nil {
			return err
		}
		if election.Configuration.MaxCalls != maxPerSpeaker || election.MaxRunCalls != maxRun {
			return contracts.Fail("conflict")
		}
		var accepted bool
		if err = s.row(ctx, tx, "SELECT EXISTS(SELECT 1 FROM operation_receipt WHERE workspace_id=? AND id=?)",
			s.workspace, biographyResearchOperation(w.ID, speakerID)).Scan(&accepted); err != nil {
			return err
		}
		if accepted {
			return contracts.Fail("conflict")
		}
		if err = s.checkBiographyResearchTarget(ctx, tx, speakerID, expected); err != nil {
			return err
		}
		calls, err := biographyCalls(w, election)
		if err != nil {
			return err
		}
		result = calls.counts(speakerID)
		attempt := calls.LastAttempt[speakerID]
		if attempt.Generation != w.Generation {
			attempt = biographyResearchAttempt{Generation: w.Generation}
		}
		if attempt.Calls >= maxPerSpeaker || result.RunCalls >= maxRun ||
			(attempt.Calls == 0 && maxRun-result.RunCalls < minBiographyResearchCalls) {
			return contracts.Fail("input_limit")
		}
		attempt.Calls++
		calls.LastAttempt[speakerID] = attempt
		calls.BySpeaker[speakerID]++
		calls.RunCalls++
		w.Result, err = biographyCallResult(w.Result, calls)
		if err != nil {
			return err
		}
		if err = s.recordWork(ctx, tx, &w, rev); err != nil {
			return err
		}
		result = calls.counts(speakerID)
		return nil
	})
	return result, err
}
