// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	qt "github.com/shruggietech/insonic/internal/qualificationtiming"
)

type acquisitionSecret struct{ resolved []byte }

func TestAcquisitionBoundsCancellationAndRedaction(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"headers-timeout", "acquisition_timeout"}, {"body-timeout", "acquisition_timeout"},
		{"probe-timeout", "acquisition_timeout"}, {"cancel", "cancelled"},
		{"declared-limit", "input_limit"}, {"streamed-limit", "input_limit"},
		{"exact-limit", ""}, {"truncated", "operation_failed"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch tc.mode {
				case "headers-timeout":
					<-r.Context().Done()
				case "body-timeout", "probe-timeout", "cancel":
					w.WriteHeader(http.StatusOK)
					if tc.mode == "probe-timeout" {
						w.Write([]byte("12345678"))
					} else {
						w.Write([]byte("1234"))
					}
					w.(http.Flusher).Flush()
					if tc.mode == "cancel" {
						cancel()
					}
					<-r.Context().Done()
				case "declared-limit":
					w.Header().Set("Content-Length", "9")
					w.Write([]byte("123456789"))
				case "streamed-limit":
					w.(http.Flusher).Flush()
					w.Write([]byte("123456789"))
				case "truncated":
					w.Header().Set("Content-Length", "7")
					w.Write([]byte("1234"))
					w.(http.Flusher).Flush()
					// Exercise truncation after the former incidental 100 ms clock.
					select {
					case <-time.After(200 * time.Millisecond):
					case <-r.Context().Done():
					}
				default:
					w.Write([]byte("12345678"))
				}
			}))
			defer server.Close()
			max, timeout, local := int64(8), qt.Duration("request_seconds").Milliseconds(), true
			// Only expiry scenarios deliberately use a short injected deadline.
			switch tc.mode {
			case "headers-timeout", "body-timeout", "probe-timeout":
				timeout = 100
			}
			destination := filepath.Join(t.TempDir(), "private-input")
			adapter := httpAcquisition{Secrets: &acquisitionSecret{}}
			_, err := adapter.Acquire(ctx, server.URL+"/private-selector", contracts.ID(), destination, Options{AcquisitionMaxBytes: &max, AcquisitionTimeoutMS: &timeout, LocalHTTP: &local})
			if tc.want == "" {
				data, readErr := os.ReadFile(destination)
				if err != nil || readErr != nil || string(data) != "12345678" {
					t.Fatal("exact cap rejected", err, readErr)
				}
				return
			}
			if code(err) != tc.want {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			if _, statErr := os.Stat(destination); !os.IsNotExist(statErr) {
				t.Fatal("failed acquisition left scratch bytes", statErr)
			}
			for _, forbidden := range []string{server.URL, "private-selector", "fixture-access", "12345678"} {
				if strings.Contains(err.Error(), forbidden) {
					t.Fatal("private transport details escaped")
				}
			}
		})
	}
}

