// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strconv"
	"time"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

const originalSourceKind = "original-source"

type stagedOriginal struct {
	input, staged, filename, locator, digest string
	size                                     int64
	acquisition                              *Acquisition
	trackCandidate                           func(string)
}

func (s *Service) findOriginalRecording(ctx context.Context, known *libraryLookup, source stagedOriginal) (catalog.LibraryEntry, error) {
	var match catalog.LibraryEntry
	for _, entry := range known.originals[contentKey(source.digest, source.size, "copy")] {
		if match.ID != "" && entry.ID >= match.ID {
			continue
		}
		matches, err := s.matchesOriginal(ctx, entry, source)
		if err != nil {
			return match, err
		}
		if matches {
			match = entry
		}
	}
	return match, nil
}

func (s *Service) matchesOriginal(ctx context.Context, entry catalog.LibraryEntry, source stagedOriginal) (bool, error) {
	var facts Facts
	if json.Unmarshal(entry.Facts, &facts) != nil {
		return false, nil
	}
	if facts.Canonical != nil {
		return facts.Canonical.SourceDigest == source.digest && facts.Canonical.SourceSize == source.size, nil
	}
	if entry.Mode != "copy" || entry.OriginalPublicationID == nil || entry.Digest != source.digest || entry.Size != source.size {
		return false, nil
	}
	p, err := s.Catalog.Publication(ctx, *entry.OriginalPublicationID)
	if code(err) == "not_found" {
		return false, nil
	}
	return p.State == "available" && p.Kind == "original-media" && p.Digest == source.digest && p.Size == source.size, err
}

// preserveOriginal uses one continuing publication election for equal bytes in
// an elected storage profile. Publication keys retain their own lifecycle.
func (s *Service) preserveOriginal(ctx context.Context, source stagedOriginal) (catalog.Publication, error) {
	profile := s.Artifacts.Workspace.Config.Profiles.Storage
	if s.Destination != nil {
		profile = *s.Destination
	}
	p, found, err := s.Catalog.FindRetainedOriginal(ctx, profile.ID, profile.Revision, source.digest, source.size)
	if err != nil {
		return p, err
	}
	if found {
		return p, s.Artifacts.Verify(ctx, p.ID)
	}
	base := DerivedID(s.Artifacts.Workspace.Config.WorkspaceID,
		"original:"+profile.ID+":"+strconv.FormatInt(profile.Revision, 10)+":"+source.digest+":"+strconv.FormatInt(source.size, 10))
	id, err := s.candidateAttempt(ctx, base)
	if err != nil {
		return p, err
	}
	p, err = s.Catalog.Publication(ctx, id)
	alreadyAvailable := err == nil && p.State == "available"
	if err != nil && code(err) != "not_found" {
		return p, err
	}
	if !alreadyAvailable {
		p, err = s.publish(ctx, id, source.staged, originalSourceKind)
		if err != nil {
			return p, err
		}
	}
	if p.State != "available" || p.ProfileID != profile.ID || p.ProfileRevision != profile.Revision ||
		p.Kind != originalSourceKind || p.Digest != source.digest || p.Size != source.size {
		return p, contracts.Condition("conflict", "original_source_identity")
	}
	// Pending original publications retain resumable upload authority. Once
	// available, an unaccepted candidate joins the admission failure cleanup.
	if source.trackCandidate != nil {
		source.trackCandidate(p.ID)
	}
	if alreadyAvailable {
		err = s.Artifacts.Verify(ctx, p.ID)
	}
	return p, err
}

func (s *Service) originalOccurrence(ctx context.Context, work catalog.Work, ordinal int, source stagedOriginal, entry catalog.LibraryEntry, options Options, duplicate bool) (*catalog.OriginalOccurrence, error) {
	p, err := s.preserveOriginal(ctx, source)
	if err != nil {
		return nil, err
	}
	reports := entry.ReportPublicationIDs
	dates := entry.Dates
	if duplicate {
		bundle, intakeReports, err := s.duplicateIntakeEvidence(ctx, work, ordinal, entry, p, source, options)
		if err != nil {
			return nil, err
		}
		reports = intakeReports
		bundle.Facts.FilesystemModified = ""
		if source.locator == "" {
			if info, err := os.Stat(source.input); err == nil {
				bundle.Facts.FilesystemModified = info.ModTime().UTC().Format(time.RFC3339Nano)
			}
		}
		dates = marshal(s.dates(bundle, options, nil))
	}
	// A network publication or report capture may outlast a source edit.
	// Recheck immediately before the receipt can bind the staged bytes.
	currentDigest, currentSize, err := identity(ctx, source.input)
	if err != nil || currentDigest != source.digest || currentSize != source.size {
		return nil, contracts.Fail("conflict")
	}
	return &catalog.OriginalOccurrence{
		ID:      DerivedID(work.ID, "original-occurrence-"+strconv.Itoa(ordinal)),
		MediaID: entry.ID, PublicationID: p.ID, Filename: source.filename,
		SourceLocator: source.locator, ReportPublicationIDs: reports, Dates: dates,
	}, nil
}

