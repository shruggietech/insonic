// SPDX-License-Identifier: Apache-2.0
package artifact

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

func TestS3BackupUploadCreateOnly(t *testing.T) {
	for _, tc := range []struct {
		name      string
		multipart bool
		backup    bool
	}{
		{name: "backup single", backup: true},
		{name: "backup multipart", multipart: true, backup: true},
		{name: "ordinary multipart", multipart: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := []byte("archive object")
			if tc.multipart {
				payload = append(bytes.Repeat([]byte{'a'}, int(partSize)), payload...)
			}
			var mu sync.Mutex
			var accepted bool
			var publications, uploadedParts, readbacks int
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				values := r.URL.Query()
				commit := r.Method == http.MethodPut && !tc.multipart || r.Method == http.MethodPost && values.Has("uploadId")
				wantGuard := tc.backup && commit
				guard := r.Header.Get("If-None-Match")
				if wantGuard && (guard != "*" || !strings.Contains(r.Header.Get("Authorization"), "if-none-match")) || !wantGuard && guard != "" {
					t.Error("wrong signed create-only guard for request", r.Method, r.URL.RawQuery)
				}
				switch {
				case r.Method == http.MethodHead || r.Method == http.MethodGet:
					if !accepted {
						w.WriteHeader(http.StatusNotFound)
						return
					}
					w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
					w.Header().Set("ETag", `"verified-object"`)
					w.Header().Set("X-Amz-Version-Id", "verified-version")
					w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
					if r.Method == http.MethodGet {
						readbacks++
						w.Write(payload)
					}
				case r.Method == http.MethodPost && values.Has("uploads"):
					io.WriteString(w, `<InitiateMultipartUploadResult><UploadId>backup-test</UploadId></InitiateMultipartUploadResult>`)
				case r.Method == http.MethodPut && tc.multipart:
					uploadedParts++
					part, err := io.ReadAll(r.Body)
					start := int64(uploadedParts-1) * partSize
					if err != nil || values.Get("partNumber") != strconv.Itoa(uploadedParts) || start >= int64(len(payload)) || !bytes.Equal(part, payload[start:min(start+partSize, int64(len(payload)))]) {
						t.Error("multipart upload changed part numbering or payload")
					}
					w.Header().Set("ETag", `"part-`+values.Get("partNumber")+`"`)
				case commit:
					publications++
					if !tc.multipart {
						body, err := io.ReadAll(r.Body)
						if err != nil || !bytes.Equal(body, payload) {
							t.Error("single put changed the payload")
						}
					}
					accepted = true
					if tc.backup {
						// A competing exact write made the target available before commit.
						w.WriteHeader(http.StatusPreconditionFailed)
						io.WriteString(w, `<Error><Code>PreconditionFailed</Code></Error>`)
						return
					}
					w.Header().Set("X-Amz-Version-Id", "verified-version")
					io.WriteString(w, `<CompleteMultipartUploadResult><Bucket>backup-bucket</Bucket><ETag>verified-object</ETag></CompleteMultipartUploadResult>`)
				default:
					t.Error("unexpected upload request", r.Method, r.URL.RawQuery)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			ctx := context.Background()
			provider := secrets{"fixture": []byte(`{"access_key":"test-key","secret_key":"test-secret","session_token":""}`)}
			store, err := NewS3(ctx, S3Config{Endpoint: server.URL, Bucket: "backup-bucket", Region: "us-east-1", AddressingStyle: "path", Authentication: "credential", CredentialID: "fixture"}, provider, server.Client().Transport)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(payload)
			target := catalog.Publication{Key: "object", Size: int64(len(payload)), Digest: hex.EncodeToString(digest[:])}
			source := bytesFile(t, payload)
			publish := store.PublishImmutable
			if tc.backup {
				publish = store.PublishBackupImmutable
			}
			var journal catalog.Publication
			result, err := publish(ctx, target, source, func(p catalog.Publication) (catalog.Publication, error) {
				journal = p
				return p, nil
			})
			if err != nil || result.Version != "verified-version" || !journal.CompletionRequested || tc.multipart && (journal.UploadID != "backup-test" || len(journal.Parts) != 2) {
				t.Fatalf("upload did not retain its journal and verify the destination: %v", err)
			}
			result, err = publish(ctx, result, source, func(p catalog.Publication) (catalog.Publication, error) {
				t.Error("exact replay should use its previously published target")
				return p, nil
			})
			if err != nil || result.Version != "verified-version" {
				t.Fatalf("same-intent retry did not reconcile: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if publications != 1 || readbacks != 2 || tc.multipart && uploadedParts != 2 {
				t.Fatal("backup did not independently verify each qualifying operation")
			}
		})
	}
}

func TestS3BackupCopyAndMarker(t *testing.T) {
	const sourceBytes = "verified audio"
	const sourceVersion = "source+/=&version"
	const markerBytes = `{"mode":"self-contained"}`
	publication := func(key, body string) catalog.Publication {
		digest := sha256.Sum256([]byte(body))
		return catalog.Publication{Key: key, Size: int64(len(body)), Digest: hex.EncodeToString(digest[:])}
	}
	objects := map[string]string{
		"/source-bucket/live/media":      sourceBytes,
		"/backup-bucket/capture/corrupt": "corrupted copy",
	}
	var mu sync.Mutex
	writes := map[string]int{}
	reads := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key := r.URL.Path
		if r.Method == http.MethodHead || r.Method == http.MethodGet {
			body, exists := objects[key]
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			version, tag := "backup-version", "backup-etag"
			if key == "/source-bucket/live/media" {
				version, tag = sourceVersion, "source-etag"
				if r.URL.Query().Get("versionId") != sourceVersion {
					t.Error("source HEAD did not pin the accepted version")
				}
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Header().Set("ETag", `"`+tag+`"`)
			w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
			w.Header().Set("X-Amz-Version-Id", version)
			if r.Method == http.MethodGet {
				reads[key]++
				io.WriteString(w, body)
			}
			return
		}
		writes[key]++
		if r.Method != http.MethodPut || r.Header.Get("If-None-Match") != "*" || !strings.Contains(r.Header.Get("Authorization"), "if-none-match") {
			t.Error("backup publication omitted its signed create-only guard")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch key {
		case "/backup-bucket/capture/manifest.json":
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != markerBytes || r.Header.Get("X-Amz-Content-Sha256") != publication("manifest.json", markerBytes).Digest {
				t.Error("incorrect commit marker bytes")
			}
			objects[key] = markerBytes
			// A competing same-intent writer can establish the exact marker
			// before this request gets its conditional response.
			w.WriteHeader(http.StatusPreconditionFailed)
			io.WriteString(w, `<Error><Code>PreconditionFailed</Code></Error>`)
		case "/backup-bucket/capture/unsupported":
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			io.WriteString(w, `<Error><Code>EntityTooLarge</Code></Error>`)
		case "/backup-bucket/capture/denied":
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `<Error><Code>AccessDenied</Code></Error>`)
		case "/backup-bucket/capture/audio":
			if r.Header.Get("X-Amz-Copy-Source") != "source-bucket/live/media?versionId=source%2B%2F%3D%26version" ||
				r.Header.Get("X-Amz-Copy-Source-If-Match") != `"source-etag"` || !strings.Contains(r.Header.Get("Authorization"), "x-amz-copy-source-if-match") {
				t.Error("copy omitted its signed source identity")
			}
			objects[key] = sourceBytes
			io.WriteString(w, `<CopyObjectResult><ETag>backup-etag</ETag></CopyObjectResult>`)
		default:
			t.Error("backup attempted an unexpected write")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	provider := secrets{"fixture": []byte(`{"access_key":"test-key","secret_key":"test-secret","session_token":""}`)}
	store := func(bucket, prefix string) *S3 {
		t.Helper()
		s, err := NewS3(ctx, S3Config{Endpoint: server.URL, Bucket: bucket, Prefix: prefix, Region: "us-east-1", AddressingStyle: "path", Authentication: "credential", CredentialID: "fixture"}, provider, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	source, backup := store("source-bucket", "live"), store("backup-bucket", "capture")
	from := publication("media", sourceBytes)
	from.Version = sourceVersion
	for range 2 {
		copied, err := CopyVerified(ctx, source, from, backup, publication("audio", sourceBytes))
		if err != nil || copied.Version != "backup-version" {
			t.Fatalf("copy did not verify the newly stored target version: %v", err)
		}
	}
	for _, tc := range []struct{ key, code string }{
		{"corrupt", "checksum_mismatch"}, {"unsupported", "unsupported_capability"}, {"denied", "unavailable"},
	} {
		if _, err := CopyVerified(ctx, source, from, backup, publication(tc.key, sourceBytes)); err == nil || contracts.SafeError(err).Code != tc.code {
			t.Fatalf("%s: expected %s, got %v", tc.key, tc.code, err)
		}
	}
	marker := publication("manifest.json", markerBytes)
	for range 2 {
		if err := backup.PutBackupMarker(ctx, marker, []byte(markerBytes)); err != nil {
			t.Fatal(err)
		}
	}
	otherMarker := publication("manifest.json", "different valid bytes")
	if err := backup.PutBackupMarker(ctx, otherMarker, []byte("different valid bytes")); err == nil || contracts.SafeError(err).Code != "checksum_mismatch" {
		t.Fatalf("different marker content must fail: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if writes["/backup-bucket/capture/audio"] != 1 || writes["/backup-bucket/capture/manifest.json"] != 1 ||
		writes["/backup-bucket/capture/corrupt"] != 0 || reads["/backup-bucket/capture/audio"] != 2 ||
		reads["/backup-bucket/capture/manifest.json"] != 2 || reads["/source-bucket/live/media"] != 0 {
		t.Fatal("backup bypassed independent readback or submitted an unnecessary write")
	}
}
