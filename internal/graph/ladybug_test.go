//go:build system_ladybug

package graph

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
)

func TestRealLadybugOrderedReferences(t *testing.T) {
	a, e := OpenLadybug(filepath.Join(t.TempDir(), "graph"))
	if e != nil {
		t.Fatal(e)
	}
	qualifyAdapter(t, a)
}

func TestRealLadybugQueryKeepsCallerDeadline(t *testing.T) {
	a, err := OpenLadybug(filepath.Join(t.TempDir(), "graph"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	s, err := a.(*adapter).engine.Begin(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Rollback(t.Context())

	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	_, err = s.Query(ctx, false,
		"UNWIND range(1, $size) AS x UNWIND range(1, $size) AS y RETURN sum(x * y) AS total",
		map[string]any{"size": int64(20000)})
	if err == nil || contracts.SafeError(err).Code != "cancelled" {
		t.Fatalf("the earlier caller deadline did not interrupt the native query: %v", err)
	}
	if rows, err := s.Query(t.Context(), false, "RETURN 7 AS value", nil); err != nil || len(rows) != 1 {
		t.Fatalf("the interrupt carried into the next statement: %v", err)
	}
}
func TestRealLadybugNativeReadOnly(t *testing.T) {
	a, e := OpenLadybug(filepath.Join(t.TempDir(), "graph"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if e = a.EnsureSchema(context.Background()); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Query(context.Background(), "ladybug-cypher", "MATCH (n:Entity) RETURN count(n) AS count", nil); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Query(context.Background(), "ladybug-cypher", "CREATE (:Entity {id:'effect'})", nil); e == nil {
		t.Fatal("native write executed")
	}
}
