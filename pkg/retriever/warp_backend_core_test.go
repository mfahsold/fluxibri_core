//go:build warp_core

package retriever

import (
    "path/filepath"
    "testing"

    "github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

func buildTestStore(t *testing.T) (*warpstore.Store, []float32) {
    t.Helper()
    embeds := [][]float32{
        {1, 0, 0, 0.5},
        {0.9, 0.1, 0.2, 0.6},
        {-0.8, -0.1, 0.3, -0.4},
        {0.5, 0.7, -0.2, 0.2},
        {0.48, 0.69, -0.25, 0.18},
    }
    dir := t.TempDir()
    opts := warpstore.DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
    opts.EnableMemvid = false
    store, err := warpstore.BuildWithOptions(opts, embeds)
    if err != nil {
        t.Fatalf("build err: %v", err)
    }
    store.SetRefineThreshold(0.25)
    query := []float32{0.52, 0.65, -0.21, 0.22}
    return store, query
}

func TestWarpBackendShouldRefineViaTreeFlag(t *testing.T) {
    store, query := buildTestStore(t)
    ids, err := store.RetrieveTokens(query, 3)
    if err != nil {
        t.Fatalf("retrieve err: %v", err)
    }
    backend := &warpBackend{store: store, autoRefineMargin: 0.12}
    if !backend.shouldRefine(query, ids) {
        t.Fatalf("expected tree heuristic to trigger auto-refine, ids=%v", ids)
    }
}

func TestWarpBackendShouldRefineViaBoundsMargin(t *testing.T) {
    store, query := buildTestStore(t)
    ids, err := store.Query(query, 3)
    if err != nil {
        t.Fatalf("query err: %v", err)
    }
    backend := &warpBackend{store: store, autoRefineMargin: 0.015}
    if !backend.shouldRefine(query, ids) {
        t.Fatalf("expected bounds margin to trigger auto-refine, ids=%v", ids)
    }
}
