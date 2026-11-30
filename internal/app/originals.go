// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

type originalView struct {
	catalog.OriginalOccurrence
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

func (a *App) mediaOriginals(ctx context.Context, req contracts.Request) (any, error) {
	p, err := pageInput(req.Data)
	if err != nil {
		return nil, err
	}
	all, err := a.Catalog.OriginalOccurrences(ctx, req.ItemID)
	if err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	items := make([]originalView, 0, min(len(all), p.Limit))
	next := ""
	for _, occurrence := range all {
		if occurrence.ID <= p.After {
			continue
		}
		if len(items) == p.Limit {
			next = items[len(items)-1].ID
			break
		}
		publication, err := a.Catalog.Publication(ctx, occurrence.PublicationID)
		if err != nil {
			return nil, err
		}
		items = append(items, originalView{occurrence, publication.Digest, publication.Size})
	}
	status := "available"
	if len(all) == 0 {
		status = "unavailable"
	}
	return map[string]any{"media_id": req.ItemID, "items": items, "next_id": next, "original_preservation": status}, nil
}

func (a *App) exportOriginal(ctx context.Context, req contracts.Request) (any, error) {
	var input struct {
		Destination string `json:"destination"`
	}
	if strictPayload(req.Data, &input) != nil || !filepath.IsAbs(input.Destination) {
		return nil, contracts.Fail("invalid_request")
	}
	destination := filepath.Clean(input.Destination)
	name, parentPath := filepath.Base(destination), filepath.Dir(destination)
	if parentPath == destination || !filepath.IsLocal(name) {
		return nil, contracts.Fail("invalid_request")
	}
	occurrence, err := a.Catalog.OriginalOccurrence(ctx, req.ItemID)
	if err != nil {
		return nil, err
	}
	parent, err := os.OpenRoot(parentPath)
	if err != nil {
		return nil, &contracts.Error{Code: "unavailable", Message: "Open an existing destination directory and retry."}
	}
	defer parent.Close()
	if _, err = parent.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		return nil, originalExportDestinationError(err)
	}
	service, err := a.artifactServiceContext(ctx)
	if err != nil {
		return nil, err
	}
	stage := ".insonic-original-" + contracts.ID()
	file, err := parent.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, originalExportDestinationError(err)
	}
	defer parent.Remove(stage)
	publication, err := service.CopyVerified(ctx, occurrence.PublicationID, file)
	if err == nil && publication.Kind != "original-source" {
		err = contracts.Fail("conflict")
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, contracts.SafeError(err)
	}
	if ctx.Err() != nil {
		return nil, contracts.Fail("cancelled")
	}
	// Publish the flushed sibling via the opened directory and refuse replacement
	// even when another writer creates the destination during verification.
	if err = parent.Link(stage, name); err != nil {
		return nil, originalExportDestinationError(err)
	}
	return map[string]any{
		"occurrence_id": occurrence.ID, "media_id": occurrence.MediaID, "publication_id": publication.ID,
		"destination": destination, "sha256": publication.Digest, "size_bytes": publication.Size,
	}, nil
}

func originalExportDestinationError(err error) *contracts.Error {
	if err == nil || errors.Is(err, fs.ErrExist) {
		return &contracts.Error{Code: "conflict", Message: "The destination already exists. Select a new file."}
	}
	if contracts.CapacityFailure(err) {
		return contracts.Fail("insufficient_space")
	}
	return &contracts.Error{Code: "unavailable", Message: "The destination could not be written. Check its directory and access."}
}
