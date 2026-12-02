// SPDX-License-Identifier: Apache-2.0
package backendsetup

import (
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/secrets"
	"github.com/shruggietech/insonic/internal/workspace"
)

func TestRestoredGraphPredecessorNormalizesOnlyRestoredIdentity(t *testing.T) {
	old, err := workspace.Init(t.TempDir(), "Elected graph fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err = retainIntent(old, "session"); err != nil {
		t.Fatal(err)
	}
	if err = secrets.Select(old, "session"); err != nil {
		t.Fatal(err)
	}
	active := *old
	active.Config.WorkspaceID = contracts.ID()
	active.Config.CredentialNamespaceID = old.CredentialNamespace()
	prior, err := RestoredGraphPredecessor(&active)
	if err != nil || prior.Config.WorkspaceID != old.Config.WorkspaceID {
		t.Fatalf("exact predecessor was not recovered: %v", err)
	}
	for _, modify := range []func(*workspace.Workspace){
		func(w *workspace.Workspace) { w.Config.DisplayName = "Changed plan" },
		func(w *workspace.Workspace) { w.Config.CredentialNamespaceID = contracts.ID() },
		func(w *workspace.Workspace) {
			w.Config.Profiles.Graph.Configuration = map[string]any{"path": "foreign.lbug"}
		},
	} {
		changed := active
		modify(&changed)
		if _, err := RestoredGraphPredecessor(&changed); err == nil {
			t.Fatal("edited workspace configuration passed original plan proof")
		}
	}
}
