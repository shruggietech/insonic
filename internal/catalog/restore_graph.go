// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/workspace"
)

// WithRestoredGraphProof allows a graph owner update only for the exact
// completed portable activation and its former provisioning-only scope.
// The previous scope stays fenced against catalog writers until the update
// has checked graph emptiness and committed its own transaction.
func (s *Store) WithRestoredGraphProof(ctx context.Context, active, prior *workspace.Workspace, update func() error) error {
	if active == nil || prior == nil || update == nil || active.Config.WorkspaceID != s.workspace ||
		prior.Config.WorkspaceID == s.workspace || !contracts.ValidID(prior.Config.WorkspaceID) ||
		active.Root != prior.Root || active.Control != prior.Control {
		return contracts.Fail("workspace_mismatch")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return sanitize(e)
	}
	defer tx.Rollback()

	var pendingHash, pendingRaw, completeHash, completeRaw string
	e = s.row(ctx, tx, "SELECT p.digest,p.result,c.digest,c.result FROM operation_receipt p JOIN operation_receipt c ON p.workspace_id=c.workspace_id WHERE p.workspace_id=? AND p.id=? AND c.id=?",
		s.workspace, operationID("portable-activation-pending"), operationID("portable-activation-complete")).Scan(&pendingHash, &pendingRaw, &completeHash, &completeRaw)
	if e != nil {
		return sanitize(e)
	}
	var pending struct {
		Digest string `json:"portable_activation_pending"`
	}
	var complete struct {
		Digest string `json:"portable_activation_complete"`
	}
	if strict([]byte(pendingRaw), &pending) != nil || strict([]byte(completeRaw), &complete) != nil ||
		!digestPattern.MatchString(pending.Digest) || pending.Digest != complete.Digest ||
		pendingHash != hash([]byte("portable-activation-pending:"+pending.Digest)) ||
		completeHash != hash([]byte("portable-activation-complete:"+complete.Digest)) {
		return contracts.Fail("workspace_mismatch")
	}
	ok, e := s.restoredPortableWorkspace(ctx, complete.Digest, active, tx.QueryRowContext)
	if e != nil {
		return e
	}
	if !ok {
		return contracts.Fail("workspace_mismatch")
	}

	previous := *s
	previous.workspace = prior.Config.WorkspaceID
	q := "SELECT revision FROM workspace WHERE id=?"
	if s.backend == "postgresql" {
		q += " FOR UPDATE"
	}
	var revision int64
	if e = s.row(ctx, tx, q, previous.workspace).Scan(&revision); e != nil {
		return sanitize(e)
	}
	if revision != 1 {
		return contracts.Fail("workspace_mismatch")
	}
	if e = previous.transferBarrier(WithoutTransfer(ctx), tx); e != nil {
		return sanitize(e)
	}
	if e = previous.checkRestoreDestination(ctx, tx, revision, prior, true); e != nil {
		return sanitize(e)
	}
	return update()
}