func TestTranscriptAcquisitionFailurePersistsCorrectionAndAcceptedDocument(t *testing.T) {
	for _, tc := range []struct{ mode, want, flag string }{{"timeout", "acquisition_timeout", "--transcript-timeout-ms"}, {"declared", "input_limit", "--transcript-max-bytes"}, {"streamed", "input_limit", "--transcript-max-bytes"}} {
		t.Run(tc.mode, func(t *testing.T) {
			s, db := libraryFixture(t)
			ctx := context.Background()
			entry := seedLegacyAdmission(t, s, db, "")
			transcript, _ := transcriptFixture(t)
			if first := executeTranscript(t, s, db, Item{Record: entry.ID, Transcript: transcript}); first.State != "admitted" {
				t.Fatal(first)
			}
			before, err := db.Recording(ctx, entry.ID)
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.mode == "timeout" {
					<-r.Context().Done()
					return
				}
				if tc.mode == "streamed" {
					w.(http.Flusher).Flush()
				}
				w.Write([]byte("1\n00:00:00,000 --> 00:00:00,010\nprivate fixture text\n"))
			}))
			defer server.Close()
			max, timeout, replace := int64(8), qt.Duration("request_seconds").Milliseconds(), true
			if tc.mode == "timeout" {
				timeout = 100
			}
			work := claimLibraryWork(t, db, "media.import", ImportRequest{Items: []Item{{Record: entry.ID, Transcript: server.URL + "/selected.srt", Options: Options{ReplaceTranscript: &replace, TranscriptMaxBytes: &max, TranscriptTimeoutMS: &timeout}}}})
			result, err := s.Execute(ctx, work)
			if err != nil {
				t.Fatal(err)
			}
			item := result.(ImportResult).Items[0]
			if item.State != "failed" || item.Error != tc.want || !strings.Contains(strings.Join(item.Notices, " "), tc.flag) {
				t.Fatalf("failure contract: %+v", item)
			}
			current, err := db.Recording(ctx, entry.ID)
			if err != nil || current.Revision != before.Revision || !bytes.Equal(current.Document, before.Document) {
				t.Fatal("failed acquisition changed accepted document", err)
			}
			// Reopen through another catalog connection; corrections are persisted,
			// rather than supplied by the lifetime of this service instance.
			reopened, err := catalog.OpenWorkspace(ctx, s.Artifacts.Workspace, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			durable, err := reopened.Work(ctx, work.ID)
			if err != nil {
				t.Fatal(err)
			}
			var persisted ImportResult
			if json.Unmarshal(durable.Result, &persisted) != nil || len(persisted.Items) != 1 || persisted.Items[0].Error != tc.want || !strings.Contains(strings.Join(persisted.Items[0].Notices, " "), tc.flag) {
				t.Fatal("durable correction lost", string(durable.Result))
			}
			if bytes.Contains(durable.Result, []byte("private fixture text")) {
				t.Fatal("response body leaked into durable failure")
			}
		})
	}
}

func (s *acquisitionSecret) Resolve(context.Context, string) ([]byte, error) {
	s.resolved = []byte("fixture-access")
	return s.resolved, nil
}
func (*acquisitionSecret) Status(context.Context, string) (string, error) { return "available", nil }

func TestConfiguredAcquisitionCapturesBytesAndSuppliedSubtitle(t *testing.T) {
	s, db := libraryFixture(t)
	ctx := context.Background()
	fixture := wavFixture(t)
	data, e := os.ReadFile(fixture)
	if e != nil {
		t.Fatal(e)
	}
	authorized := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorized = r.Header.Get("Authorization") == "Bearer fixture-access"
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("ETag", "fixture-revision")
		w.Write(data)
	}))
	defer server.Close()
	secret := &acquisitionSecret{}
	s.AcquisitionAdapters["http"] = httpAcquisition{Secrets: secret}
	subtitle := filepath.Join(t.TempDir(), "supplied.srt")
	if e = os.WriteFile(subtitle, []byte("1\n00:00:00,000 --> 00:00:00,010\nFixture\n"), 0600); e != nil {
		t.Fatal(e)
	}
	electedLocalHTTP := true
	work := claimLibraryWork(t, db, "media.import", ImportRequest{Defaults: Options{Timezone: "UTC", LocalHTTP: &electedLocalHTTP}, Items: []Item{{Source: server.URL + "/original.wav?id=fixture&page=1", Subtitle: subtitle, CredentialID: contracts.ID()}}})
	value, e := s.Execute(ctx, work)
	if e != nil {
		t.Fatal(e)
	}
	item := value.(ImportResult).Items[0]
	if item.State != "admitted" || item.SubtitleState != "available" || !authorized {
		t.Fatal("configured acquisition/subtitle did not complete")
	}
	if !bytes.Equal(secret.resolved, make([]byte, len(secret.resolved))) {
		t.Fatal("private returned bytes not zeroed")
	}
	entry, e := db.Library(ctx, item.MediaID)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(marshal(entry), []byte("fixture-access")) || bytes.Contains(work.Payload, []byte("fixture-access")) {
		t.Fatal("secret escaped private boundary")
	}
	var facts Facts
	if strict(entry.Facts, &facts) != nil || facts.Acquisition == nil || facts.Acquisition.DeclaredMIME != "audio/wav" || facts.FilesystemModified != "" {
		t.Fatal("acquisition facts lost or scratch mtime misrepresented")
	}
	if entry.OriginalPublicationID == nil || entry.SubtitlePublicationID == nil {
		t.Fatal("supplied bytes not published")
	}
	for _, id := range []string{*entry.OriginalPublicationID, *entry.SubtitlePublicationID} {
		if e = s.Artifacts.Verify(ctx, id); e != nil {
			t.Fatal(e)
		}
	}
}

