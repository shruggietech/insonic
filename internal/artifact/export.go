// SPDX-License-Identifier: Apache-2.0
package artifact

import (
	"context"
	"io"
	"time"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

// CopyVerified streams an immutable publication under a read lease. A caller
// must stage its output until this method verifies the complete byte identity.
func (s *Service) CopyVerified(ctx context.Context, id string, destination io.Writer) (publication catalog.Publication, err error) {
	publication, err = s.selected(ctx, id)
	if err != nil {
		return publication, err
	}
	if publication.State != "available" {
		return publication, contracts.Fail("unavailable")
	}
	leaseID := contracts.ID()
	if _, err = s.Catalog.ArtifactLease(ctx, id, leaseID, leaseID, s.TTL, false); err != nil {
		return publication, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, releaseErr := s.Catalog.ArtifactLease(cleanup, id, leaseID, leaseID, 0, true)
		if releaseErr == nil {
			releaseErr = s.Catalog.ForgetMaterialization(cleanup, id, leaseID)
		}
		if err == nil {
			err = releaseErr
		}
	}()
	work, finish := s.maintain(ctx, func(active context.Context) error {
		_, e := s.Catalog.RenewArtifactLease(active, id, leaseID, leaseID, s.TTL)
		return e
	})
	err = copyVerified(work, s.Store, publication, destination)
	if renewalErr := finish(); renewalErr != nil {
		return publication, renewalErr
	}
	return publication, err
}
