// SPDX-License-Identifier: Apache-2.0
package artifact

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/qualificationtiming"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

type secrets map[string][]byte

func (s secrets) Resolve(ctx context.Context, id string) ([]byte, error) { return s[id], nil }
func (s secrets) Status(ctx context.Context, id string) (string, error)  { return "available", nil }
func TestS3RangeAndSigning(t *testing.T) {
	signed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signed = strings.Contains(r.Header.Get("Authorization"), "Credential=fixture-access/")
		w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
		w.Header().Set("ETag", `"fixture"`)
		if r.Method == "HEAD" {
			w.Header().Set("Content-Length", "6")
			return
		}
		w.Header().Set("Content-Length", "6")
		w.Write([]byte("abcdef"))
	}))
	defer server.Close()
	raw, _ := json.Marshal(S3Credentials{"fixture-access", "fixture-secret", ""})
	s, e := NewS3(context.Background(), S3Config{Endpoint: server.URL, Bucket: "fixture", Region: "us-east-1", AddressingStyle: "path", Authentication: "credential", CredentialID: "fixture"}, secrets{"fixture": raw}, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = s.OpenRange(context.Background(), catalog.Publication{Key: "objects/object", Size: 6}, 1, 2); e == nil || contracts.SafeError(e).Reason != "asset_size" {
		t.Fatal("provider ignored range without the size diagnosis", e)
	}
	if !signed {
		t.Fatal("explicit credentials not signed")
	}
}

func TestS3EnvironmentCredentials(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "aws-fixture-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "aws-fixture-secret")
	t.Setenv("AWS_SESSION_TOKEN", "aws-fixture-token")
	for _, key := range []string{"INSONIC_S3_ACCESSKEY", "INSONIC_S3_SECRETKEY"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name       string
		env        map[string]string
		wantAccess string
		wantToken  string
	}{
		{
			name:       "insonic pair takes precedence",
			env:        map[string]string{"INSONIC_S3_ACCESSKEY": "insonic-fixture-access", "INSONIC_S3_SECRETKEY": "insonic-fixture-secret"},
			wantAccess: "insonic-fixture-access",
		},
		{
			name:       "fallback preserves AWS session token",
			wantAccess: "aws-fixture-access",
			wantToken:  "aws-fixture-token",
		},
		{
			name: "missing Insonic access key",
			env:  map[string]string{"INSONIC_S3_SECRETKEY": "insonic-fixture-secret"},
		},
		{
			name: "missing Insonic secret key",
			env:  map[string]string{"INSONIC_S3_ACCESSKEY": "insonic-fixture-access"},
		},
		{
			name: "empty Insonic key prevents fallback",
			env:  map[string]string{"INSONIC_S3_ACCESSKEY": ""},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.Contains(r.Header.Get("Authorization"), "Credential="+tc.wantAccess+"/") {
					t.Error("bucket request was not signed with the expected access key")
				}
				if r.Header.Get("X-Amz-Security-Token") != tc.wantToken {
					t.Error("bucket request did not use the expected session token")
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()
			ctx := context.Background()
			store, err := NewS3(ctx, S3Config{Endpoint: server.URL, Bucket: "fixture", Region: "us-east-1", AddressingStyle: "path", Authentication: "environment"}, nil, nil)
			if tc.wantAccess == "" {
				if err == nil || contracts.SafeError(err).Code != "unavailable" {
					t.Fatal("incomplete environment credentials were accepted", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if exists, err := store.ProbeBucket(ctx); !exists || err != nil {
				t.Fatal("bucket probe failed", err)
			}
		})
	}
}

func TestS3WrongRangeDoesNotInventVersionMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
		w.Header().Set("ETag", `"fixture"`)
		w.Header().Set("Content-Length", "2")
		w.Header().Set("Content-Range", "bytes 0-1/6")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte("ab"))
	}))
	defer server.Close()
	s, e := NewS3(context.Background(), S3Config{Endpoint: server.URL, Bucket: "fixture", Region: "us-east-1", AddressingStyle: "path", Authentication: "anonymous"}, nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	_, e = s.OpenRange(context.Background(), catalog.Publication{Key: "objects/object", Size: 6}, 1, 2)
	if e == nil || contracts.SafeError(e).Reason != "artifact_range" {
		t.Fatal(e)
	}
}

