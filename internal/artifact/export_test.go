// SPDX-License-Identifier: Apache-2.0
package artifact

import (
	"bytes"
	"context"
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
)

func TestOriginalVerifiedCopyAndLeaseCleanup(t *testing.T) {
	ctx := context.Background()
	service := testService(t)
	input := []byte("exact input bytes")
	source := bytesFile(t, input)
	publication, err := service.Publish(ctx, contracts.ID(), source.Name(), "original-source")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	got, err := service.CopyVerified(ctx, publication.ID, &output)
	if err != nil || got.Digest != publication.Digest || !bytes.Equal(output.Bytes(), input) {
		t.Fatal(got.Digest, output.String(), err)
	}
	store := service.Store.(*routedStore).defaultStore.(*Filesystem)
	if err := store.root.WriteFile(publication.Key, []byte("wrong input bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	_, err = service.CopyVerified(ctx, publication.ID, &output)
	if err == nil || contracts.SafeError(err).Code != "checksum_mismatch" {
		t.Fatal("corrupt original transferred as verified", err)
	}
	got, err = service.Catalog.Publication(ctx, publication.ID)
	if err != nil || len(got.Leases) != 0 {
		t.Fatal("copy left its lease recorded", got.Leases, err)
	}
}
