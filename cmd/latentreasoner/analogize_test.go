//go:build latentpb

package main

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/latent"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latentpanel"
)

func TestAnalogizeProducesExpectedVector(t *testing.T) {
	store := latent.NewPanelStore(4)
	panel := store.GetOrCreate("sess-analog", 4, 3)
	if err := panel.Add([]float32{0, 1, 1}, latent.PanelMeta{Source: "warp_chunk", Score: 0.9}); err != nil {
		t.Fatalf("add vector: %v", err)
	}
	if err := panel.Add([]float32{1, 0, 0}, latent.PanelMeta{Source: "warp_chunk", Score: 0.8}); err != nil {
		t.Fatalf("add vector: %v", err)
	}

	lr := &latentReasoner{panelStore: store}

	req := &pb.AnalogizeRequest{
		SessionId: "sess-analog",
		BaseA:     &pb.Vector{Values: []float32{1, 0, 0}},
		BaseB:     &pb.Vector{Values: []float32{0, 1, 0}},
		QueryC:    &pb.Vector{Values: []float32{1, 0, 1}},
		Metric:    pb.DistanceMetric_DISTANCE_METRIC_COSINE,
		K:         1,
	}

	reply, err := lr.Analogize(context.Background(), req)
	if err != nil {
		t.Fatalf("Analogize returned error: %v", err)
	}
	if reply.GetResult() == nil {
		t.Fatalf("expected result vector")
	}
	got := reply.GetResult().GetValues()
	want := []float32{0, 1, 1}
	if len(got) != len(want) {
		t.Fatalf("unexpected dimensionality: got %d want %d", len(got), len(want))
	}
	for i := range want {
		if diff := got[i] - want[i]; diff > 1e-5 || diff < -1e-5 {
			t.Fatalf("component %d mismatch: got %f want %f", i, got[i], want[i])
		}
	}
	if len(reply.GetNeighbors()) != 1 {
		t.Fatalf("expected 1 neighbor, got %d", len(reply.GetNeighbors()))
	}
	if reply.GetNeighbors()[0].GetIndex() != 0 {
		t.Fatalf("expected nearest vector index 0, got %d", reply.GetNeighbors()[0].GetIndex())
	}
}