func TestS3UnknownCompletionAbortStaysPending(t *testing.T) {
	var heads atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" {
			heads.Add(1)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`<Error><Code>NoSuchUpload</Code><Message>Gone</Message></Error>`))
	}))
	defer server.Close()
	s, e := NewS3(context.Background(), S3Config{Endpoint: server.URL, Bucket: "fixture", Region: "us-east-1", Authentication: "anonymous", AddressingStyle: "path"}, nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, requested := range []bool{false, true} {
		p := catalog.Publication{Key: "objects/uncertain", UploadID: "unknown", CompletionRequested: requested, State: "pending"}
		if e = s.Abort(context.Background(), p); e == nil {
			t.Fatal("uncertain completion declared aborted")
		}
	}
	if heads.Load() < 8 {
		t.Fatal("bounded visibility observations absent")
	}
}

func TestS3MultipartRecovery(t *testing.T) {
	data := append(bytes.Repeat([]byte{0xa5}, int(partSize)), []byte("distinct last part")...)
	scenarios := []struct {
		name       string
		transient  bool
		cancel     bool
		stale      bool
		completion bool
	}{
		{name: "retry", transient: true},
		{name: "cancel", transient: true, cancel: true},
		{name: "restart absent upload", stale: true},
		{name: "preserve uncertain completion", stale: true, completion: true},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), qualificationtiming.Duration("request_seconds"))
			defer cancel()
			var first, last, listed, initiated atomic.Int64
			var complete, restartSaved atomic.Bool
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/fixture/objects/retry" {
					t.Error("multipart request changed the object key")
				}
				values := r.URL.Query()
				switch {
				case r.Method == http.MethodHead && !complete.Load():
					w.WriteHeader(http.StatusNotFound)
				case r.Method == http.MethodGet && values.Get("uploadId") == "expired-upload":
					listed.Add(1)
					w.WriteHeader(http.StatusNotFound)
					io.WriteString(w, `<Error><Code>NoSuchUpload</Code></Error>`)
				case r.Method == http.MethodHead || r.Method == http.MethodGet:
					w.Header().Set("Content-Length", fmt.Sprint(len(data)))
					w.Header().Set("ETag", `"object"`)
					w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
					w.Header().Set("X-Amz-Version-Id", "test-version")
					if r.Method == http.MethodGet {
						w.Write(data)
					}
				case r.Method == http.MethodPost && values.Has("uploads"):
					initiated.Add(1)
					io.WriteString(w, `<InitiateMultipartUploadResult><UploadId>test-upload</UploadId></InitiateMultipartUploadResult>`)
				case r.Method == http.MethodPut && values.Get("uploadId") == "test-upload":
					if scenario.stale && !restartSaved.Load() {
						t.Error("replacement upload sent bytes before its reset journal was saved")
					}
					var want []byte
					var fail bool
					switch values.Get("partNumber") {
					case "1":
						first.Add(1)
						want = data[:partSize]
					case "2":
						fail = last.Add(1) == 1 && scenario.transient
						want = data[partSize:]
					default:
						t.Error("unexpected part number")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					got, err := io.ReadAll(r.Body)
					md, sha := md5.Sum(want), sha256.Sum256(want)
					if err != nil || !bytes.Equal(got, want) || r.ContentLength != int64(len(want)) ||
						r.Header.Get("Content-MD5") != base64.StdEncoding.EncodeToString(md[:]) ||
						r.Header.Get("X-Amz-Content-Sha256") != hex.EncodeToString(sha[:]) {
						t.Errorf("upload changed part %s bytes, length or checksums", values.Get("partNumber"))
					}
					if fail {
						if scenario.cancel {
							cancel()
						}
						w.WriteHeader(http.StatusServiceUnavailable)
						io.WriteString(w, `<Error><Code>SlowDown</Code></Error>`)
						return
					}
					w.Header().Set("ETag", `"part-`+values.Get("partNumber")+`"`)
				case r.Method == http.MethodPost && values.Get("uploadId") == "test-upload":
					complete.Store(true)
					w.Header().Set("X-Amz-Version-Id", "test-version")
					io.WriteString(w, `<CompleteMultipartUploadResult><Bucket>fixture</Bucket><Key>objects/retry</Key><ETag>object</ETag></CompleteMultipartUploadResult>`)
				default:
					t.Errorf("unexpected fixture request: %s", r.Method)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			credential, _ := json.Marshal(S3Credentials{"fixture-access", "fixture-secret", ""})
			store, err := NewS3(ctx, S3Config{Endpoint: server.URL, Bucket: "fixture", Region: "us-east-1", Authentication: "credential", CredentialID: "fixture", AddressingStyle: "path"}, secrets{"fixture": credential}, server.Client().Transport)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			digest := sha256.Sum256(data)
			p := catalog.Publication{ID: contracts.ID(), Key: "objects/retry", Size: int64(len(data)), Digest: hex.EncodeToString(digest[:]), State: "pending"}
			if scenario.stale {
				p.UploadID = "expired-upload"
				p.PartSize = partSize
				p.Parts = []catalog.UploadPart{{Number: 1, Size: partSize, ETag: "expired-part"}}
				p.CompletionRequested = scenario.completion
			}
			var saves int
			got, err := store.PublishImmutable(ctx, p, bytesFile(t, data), func(next catalog.Publication) (catalog.Publication, error) {
				saves++
				if next.ID != p.ID || next.Key != p.Key || next.Digest != p.Digest || next.Size != p.Size {
					t.Error("publication intent changed")
				}
				if scenario.stale && saves == 1 && next.UploadID == "test-upload" && len(next.Parts) == 0 && !next.CompletionRequested {
					restartSaved.Store(true)
				}
				return next, nil
			})
			if scenario.completion {
				if err == nil || contracts.SafeError(err).Code != "unavailable" || listed.Load() != 1 || initiated.Load() != 0 || saves != 0 || complete.Load() || got.UploadID != p.UploadID || len(got.Parts) != 1 || got.Parts[0] != p.Parts[0] || !got.CompletionRequested {
					t.Fatalf("uncertain completion changed the existing upload: listed=%d initiated=%d saved=%d error=%v", listed.Load(), initiated.Load(), saves, err)
				}
				return
			}
			if scenario.cancel {
				if err == nil || contracts.SafeError(err).Code != "cancelled" || first.Load() != 1 || last.Load() != 1 || len(got.Parts) != 1 || complete.Load() || got.CompletionRequested {
					t.Fatalf("cancelled upload retried or published: first=%d last=%d journal=%d error=%v", first.Load(), last.Load(), len(got.Parts), err)
				}
				return
			}
			wantLast := int64(1)
			if scenario.transient {
				wantLast = 2
			}
			if err != nil || first.Load() != 1 || last.Load() != wantLast || initiated.Load() != 1 || len(got.Parts) != 2 || !complete.Load() || !got.CompletionRequested || got.Version != "test-version" {
				t.Fatalf("retry failed exact publication: first=%d last=%d journal=%d error=%v", first.Load(), last.Load(), len(got.Parts), err)
			}
			if scenario.stale && (listed.Load() != 1 || !restartSaved.Load()) {
				t.Fatal("missing old-upload readback or reset journal")
			}
		})
	}
}

