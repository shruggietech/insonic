// SPDX-License-Identifier: Apache-2.0
package explore

import (
	"context"
	"slices"
	"time"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/library"
)

type LibraryBrowseInput struct {
	View             string `json:"view"`
	MediaType        string `json:"media_type,omitempty"`
	Transcript       string `json:"transcript,omitempty"`
	DateStatus       string `json:"date_status,omitempty"`
	From             string `json:"from,omitempty"`
	Through          string `json:"through,omitempty"`
	Timezone         string `json:"timezone,omitempty"`
	GroupBy          string `json:"group_by,omitempty"`
	ExpectedRevision *int64 `json:"expected_revision,omitempty"`
	AfterID          string `json:"after_id,omitempty"`
	Limit            int    `json:"limit,omitempty"`
}

type LibraryBrowseItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	MediaType   string `json:"media_type"`
	Transcript  string `json:"transcript"`
	Earliest    string `json:"earliest,omitempty"`
	Latest      string `json:"latest,omitempty"`
	Approximate bool   `json:"approximate,omitempty"`
}

type LibraryBucket struct {
	From    string `json:"from"`
	Through string `json:"through"`
	Count   int    `json:"count"`
}

type LibraryBrowseResult struct {
	CatalogRevision int64               `json:"catalog_revision"`
	Total           int                 `json:"total"`
	Dated           int                 `json:"dated"`
	Undated         int                 `json:"undated"`
	Earliest        string              `json:"earliest,omitempty"`
	Latest          string              `json:"latest,omitempty"`
	ByMediaType     map[string]int      `json:"by_media_type"`
	ByTranscript    map[string]int      `json:"by_transcript"`
	Buckets         []LibraryBucket     `json:"buckets"`
	Items           []LibraryBrowseItem `json:"items"`
	NextID          string              `json:"next_id,omitempty"`
}

type libraryReader interface {
	VisitLibrary(context.Context, *int64, func(catalog.LibraryBrowseEntry) error) (int64, error)
}

const libraryDay = "2006-01-02"

func BrowseLibrary(ctx context.Context, db libraryReader, in LibraryBrowseInput) (LibraryBrowseResult, error) {
	result := LibraryBrowseResult{
		ByMediaType: map[string]int{}, ByTranscript: map[string]int{},
		Buckets: []LibraryBucket{}, Items: []LibraryBrowseItem{},
	}
	loc, err := validateLibraryBrowse(in)
	if err != nil {
		return result, err
	}
	if in.View == "timeline" {
		result.Buckets, err = libraryBuckets(in)
		if err != nil {
			return result, err
		}
	}
	limit := in.Limit
	if limit == 0 {
		limit = 25
	}
	result.CatalogRevision, err = db.VisitLibrary(ctx, in.ExpectedRevision, func(entry catalog.LibraryBrowseEntry) error {
		lo, hi, approximate := dateSpanIn(entry.Dates, loc)
		dated := lo != "" || hi != ""
		if in.MediaType != "" && in.MediaType != entry.Class ||
			in.Transcript != "" && in.Transcript != entry.Transcript ||
			in.DateStatus == "dated" && !dated || in.DateStatus == "undated" && dated {
			return nil
		}
		if in.View != "timeline" && (in.From != "" || in.Through != "") &&
			(!dated || !libraryOverlap(lo, hi, in.From, in.Through)) {
			return nil
		}
		result.Total++
		result.ByMediaType[entry.Class]++
		result.ByTranscript[entry.Transcript]++
		if dated {
			result.Dated++
			if lo != "" && (result.Earliest == "" || lo < result.Earliest) {
				result.Earliest = lo
			}
			if hi > result.Latest {
				result.Latest = hi
			}
			for i := range result.Buckets {
				bucket := &result.Buckets[i]
				if libraryOverlap(lo, hi, bucket.From, bucket.Through) {
					bucket.Count++
				}
			}
		} else {
			result.Undated++
		}
		if in.View == "recordings" && entry.ID > in.AfterID {
			if len(result.Items) < limit {
				result.Items = append(result.Items, LibraryBrowseItem{
					ID: entry.ID, Title: entry.Title, MediaType: entry.Class,
					Transcript: entry.Transcript, Earliest: lo, Latest: hi,
					Approximate: approximate,
				})
			} else {
				result.NextID = result.Items[len(result.Items)-1].ID
			}
		}
		return nil
	})
	return result, err
}

func libraryOverlap(lo, hi, from, through string) bool {
	return (from == "" || hi == "" || hi >= from) && (through == "" || lo == "" || lo <= through)
}

func validateLibraryBrowse(in LibraryBrowseInput) (*time.Location, error) {
	invalid := contracts.Fail("invalid_request")
	if !slices.Contains([]string{"overview", "timeline", "recordings"}, in.View) ||
		!slices.Contains([]string{"", "audio", "video", "unknown"}, in.MediaType) ||
		!slices.Contains([]string{"", "ready", "no-speech", "no-timed-subtitles", "untranscribed", "missing"}, in.Transcript) ||
		!slices.Contains([]string{"", "dated", "undated"}, in.DateStatus) ||
		in.ExpectedRevision != nil && *in.ExpectedRevision < 0 {
		return nil, invalid
	}
	for _, day := range []string{in.From, in.Through} {
		if day != "" {
			value, err := time.Parse(libraryDay, day)
			if err != nil || value.Year() < 1 || value.Format(libraryDay) != day {
				return nil, invalid
			}
		}
	}
	if in.From != "" && in.Through != "" && in.From > in.Through ||
		in.View != "recordings" && (in.AfterID != "" || in.Limit != 0) ||
		in.AfterID != "" && (!contracts.ValidID(in.AfterID) || in.ExpectedRevision == nil) ||
		in.Limit < 0 || in.Limit > 100 ||
		in.View != "timeline" && in.GroupBy != "" {
		return nil, invalid
	}
	if in.Timezone == "" {
		in.Timezone = "UTC"
	}
	loc, err := library.CalendarLocation(in.Timezone)
	if err != nil {
		return nil, invalid
	}
	return loc, nil
}

func libraryBuckets(in LibraryBrowseInput) ([]LibraryBucket, error) {
	from, a := time.Parse(libraryDay, in.From)
	through, b := time.Parse(libraryDay, in.Through)
	if a != nil || b != nil || !slices.Contains([]string{"year", "month", "day"}, in.GroupBy) {
		return nil, contracts.Fail("invalid_request")
	}
	var buckets []LibraryBucket
	for start := from; !start.After(through); {
		if len(buckets) == 120 {
			return nil, contracts.Fail("input_limit")
		}
		next := start.AddDate(0, 0, 1)
		switch in.GroupBy {
		case "month":
			next = time.Date(start.Year(), start.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		case "year":
			next = time.Date(start.Year()+1, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		buckets = append(buckets, LibraryBucket{
			From: start.Format(libraryDay), Through: next.AddDate(0, 0, -1).Format(libraryDay),
		})
		if next.After(through) {
			buckets[len(buckets)-1].Through = through.Format(libraryDay)
		}
		start = next
	}
	return buckets, nil
}
