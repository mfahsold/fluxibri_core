package main

import (
	"context"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"

	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	embeddingpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/embedding"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

func TestBuildPanelPrefersWarpVectors(t *testing.T) {
	metaPath := buildTestWarpStore(t)
	t.Setenv("LATENT_WARP_STORE_PATH", metaPath)

	// Capture debug logs emitted by BuildPanel to ensure warp vectors were used.
	core, recorded := observer.New(zap.DebugLevel)
	logging.Logger = zap.New(core)
	t.Cleanup(func() { logging.Logger = zap.NewNop() })

	vecDim := 3
	panelStore := latent.NewPanelStore(10)
	retriever := &stubRetrieverClient{
		resp: &pb.RetrievalResponse{Results: []*pb.Document{{DocId: "warp_1"}}},
	}
	embedder := &stubEmbeddingClient{
		encodeVec: make([]float32, vecDim),
	}
	ops := NewLatentOperations(panelStore, retriever, embedder)
	if ops.warpStore == nil {
		t.Fatalf("expected warp store to be loaded")
	}

	job := PicoJob{
		JobID:     "job",
		SessionID: "s1",
		Operation: "build_panel",
		Question:  "test",
		TopK:      1,
		PanelSize: 8,
		VectorDim: vecDim,
	}

	res, err := ops.BuildPanel(context.Background(), job)
	if err != nil {
		t.Fatalf("BuildPanel returned error: %v", err)
	}
	if !res.Success {
		t.Fatalf("BuildPanel reported failure: %+v", res)
	}
	if embedder.batchCalled {
		t.Fatalf("expected BatchEncode to be skipped when warp vectors available")
	}

	panel, err := ops.panelStore.Get(job.SessionID)
	if err != nil {
		t.Fatalf("panel lookup failed: %v", err)
	}
	if len(panel.Vectors) == 0 {
		t.Fatalf("panel is empty, expected warp vector")
	}
	if panel.Metadata[0].ChunkID != "warp_1" {
		t.Fatalf("expected first panel entry from warp chunk, got %q", panel.Metadata[0].ChunkID)
	}

	warpVec, err := ops.warpStore.GetVector(1)
	if err != nil {
		t.Fatalf("fetching warp vector failed: %v", err)
	}
	if len(warpVec) != len(panel.Vectors[0]) {
		t.Fatalf("dimension mismatch: warp=%d panel=%d", len(warpVec), len(panel.Vectors[0]))
	}
	for i := range warpVec {
		if warpVec[i] != panel.Vectors[0][i] {
			t.Fatalf("panel vector differs from warp vector at %d: got %f want %f", i, panel.Vectors[0][i], warpVec[i])
		}
	}

	if recorded.FilterMessage("added warp vectors to panel").Len() == 0 {
		t.Fatalf("expected debug log confirming warp vector usage")
	}
}

func buildTestWarpStore(t *testing.T) string {
	dir := t.TempDir()
	metaPath := filepath.Join(dir, "warp.gob")
	opts := warpstore.DefaultBuildOptions(metaPath)
	opts.EnableMemvid = false
	embeds := [][]float32{{1, 2, 3}, {4, 5, 6}}
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build warp store: %v", err)
	}
	if err := store.Save(); err != nil {
		t.Fatalf("save warp store: %v", err)
	}
	return metaPath
}

type stubRetrieverClient struct {
	resp *pb.RetrievalResponse
}

func (s *stubRetrieverClient) Retrieve(context.Context, *pb.RetrievalRequest, ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	return s.resp, nil
}

type stubEmbeddingClient struct {
	encodeVec   []float32
	batchCalled bool
}

func (s *stubEmbeddingClient) Encode(context.Context, *embeddingpb.EmbedRequest, ...grpc.CallOption) (*embeddingpb.EmbedResponse, error) {
	return &embeddingpb.EmbedResponse{Vector: s.encodeVec}, nil
}

func (s *stubEmbeddingClient) BatchEncode(context.Context, *embeddingpb.BatchEmbedRequest, ...grpc.CallOption) (*embeddingpb.BatchEmbedResponse, error) {
	s.batchCalled = true
	resp := &embeddingpb.BatchEmbedResponse{Outputs: make([]*embeddingpb.EmbedResponse, 1)}
	resp.Outputs[0] = &embeddingpb.EmbedResponse{Vector: s.encodeVec}
	return resp, nil
}
