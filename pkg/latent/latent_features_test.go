package latent

import (
	"context"
	"math/rand"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	embeddingpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/embedding"
	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

func TestPanelBuilderIntegratesQuestionContextsAndStoresPanel(t *testing.T) {
	t.Parallel()

	const (
		sessionID = "latent-test-session"
		panelSize = 8
		vectorDim = 64
	)

	store := NewPanelStore(4)

	fakeDocs := []*orchestratorpb.Document{
		{
			DocId:    "warp_1",
			Content:  "Rayleigh scattering causes the sky to appear blue.",
			Metadata: "score:0.92",
		},
		{
			DocId:    "warp_2",
			Content:  "Short wavelengths scatter more strongly in Earth's atmosphere.",
			Metadata: "score:0.88",
		},
	}

	builder := NewPanelBuilder(
		store,
		WithRetriever(&fakeRetrieverClient{docs: fakeDocs}),
		WithEmbedClient(&staticEmbedClient{dim: vectorDim}),
		WithContextLimit(4),
	)

	result, err := builder.Build(context.Background(), PanelBuildRequest{
		SessionID: sessionID,
		Question:  "Warum ist der Himmel blau?",
		TopK:      len(fakeDocs),
		PanelSize: panelSize,
		VectorDim: vectorDim,
	})
	require.NoError(t, err)
	require.True(t, result.AddedQuestion, "question embedding should be added to panel")
	require.Equal(t, len(fakeDocs), result.AddedChunks, "retrieved chunks should be embedded")
	require.GreaterOrEqual(t, len(result.Panel.Vectors), result.AddedChunks+1, "panel should contain chunks and question")

	panel, err := store.Get(sessionID)
	require.NoError(t, err)
	require.Equal(t, vectorDim, panel.VectorDim)

	sources := make([]string, 0, len(panel.Metadata))
	for _, meta := range panel.Metadata {
		sources = append(sources, meta.Source)
		require.NotZero(t, meta.Timestamp.UnixNano(), "metadata timestamp should be set")
	}
	sort.Strings(sources)

	require.Contains(t, sources, "question")
	require.Contains(t, sources, "warp_chunk")
	require.LessOrEqual(t, len(panel.Vectors), panel.Capacity)
}

func TestComputeIntensiveReasoningProducesTraceAndConfidence(t *testing.T) {
	t.Parallel()

	rand.Seed(42)

	trace, confidence := ComputeIntensiveReasoning(
		"Analysiere Photosynthese und Zellatmung",
		[]string{
			"Photosynthese wandelt Lichtenergie in chemische Energie um.",
			"Zellatmung setzt die gespeicherte Energie in Form von ATP frei.",
		},
		96, // reduced dimension for faster test execution
		6,  // number of heads
		3,  // transformer-like layers
	)

	require.Equal(t, 96, len(trace), "trace must match configured hidden dimension")
	require.Greater(t, confidence, float32(0), "confidence must be non-zero")
	require.LessOrEqual(t, confidence, float32(1), "confidence must be clamped to [0,1]")

	var norm float64
	for _, v := range trace {
		norm += float64(v * v)
	}
	require.Greater(t, norm, 0.01, "trace should carry signal (non-zero L2 norm)")
	require.Less(t, norm, 500.0, "trace norm should stay bounded")
}

type fakeRetrieverClient struct {
	orchestratorpb.RetrieverClient
	docs []*orchestratorpb.Document
}

func (f *fakeRetrieverClient) Retrieve(ctx context.Context, _ *orchestratorpb.RetrievalRequest, _ ...grpc.CallOption) (*orchestratorpb.RetrievalResponse, error) {
	return &orchestratorpb.RetrievalResponse{
		Results: f.docs,
		Energy: &orchestratorpb.EnergyHint{
			Mode:         "warp",
			Joules:       1.2,
			FallbackUsed: false,
		},
	}, nil
}

type staticEmbedClient struct {
	embeddingpb.EmbeddingClient
	dim int
}

func (s *staticEmbedClient) Encode(ctx context.Context, in *embeddingpb.EmbedRequest, _ ...grpc.CallOption) (*embeddingpb.EmbedResponse, error) {
	return &embeddingpb.EmbedResponse{
		Vector: SimpleTextEmbedding(in.GetText(), s.dim),
	}, nil
}

func (s *staticEmbedClient) BatchEncode(ctx context.Context, in *embeddingpb.BatchEmbedRequest, _ ...grpc.CallOption) (*embeddingpb.BatchEmbedResponse, error) {
	outputs := make([]*embeddingpb.EmbedResponse, len(in.GetTexts()))
	for i, text := range in.GetTexts() {
		outputs[i] = &embeddingpb.EmbedResponse{
			Vector: SimpleTextEmbedding(text, s.dim),
		}
	}
	return &embeddingpb.BatchEmbedResponse{Outputs: outputs}, nil
}
