// SPDX-License-Identifier: Apache-2.0
package desktop

import (
	"errors"
	"github.com/shruggietech/insonic/internal/contracts"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestOfflineHelpBeforeWorkspaceAndOpeningFailure(t *testing.T) {
	files := fstest.MapFS{"offline-manifest.json": {Data: []byte("{\"version\":\"" + contracts.Version + "\",\"entrypoint\":\"docs/index.html\"}")}, "docs/index.html": {Data: []byte("<h1>installed help</h1>")}}
	b := &Bridge{helpAssets: files}
	response := b.OpenHelp()
	if response.Error != nil || response.Result.(map[string]any)["url"] != "/assets/help/docs/index.html" {
		t.Fatal(response)
	}
	delete(files, "docs/index.html")
	response = b.OpenHelp()
	if response.Error == nil || response.Error.Reason != "documentation_open" {
		t.Fatal(response)
	}
}

func TestOfflineHelpTopicsUseInstalledPages(t *testing.T) {
	files := fstest.MapFS{
		"offline-manifest.json":           {Data: []byte("{\"version\":\"" + contracts.Version + "\",\"entrypoint\":\"docs/index.html\"}")},
		"docs/index.html":                 {Data: []byte("<h1>Help</h1>")},
		"docs/latest/secrets/index.html":  {Data: []byte("<h1>Credentials</h1>")},
		"docs/latest/speakers/index.html": {Data: []byte("<h1>Speakers and terminology</h1>")},
	}
	b := &Bridge{helpAssets: files}
	for topic, want := range map[string]string{
		"secrets": "/assets/help/docs/latest/secrets/index.html",
		"terms":   "/assets/help/docs/latest/speakers/index.html#specialized-terms",
	} {
		response := b.OpenHelpTopic(topic)
		if response.Error != nil || response.Result.(map[string]any)["url"] != want {
			t.Fatal(topic, response)
		}
	}
	if response := b.OpenHelpTopic("storage"); response.Error == nil || response.Error.Reason != "documentation_open" {
		t.Fatal(response)
	}
}

func TestOfflineHelpPolicyDoesNotRestrictRuntimeRequests(t *testing.T) {
	handler := HelpAssetPolicy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, name := range []string{"/assets/help/docs/index.html", "/assets/help/brand/fonts/fonts.css", "/runtime/operate"} {
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, httptest.NewRequest("GET", name, nil))
		policy := out.Header().Get("Content-Security-Policy")
		if strings.HasPrefix(name, "/assets/help/") {
			if !strings.Contains(policy, "connect-src 'none'") || !strings.Contains(policy, "font-src 'self'") {
				t.Fatal(name, policy)
			}
		} else if policy != "" {
			t.Fatal("help policy changed runtime access", policy)
		}
	}
}

func TestOfflineHelpReferenceDispatchBeforeWorkspace(t *testing.T) {
	var opened []string
	b := &Bridge{referenceOpen: func(target string) error { opened = append(opened, target); return nil }}
	target := "https://example.org/learning?one=1&two=2#topic"
	if response := b.OpenHelpReference(target); response.Error != nil || len(opened) != 1 || opened[0] != target {
		t.Fatal(response, opened)
	}
	for _, bad := range []string{"file:///private.html", "javascript:alert(1)", "https://wails.localhost/assets/help/index.html", "https://user:password@example.org/"} {
		if response := b.OpenHelpReference(bad); response.Error == nil || len(opened) != 1 {
			t.Fatal(response, opened)
		}
	}
	b.referenceOpen = func(string) error { return errors.New("association unavailable") }
	if response := b.OpenHelpReference(target); response.Error == nil || response.Error.Reason != "documentation_open" {
		t.Fatal(response)
	}
}
