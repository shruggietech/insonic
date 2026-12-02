// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"github.com/shruggietech/insonic/internal/contracts"
)

func (a *App) catalogQueryContext(ctx context.Context, q contracts.QueryInput, cause error) (any, error) {
	typed, ok := cause.(*contracts.Error)
	if !ok || (typed.Code != "unavailable" && typed.Code != "operation_failed" && typed.Code != "unsupported_capability" && typed.Code != "input_limit" && typed.Code != "output_limit") {
		return nil, cause
	}
	out, e := a.runCatalogQuery(ctx, q)
	if e != nil {
		return nil, e
	}
	out.Basis = "current-catalog-fallback"
	out.GraphError = typed.Code
	return out, nil
}