func (s *Service) duplicateIntakeEvidence(ctx context.Context, work catalog.Work, ordinal int, entry catalog.LibraryEntry, current catalog.Publication, source stagedOriginal, options Options) (captureBundle, json.RawMessage, error) {
	var bundle captureBundle
	var matchingReports json.RawMessage
	prior, err := s.Catalog.OriginalOccurrences(ctx, entry.ID)
	if err != nil {
		return bundle, nil, err
	}
	for _, occurrence := range prior {
		p := current
		if occurrence.PublicationID != current.ID {
			p, err = s.Catalog.Publication(ctx, occurrence.PublicationID)
			if err != nil {
				return bundle, nil, err
			}
		}
		if p.Digest == source.digest && p.Size == source.size {
			if len(matchingReports) == 0 {
				matchingReports = occurrence.ReportPublicationIDs
			}
			if source.acquisition != nil || occurrence.SourceLocator == "" {
				matchingReports = occurrence.ReportPublicationIDs
				break
			}
		}
	}
	if len(matchingReports) > 0 {
		bundle, err = s.retainedIntakeCapture(ctx, matchingReports, source)
		if err != nil || (source.acquisition == nil && bundle.Facts.Acquisition == nil) {
			return bundle, matchingReports, err
		}
	}

	directory, err := os.MkdirTemp(s.Artifacts.Workspace.Control, "original-report-")
	if err != nil {
		return bundle, nil, contracts.Fail("unavailable")
	}
	defer os.RemoveAll(directory)
	reportID, err := s.candidateAttempt(ctx, DerivedID(work.ID, "original-report-"+strconv.Itoa(ordinal)))
	if err != nil {
		return bundle, nil, err
	}
	if source.trackCandidate != nil {
		source.trackCandidate(reportID)
	}
	if _, err = s.Catalog.Publication(ctx, reportID); err == nil {
		bundle, err = s.captureOrRecover(ctx, work, reportID, source.staged, source.input, options, directory)
		return bundle, marshal([]string{reportID}), err
	}
	if code(err) != "not_found" {
		return bundle, nil, err
	}

	if len(matchingReports) == 0 {
		// The entry's current report may describe its canonical derivative.
		// Capture again from the re-presented original when necessary.
		bundle, err = s.capture(ctx, source.staged, source.input, options)
		if err != nil {
			return bundle, nil, err
		}
		scrubBundle(&bundle, source.input, source.staged, directory)
	}
	bundle.CanonicalPublication = nil
	bundle.Facts.Acquisition = nil
	bundle.Facts.FilesystemModified = ""
	if source.acquisition != nil {
		receipt := *source.acquisition
		// The occurrence owns the validated locator. Keep the capture
		// report's input placeholder and only the adapter's receipt facts.
		receipt.SourceLocator = "<source>"
		bundle.Facts.Acquisition = &receipt
	} else if info, statErr := os.Stat(source.input); statErr == nil {
		bundle.Facts.FilesystemModified = info.ModTime().UTC().Format(time.RFC3339Nano)
	}
	if err = s.publishBundle(ctx, reportID, bundle, directory); err != nil {
		return bundle, nil, err
	}
	return bundle, marshal([]string{reportID}), nil
}

func (s *Service) retainedIntakeCapture(ctx context.Context, rawIDs json.RawMessage, source stagedOriginal) (captureBundle, error) {
	reports, err := catalog.PublicationIDs(rawIDs)
	if err != nil {
		return captureBundle{}, err
	}
	for _, id := range reports {
		report, err := s.Catalog.Publication(ctx, id)
		if err != nil {
			return captureBundle{}, err
		}
		if report.State != "available" || report.Kind != "media-metadata-report" {
			return captureBundle{}, contracts.Fail("conflict")
		}
		var data bytes.Buffer
		if _, err = s.Artifacts.CopyVerified(ctx, id, &data); err != nil {
			return captureBundle{}, err
		}
		var bundle captureBundle
		if strict(data.Bytes(), &bundle) != nil {
			return captureBundle{}, contracts.Fail("operation_failed")
		}
		if bundle.SourceDigest == source.digest && bundle.SourceSize == source.size {
			return bundle, nil
		}
	}
	return captureBundle{}, contracts.Condition("conflict", "original_source_identity")
}

func withOriginal(out ItemResult, original *catalog.OriginalOccurrence) ItemResult {
	if original != nil {
		out.OriginalOccurrenceID = original.ID
		out.OriginalPreservation = "verified"
	}
	return out
}

func (s *Service) duplicateOccurrence(ctx context.Context, work catalog.Work, ordinal int, input *stagedOriginal, entry catalog.LibraryEntry, options Options) (*catalog.OriginalOccurrence, error) {
	if input == nil {
		return nil, nil
	}
	return s.originalOccurrence(ctx, work, ordinal, *input, entry, options, true)
}

func (s *Service) skipAdmission(ctx context.Context, work catalog.Work, ordinal int, entry catalog.LibraryEntry, original *catalog.OriginalOccurrence, existing *catalog.Recording) (ItemResult, error) {
	out := resultOf(ordinal, entry)
	out.State = "skipped"
	if existing != nil {
		out.RecordingRevision = existing.Revision
		out.DocumentDigest = existing.DocumentDigest
	}
	if original == nil {
		return out, s.Catalog.SkipAdmission(ctx, work, ordinal, marshal(out))
	}
	retained := withOriginal(out, original)
	if err := s.Catalog.SkipAdmissionWithOriginal(ctx, work, ordinal, marshal(retained), *original); err != nil {
		return out, err
	}
	return retained, nil
}
