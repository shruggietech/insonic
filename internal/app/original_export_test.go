// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

type originalExportCatalog struct {
	catalog.Catalog
	occurrence catalog.OriginalOccurrence
}

func (c originalExportCatalog) OriginalOccurrence(_ context.Context, id string) (catalog.OriginalOccurrence, error) {
	if id != c.occurrence.ID {
		return catalog.OriginalOccurrence{}, contracts.Fail("not_found")
	}
	return c.occurrence, nil
}

func TestOriginalExportFreshDestination(t *testing.T) {
	a := configuredApp(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "source.wav")
	if err := os.WriteFile(source, []byte("original bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	assets, err := a.artifactService()
	if err != nil {
		t.Fatal(err)
	}
	publication, err := assets.Publish(context.Background(), contracts.ID(), source, "original-source")
	if err != nil {
		t.Fatal(err)
	}
	occurrence := catalog.OriginalOccurrence{ID: contracts.ID(), MediaID: contracts.ID(), PublicationID: publication.ID}
	a.Catalog = originalExportCatalog{a.Catalog, occurrence}
	export := func(destination string) error {
		data, _ := json.Marshal(map[string]string{"destination": destination})
		_, err := a.exportOriginal(context.Background(), contracts.Request{ItemID: occurrence.ID, Data: data})
		return err
	}
	destination := filepath.Join(dir, "copied original.wav")
	if err := export(destination); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(destination); err != nil || string(got) != "original bytes" {
		t.Fatal(string(got), err)
	}
	if err := export(destination); err == nil || contracts.SafeError(err).Code != "conflict" {
		t.Fatal("expected existing destination conflict", err)
	}
	if entries, err := filepath.Glob(filepath.Join(dir, ".insonic-original-*")); err != nil || len(entries) != 0 {
		t.Fatal("export left staging files", entries, err)
	}
	t.Run("symlink", func(t *testing.T) {
		link := filepath.Join(dir, "existing link.wav")
		if err := os.Symlink(destination, link); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if err := export(link); err == nil || contracts.SafeError(err).Code != "conflict" {
			t.Fatal("expected existing symlink conflict", err)
		}
		if got, err := os.Readlink(link); err != nil || got != destination {
			t.Fatal("existing symlink changed", got, err)
		}
	})
}
