// SPDX-License-Identifier: Apache-2.0
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/shruggietech/insonic/internal/artifact"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

func TestS3BackupRecognizesOverlappingPrefixes(t *testing.T) {
	source := artifact.S3Config{Endpoint: "https://objects.example", Bucket: "archive", Prefix: "working/"}
	for _, test := range []struct {
		endpoint, bucket, prefix string
		overlap                  bool
	}{
		{"https://OBJECTS.example:443/", "archive", "working/backup", true},
		{"https://objects.example:443", "archive", "working", true},
		{"https://objects.example", "archive", "", true},
		{"https://objects.example", "archive", "working-backup", false},
		{"https://objects.example", "other", "working", false},
		{"https://objects.example:9443", "archive", "working", false},
	} {
		target := artifact.S3Config{Endpoint: test.endpoint, Bucket: test.bucket, Prefix: test.prefix}
		if got := overlappingS3(source, target); got != test.overlap || overlappingS3(target, source) != test.overlap {
			t.Errorf("overlap with %+v = %t, want %t", target, got, test.overlap)
		}
	}
}

func TestS3CloudObjectRetriesInterruptedReadback(t *testing.T) {
	const payload = "exact audio"
	for _, test := range []struct {
		name            string
		code, reason    string
		attempts, reads int
		writes          int
	}{
		{name: "interrupted", attempts: 2, reads: 2, writes: 1},
		{name: "exhausted", code: "unavailable", attempts: 3, reads: 3},
		{name: "auth", code: "unavailable", attempts: 1, reads: 1},
		{name: "hash", code: "checksum_mismatch", reason: "asset_hash", attempts: 1, reads: 1},
		{name: "size", code: "checksum_mismatch", reason: "asset_size", attempts: 1},
		{name: "missing", code: "checksum_mismatch", reason: "artifact_missing", attempts: 1},
		{name: "precondition", code: "conflict", attempts: 1, writes: 1},
		{name: "cancelled", attempts: 1, reads: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var lock sync.Mutex
			var reads, writes int
			exists := test.name != "interrupted" && test.name != "missing" && test.name != "precondition"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				lock.Lock()
				defer lock.Unlock()
				source := r.URL.Path == "/archive/source/audio"
				if !source && r.URL.Path != "/archive/target/audio" {
					t.Error("unexpected S3 path", r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if r.Method == http.MethodPut {
					writes++
					if source || r.Header.Get("If-None-Match") != "*" {
						t.Error("copy did not use its create-only destination")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if test.name == "precondition" {
						w.WriteHeader(http.StatusPreconditionFailed)
						io.WriteString(w, `<Error><Code>PreconditionFailed</Code></Error>`)
						return
					}
					exists = true
					io.WriteString(w, `<CopyObjectResult><ETag>fixture</ETag></CopyObjectResult>`)
					return
				}
				if source && test.name == "missing" || !source && !exists {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				if r.Method == http.MethodGet {
					reads++
					if test.name == "auth" {
						w.WriteHeader(http.StatusForbidden)
						io.WriteString(w, `<Error><Code>AccessDenied</Code></Error>`)
						return
					}
				}
				size := len(payload)
				if test.name == "size" {
					size--
				}
				w.Header().Set("Content-Length", strconv.Itoa(size))
				w.Header().Set("ETag", `"fixture"`)
				w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
				if r.Method != http.MethodGet {
					return
				}
				switch {
				case test.name == "exhausted", test.name == "cancelled", test.name == "interrupted" && reads == 1:
					// Deliberately commit 200 with a valid Content-Length, then
					// send only part of the body and let the connection close.
					w.WriteHeader(http.StatusOK)
					io.WriteString(w, payload[:4])
				case test.name == "hash":
					io.WriteString(w, "wrong audio")
				default:
					io.WriteString(w, payload)
				}
			}))
			defer server.Close()
			openStore := func(prefix string) *artifact.S3 {
				t.Helper()
				store, err := artifact.NewS3(ctx, artifact.S3Config{
					Endpoint: server.URL, Bucket: "archive", Prefix: prefix,
					Region: "us-east-1", AddressingStyle: "path", Authentication: "anonymous",
				}, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				return store
			}
			source, target := openStore("source"), openStore("target")
			hash := sha256.Sum256([]byte(payload))
			publication := catalog.Publication{Key: "audio", Size: int64(len(payload)), Digest: hex.EncodeToString(hash[:])}
			attempts := 0
			err := eachCloudObject(ctx, 1, func(ctx context.Context, index int) error {
				attempts++
				_, err := artifact.CopyVerified(ctx, source, publication, target, publication)
				if test.name == "cancelled" {
					cancel()
				}
				return err
			})
			switch {
			case test.name == "cancelled":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected cancellation, got %v", err)
				}
			case test.code == "":
				if err != nil {
					t.Fatal(err)
				}
			default:
				safe := contracts.SafeError(err)
				if err == nil || safe.Code != test.code || safe.Reason != test.reason {
					t.Fatalf("expected %s/%s, got %+v", test.code, test.reason, safe)
				}
			}
			lock.Lock()
			defer lock.Unlock()
			if attempts != test.attempts || reads != test.reads || writes != test.writes {
				t.Errorf("attempts/reads/writes = %d/%d/%d, want %d/%d/%d", attempts, reads, writes, test.attempts, test.reads, test.writes)
			}
		})
	}
}
