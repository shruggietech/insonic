// SPDX-License-Identifier: Apache-2.0
package explore

import (
	"context"
	"fmt"
	"testing"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

type libraryFixture struct {
	revision int64
	entries  []catalog.LibraryBrowseEntry
}

func (f *libraryFixture) VisitLibrary(_ context.Context, revision *int64, visit func(catalog.LibraryBrowseEntry) error) (int64, error) {
	if revision != nil && *revision != f.revision {
		return 0, contracts.Fail("conflict")
	}
	for _, entry := range f.entries {
		if err := visit(entry); err != nil {
			return 0, err
		}
	}
	return f.revision, nil
}

func TestLibraryBrowseOverviewTimelineAndPages(t *testing.T) {
	f := &libraryFixture{revision: 6}
	for i := 1; i <= 30; i++ {
		entry := catalog.LibraryBrowseEntry{
			ID: fmt.Sprintf("aaaaaaaa-aaaa-4aaa-8aaa-%012d", i), Title: fmt.Sprintf("Recording %d", i),
			Class: "audio", Transcript: "ready",
			Dates: []byte(`{"selected":{"precision":"day","literal":"1961-01-20"}}`),
		}
		switch i {
		case 1:
			entry.Transcript = "no-timed-subtitles"
			entry.Dates = []byte(`{"selected":{"precision":"range","earliest":{"iso":"1961-01-20T00:00:00Z"},"latest":{"iso":"1961-02-04T23:00:00Z"}}}`)
		case 30:
			entry.Class, entry.Transcript, entry.Dates = "video", "missing", nil
		}
		f.entries = append(f.entries, entry)
	}
	ctx := context.Background()
	overview, err := BrowseLibrary(ctx, f, LibraryBrowseInput{View: "overview"})
	if err != nil || overview.CatalogRevision != 6 || overview.Total != 30 || overview.Dated != 29 ||
		overview.Undated != 1 || overview.ByMediaType["video"] != 1 || overview.ByTranscript["no-timed-subtitles"] != 1 ||
		overview.Earliest != "1961-01-20" || overview.Latest != "1961-02-04" || len(overview.Items) != 0 {
		t.Fatalf("inconsistent overview: %+v, %v", overview, err)
	}
	timeline, err := BrowseLibrary(ctx, f, LibraryBrowseInput{View: "timeline", GroupBy: "month", From: "1961-01-01", Through: "1961-02-28"})
	if err != nil || len(timeline.Buckets) != 2 || timeline.Buckets[0].Count != 29 || timeline.Buckets[1].Count != 1 {
		t.Fatalf("inconsistent timeline: %+v, %v", timeline, err)
	}
	in := LibraryBrowseInput{
		View: "recordings", From: "1961-01-01", Through: "1961-01-31",
		Limit: 25, ExpectedRevision: &timeline.CatalogRevision,
	}
	first, err := BrowseLibrary(ctx, f, in)
	if err != nil || first.Total != 29 || len(first.Items) != 25 || first.NextID != f.entries[24].ID ||
		!first.Items[0].Approximate || first.Items[0].Latest != "1961-02-04" {
		t.Fatalf("inconsistent first page: %+v, %v", first, err)
	}
	in.AfterID = first.NextID
	second, err := BrowseLibrary(ctx, f, in)
	if err != nil || second.Total != 29 || len(second.Items) != 4 || second.Items[0].ID != f.entries[25].ID || second.NextID != "" {
		t.Fatalf("inconsistent continuation: %+v, %v", second, err)
	}
	f.revision++
	if _, err = BrowseLibrary(ctx, f, in); err == nil || contracts.SafeError(err).Code != "conflict" {
		t.Fatalf("stale continuation: %v", err)
	}
	undated, err := BrowseLibrary(ctx, f, LibraryBrowseInput{View: "recordings", DateStatus: "undated"})
	if err != nil || len(undated.Items) != 1 || undated.Items[0].ID != f.entries[29].ID {
		t.Fatalf("inconsistent undated list: %+v, %v", undated, err)
	}
}

func TestLibraryBrowseBoundsAndEmpty(t *testing.T) {
	f := &libraryFixture{}
	ctx := context.Background()
	empty, err := BrowseLibrary(ctx, f, LibraryBrowseInput{View: "overview"})
	if err != nil || empty.Total != 0 || empty.Items == nil || empty.Buckets == nil {
		t.Fatalf("invalid empty response: %+v, %v", empty, err)
	}
	for _, input := range []LibraryBrowseInput{
		{View: "recordings", Limit: 101},
		{View: "recordings", From: "1961-02-29"},
		{View: "timeline", From: "1961-01-01", Through: "1962-01-01", GroupBy: "day"},
		{View: "timeline", From: "1961-01-01", Through: "1961-12-31", GroupBy: "week"},
	} {
		if _, err = BrowseLibrary(ctx, f, input); err == nil {
			t.Errorf("accepted invalid input: %+v", input)
		}
	}
}