func TestNativeDuplicateAcquisitionKeepsItsOwnReceipt(t *testing.T) {
	s, db := libraryFixture(t)
	s.Tools = nativeTools(t)
	s.legacyFixture = false
	ctx := context.Background()
	localInput := wavFixture(t)
	content, err := os.ReadFile(localInput)
	if err != nil {
		t.Fatal(err)
	}
	type origin struct {
		name, mime, etag, modified string
	}
	origins := []origin{
		{"source.wav", "audio/wav", `"first"`, "Wed, 21 Oct 2015 07:28:00 GMT"},
		{"mirror.wav", "audio/x-wav", `"mirror"`, "Thu, 22 Oct 2015 07:28:00 GMT"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, source := range origins {
			if r.URL.Path == "/"+source.name && r.Header.Get("Authorization") == "Bearer fixture-access" {
				w.Header().Set("Content-Type", source.mime)
				w.Header().Set("ETag", source.etag)
				w.Header().Set("Last-Modified", source.modified)
				w.Header().Set("Set-Cookie", "private-provider-fixture")
				w.Write(content)
				return
			}
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	s.AcquisitionAdapters["http"] = httpAcquisition{Secrets: &acquisitionSecret{}}
	local := true

	readOccurrence := func(source Item, state string) (catalog.OriginalOccurrence, captureBundle) {
		t.Helper()
		work := claimLibraryWork(t, db, "media.import", ImportRequest{
			Defaults: Options{Timezone: "UTC", LocalHTTP: &local},
			Items:    []Item{source},
		})
		value, err := s.Execute(ctx, work)
		if err != nil {
			t.Fatal(err)
		}
		item := value.(ImportResult).Items[0]
		if item.OriginalPreservation != "verified" || item.OriginalOccurrenceID == "" || item.State != state {
			t.Fatalf("unexpected import result: %+v", item)
		}
		occurrence, err := db.OriginalOccurrence(ctx, item.OriginalOccurrenceID)
		if err != nil {
			t.Fatal(err)
		}
		ids, err := catalog.PublicationIDs(occurrence.ReportPublicationIDs)
		if err != nil || len(ids) != 1 {
			t.Fatalf("expected a single intake report: %v (%v)", ids, err)
		}
		var report bytes.Buffer
		if _, err = s.Artifacts.CopyVerified(ctx, ids[0], &report); err != nil {
			t.Fatal(err)
		}
		var bundle captureBundle
		if err = strict(report.Bytes(), &bundle); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(report.Bytes(), []byte("fixture-access")) || bytes.Contains(report.Bytes(), []byte("private-provider-fixture")) {
			t.Fatal("unrelated HTTP header or authorization entered the report")
		}
		return occurrence, bundle
	}

	var first catalog.OriginalOccurrence
	var firstBundle captureBundle
	var firstRetrieved time.Time
	for index, source := range origins {
		state := "skipped"
		if index == 0 {
			state = "admitted"
		}
		locator := server.URL + "/" + source.name
		occurrence, bundle := readOccurrence(Item{Source: locator, CredentialID: contracts.ID()}, state)
		if occurrence.SourceLocator != locator || occurrence.Filename != source.name {
			t.Fatalf("occurrence source did not match its intake: %+v", occurrence)
		}
		receipt := bundle.Facts.Acquisition
		if receipt == nil || receipt.SourceLocator != "<source>" ||
			receipt.DeclaredMIME != source.mime || receipt.PublisherMetadata["etag"] != source.etag ||
			receipt.PublisherMetadata["last_modified"] != source.modified || bundle.Facts.FilesystemModified != "" {
			t.Fatalf("incorrect occurrence acquisition facts: %+v", receipt)
		}
		retrieved, err := time.Parse(time.RFC3339Nano, receipt.RetrievedAt)
		if err != nil {
			t.Fatal(err)
		}
		if index == 0 {
			first, firstBundle, firstRetrieved = occurrence, bundle, retrieved
			continue
		}
		if occurrence.ID == first.ID || occurrence.PublicationID != first.PublicationID || occurrence.MediaID != first.MediaID ||
			bytes.Equal(occurrence.ReportPublicationIDs, first.ReportPublicationIDs) ||
			bundle.SourceDigest != firstBundle.SourceDigest || bundle.SourceSize != firstBundle.SourceSize ||
			!bytes.Equal(marshal(bundle.Metadata), marshal(firstBundle.Metadata)) ||
			!retrieved.After(firstRetrieved) {
			t.Fatal("duplicate did not reuse the original bytes and capture with distinct acquisition evidence")
		}
	}

	modified := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(localInput, modified, modified); err != nil {
		t.Fatal(err)
	}
	localOccurrence, localBundle := readOccurrence(Item{Source: localInput}, "skipped")
	if localOccurrence.SourceLocator != "" || localOccurrence.PublicationID != first.PublicationID ||
		bytes.Equal(localOccurrence.ReportPublicationIDs, first.ReportPublicationIDs) ||
		localBundle.Facts.Acquisition != nil || localBundle.Facts.FilesystemModified != modified.Format(time.RFC3339Nano) ||
		!bytes.Equal(marshal(localBundle.Metadata), marshal(firstBundle.Metadata)) {
		t.Fatal("local duplicate did not replace network acquisition with its own intake evidence")
	}
	secondLocal, _ := readOccurrence(Item{Source: localInput}, "skipped")
	if secondLocal.ID == localOccurrence.ID || !bytes.Equal(secondLocal.ReportPublicationIDs, localOccurrence.ReportPublicationIDs) {
		t.Fatal("later local occurrence did not reuse the local capture report")
	}
}

func TestPrepareImportRejectsCredentialURLBeforeWorkPersistence(t *testing.T) {
	for _, source := range []string{"https://example.test/media?token=private", "https://example.test/media?X-Amz-Signature=private", "https://user:private@example.test/media", "https://example.test/%zz?token=private", " https://example.test/media?jwt=private", "\thttps://example.test/media?session_token=private"} {
		if _, e := PrepareImport(ImportRequest{Items: []Item{{Source: source}}}); e == nil {
			t.Fatal("credential URL admitted to durable intent")
		}
	}
	if _, e := PrepareImport(ImportRequest{Items: []Item{{Source: "https://example.test/media?id=42&download=1"}}}); e != nil {
		t.Fatal("ordinary query selector rejected")
	}
	for _, source := range []string{"ordinary%file.wav", `C:\Recordings\100%.wav`} {
		if _, e := PrepareImport(ImportRequest{Items: []Item{{Source: source}}}); e != nil {
			t.Fatal("local percent/drive path rejected")
		}
	}
	if _, err := PrepareImport(ImportRequest{Items: []Item{{Source: "local.wav", Subtitle: "https://example.test/subtitle.srt"}}}); err != nil {
		t.Fatal("valid remote transcript rejected", err)
	}
	if _, err := PrepareImport(ImportRequest{Items: []Item{{Source: "local.wav", Subtitle: "https://example.test/%zz?token=private"}}}); err == nil {
		t.Fatal("credential URL accepted")
	}

}

func TestMissingSuppliedSubtitleKeepsOriginalAdmission(t *testing.T) {
	s, db := libraryFixture(t)
	work := claimLibraryWork(t, db, "media.import", ImportRequest{Defaults: Options{Timezone: "UTC"}, Items: []Item{{Source: wavFixture(t), Subtitle: filepath.Join(t.TempDir(), "missing.srt")}}})
	value, e := s.Execute(context.Background(), work)
	if e != nil {
		t.Fatal(e)
	}
	result := value.(ImportResult)
	if !result.Partial || result.Items[0].State != "admitted" || result.Items[0].SubtitleState != "missing" {
		t.Fatal("missing subtitle discarded usable original")
	}
}