func TestS3MissingCredentialAndURL(t *testing.T) {
	for _, c := range []S3Config{{Endpoint: "https://user:secret@example.com", Bucket: "bucket", Region: "region", Authentication: "anonymous", AddressingStyle: "path"}, {Endpoint: "https://example.com", Bucket: "bucket", Region: "region", Authentication: "credential", AddressingStyle: "path", CredentialID: "missing"}} {
		_, e := NewS3(context.Background(), c, nil, nil)
		if e == nil || strings.Contains(e.Error(), "secret") {
			t.Fatal("credential configuration admitted/leaked")
		}
	}
}

func TestS3RemoteHTTPRefusedBeforeCredentialUse(t *testing.T) {
	for _, endpoint := range []string{"http://storage.example.com", "http://203.0.113.4:9000", "http://[2001:db8::1]:9000"} {
		for _, authentication := range []string{"anonymous", "credential", "environment"} {
			if _, e := NewS3(context.Background(), S3Config{Endpoint: endpoint, Bucket: "fixture", Region: "us-east-1", Authentication: authentication, AddressingStyle: "path"}, nil, nil); e == nil {
				t.Fatal("remote HTTP accepted", endpoint, authentication)
			}
		}
	}
	for _, endpoint := range []string{"http://localhost:9000", "http://127.0.0.1:9000", "http://[::1]:9000", "http://10.1.2.3:9000", "https://storage.example.com"} {
		s, e := NewS3(context.Background(), S3Config{Endpoint: endpoint, Bucket: "fixture", Region: "us-east-1", Authentication: "anonymous", AddressingStyle: "path"}, nil, nil)
		if e != nil {
			t.Fatal("explicit local HTTP/remote HTTPS refused", e)
		}
		s.Close()
	}
}
