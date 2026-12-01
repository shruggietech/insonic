// SPDX-License-Identifier: Apache-2.0
package backendsetup

import (
	"bytes"
	"encoding/json"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/secrets"
	"github.com/shruggietech/insonic/internal/workspace"
	"io"
	"os"
	"path/filepath"
)

type provisionIntent struct {
	Version string           `json:"schema_version"`
	Mode    string           `json:"credential_backend"`
	Config  workspace.Config `json:"configuration"`
}

func intentBytes(w *workspace.Workspace, mode string) []byte {
	expected, _ := json.Marshal(provisionIntent{contracts.Version, mode, w.Config})
	return expected
}

// verifyIntent reads the retained identity without creating or changing it.
func verifyIntent(w *workspace.Workspace, mode string) error {
	raw, e := readIntent(w)
	if e != nil {
		return e
	}
	if !bytes.Equal(raw, intentBytes(w, mode)) {
		return contracts.Condition("conflict", "backend_pending_plan")
	}
	return nil
}

func readIntent(w *workspace.Workspace) ([]byte, error) {
	file := filepath.Join(w.Control, "provision-intent.json")
	st, e := os.Lstat(file)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > 2<<20 {
		return nil, contracts.Condition("conflict", "backend_pending_plan")
	}
	f, e := os.Open(file)
	if e != nil {
		return nil, contracts.Fail("unavailable")
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !opened.Mode().IsRegular() || !os.SameFile(st, opened) {
		return nil, contracts.Condition("conflict", "backend_pending_plan")
	}
	raw, e := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	if e != nil {
		return nil, contracts.Fail("unavailable")
	}
	if len(raw) > 2<<20 {
		return nil, contracts.Condition("conflict", "backend_pending_plan")
	}
	return bytes.TrimSpace(raw), nil
}

// RestoredGraphPredecessor finds the elected plan that a portable restore may
// have succeeded. The caller also verifies activation and the old catalog
// scope before admitting any graph ownership change.
func RestoredGraphPredecessor(current *workspace.Workspace) (*workspace.Workspace, error) {
	raw, e := readIntent(current)
	if e != nil {
		return nil, contracts.Fail("workspace_mismatch")
	}
	mode, e := secrets.ReadSelection(current)
	if e != nil {
		return nil, e
	}
	var intent provisionIntent
	if contracts.DecodeExplore(raw, &intent) != nil || !contracts.ValidID(intent.Config.WorkspaceID) || intent.Config.WorkspaceID == current.Config.WorkspaceID {
		return nil, contracts.Fail("workspace_mismatch")
	}
	prior := *current
	prior.Config = intent.Config
	if !bytes.Equal(raw, intentBytes(&prior, mode)) {
		return nil, contracts.Fail("workspace_mismatch")
	}
	successor := prior
	successor.Config.WorkspaceID = current.Config.WorkspaceID
	successor.Config.CredentialNamespaceID = prior.CredentialNamespace()
	if !bytes.Equal(intentBytes(&successor, mode), intentBytes(current, mode)) {
		return nil, contracts.Fail("workspace_mismatch")
	}
	return &prior, nil
}

// retainIntent runs under canonical workspace ownership, before secret or backend mutation.
// It intentionally survives failure and success as the exact owned bootstrap receipt.
func retainIntent(w *workspace.Workspace, mode string) error {
	file := filepath.Join(w.Control, "provision-intent.json")
	expected := intentBytes(w, mode)
	if e := verifyIntent(w, mode); e == nil {
		return nil
	} else if !os.IsNotExist(e) {
		return e
	}
	tmp, e := os.CreateTemp(w.Control, ".provision-intent-*")
	if e != nil {
		return contracts.Fail("unavailable")
	}
	defer os.Remove(tmp.Name())
	if e = tmp.Chmod(0600); e == nil {
		_, e = tmp.Write(append(expected, 10))
	}
	if e == nil {
		e = tmp.Sync()
	}
	closeErr := tmp.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return contracts.Fail("unavailable")
	}
	if e = os.Link(tmp.Name(), file); e != nil {
		return contracts.Fail("conflict")
	}
	return nil
}
