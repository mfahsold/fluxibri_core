package latent

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

func TestPanelBuilderUsesWarpStore(t *testing.T) {
	embeds := [][]float32{
		{0.9, 0.1},
		{0.2, 0.8},
		{0.05, 0.95},
	}
	dir := t.TempDir()
	opts := warpstore.DefaultBuildOptions(filepath.Join(dir, "warp.gob"))
	opts.EnableMemvid = false
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build warp store: %v", err)
	}

	panelStore := NewPanelStore(8)
	builder := NewPanelBuilder(panelStore, WithWarpStore(store))

	req := PanelBuildRequest{
		SessionID:      "session-warp",
		TopK:           2,
		PanelSize:      8,
		VectorDim:      2,
		QuestionVector: []float32{0.9, 0.1},
	}

	res, err := builder.Build(context.Background(), req)
	if err != nil {
		t.Fatalf("build panel: %v", err)
	}
	if res.RetrievedChunks == 0 {
		t.Fatalf("expected warp retrieval to return results")
	}
	if res.AddedChunks == 0 {
		t.Fatalf("expected warp chunks added, got %d", res.AddedChunks)
	}

	foundWarp := false
	for _, meta := range res.Panel.Metadata {
		if meta.Source == "warp_chunk" {
			foundWarp = true
			if meta.ChunkID == "" {
				t.Fatalf("warp chunk missing chunk id")
			}
			if meta.Score <= 0 {
				t.Fatalf("warp chunk score not populated: %f", meta.Score)
			}
		}
	}
	if !foundWarp {
		t.Fatalf("warp chunk metadata not found in panel")
	}
}

func TestAlignVectorPadsAndTrims(t *testing.T) {
	t.Parallel()

	vec := []float32{1, 2, 3}
	trimmed := alignVector(vec, 2)
	if len(trimmed) != 2 {
		t.Fatalf("trimmed length = %d, want 2", len(trimmed))
	}
	if trimmed[0] != 1 || trimmed[1] != 2 {
		t.Fatalf("trimmed vector mismatch: %v", trimmed)
	}

	padded := alignVector([]float32{4, 5}, 4)
	if len(padded) != 4 {
		t.Fatalf("padded length = %d, want 4", len(padded))
	}
	if padded[0] != 4 || padded[1] != 5 || padded[2] != 0 || padded[3] != 0 {
		t.Fatalf("padded vector mismatch: %v", padded)
	}

	same := alignVector([]float32{7, 8}, 2)
	if len(same) != 2 || same[0] != 7 || same[1] != 8 {
		t.Fatalf("expected untouched vector, got %v", same)
	}
}
