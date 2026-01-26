package latent

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	embeddingpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/embedding"
	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

const (
	defaultPanelCapacity = 64
	defaultVectorDim     = 256
	retrieverTimeout     = 5 * time.Second
	embedTimeout         = 2 * time.Second
	maxTokensPerLeaf     = 8
)

// PanelBuildRequest bundles the inputs needed to populate a latent panel.
type PanelBuildRequest struct {
	SessionID      string
	Question       string
	QuestionVector []float32
	TopK           int
	PanelSize      int
	VectorDim      int
}

// PanelBuildResult captures high level statistics for Build operations.
type PanelBuildResult struct {
	AddedChunks     int
	AddedContext    int
	AddedQuestion   bool
	Skipped         int
	Panel           *LatentPanel
	RetrievedChunks int
}

// PanelBuilder coordinates Warp retrieval, embeddings, and panel writes.
type PanelBuilder struct {
	panels       *PanelStore
	retriever    orchestratorpb.RetrieverClient
	embed        embeddingpb.EmbeddingClient
	warp         *warpstore.Store
	contextLimit int
}

// PanelBuilderOption customises PanelBuilder construction.
type PanelBuilderOption func(*PanelBuilder)

// WithRetriever wires a retriever client into the builder.
func WithRetriever(client orchestratorpb.RetrieverClient) PanelBuilderOption {
	return func(pb *PanelBuilder) { pb.retriever = client }
}

// WithEmbedClient wires an embedding client into the builder.
func WithEmbedClient(client embeddingpb.EmbeddingClient) PanelBuilderOption {
	return func(pb *PanelBuilder) { pb.embed = client }
}

// WithWarpStore wires a loaded Warp store into the builder.
func WithWarpStore(store *warpstore.Store) PanelBuilderOption {
	return func(pb *PanelBuilder) { pb.warp = store }
}

// WithContextLimit overrides the number of context nodes to add.
func WithContextLimit(limit int) PanelBuilderOption {
	return func(pb *PanelBuilder) {
		if limit > 0 {
			pb.contextLimit = limit
		}
	}
}

// NewPanelBuilder constructs a builder with optional integrations.
func NewPanelBuilder(store *PanelStore, opts ...PanelBuilderOption) *PanelBuilder {
	pb := &PanelBuilder{panels: store}
	for _, opt := range opts {
		if opt != nil {
			opt(pb)
		}
	}
	return pb
}

// Build populates the session panel with Warp retrieval results + context nodes.
func (pb *PanelBuilder) Build(ctx context.Context, req PanelBuildRequest) (PanelBuildResult, error) {
	var result PanelBuildResult
	if pb == nil {
		return result, fmt.Errorf("panel builder not initialised")
	}
	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		return result, fmt.Errorf("missing session id")
	}

	panelSize := req.PanelSize
	if panelSize <= 0 {
		panelSize = defaultPanelCapacity
	}
	vectorDim := req.VectorDim
	if vectorDim <= 0 {
		vectorDim = defaultVectorDim
	}
	if len(req.QuestionVector) > 0 {
		vectorDim = len(req.QuestionVector)
	}

	panel := pb.panels.GetOrCreate(sessionID, panelSize, vectorDim)
	if panel == nil {
		return result, fmt.Errorf("create panel failed")
	}
	if panel.VectorDim != vectorDim {
		vectorDim = panel.VectorDim
	}
	seen := make(map[string]struct{}, len(panel.Metadata))
	for _, meta := range panel.Metadata {
		if meta.ChunkID != "" {
			seen[meta.ChunkID] = struct{}{}
		}
	}

	questionVec, questionAdded := pb.addQuestionEmbedding(ctx, panel, vectorDim, req, seen)
	result.AddedQuestion = questionAdded

	chunksAdded, skipped, retrieved := pb.addWarpChunks(ctx, panel, vectorDim, req, seen, questionVec)
	result.AddedChunks = chunksAdded
	result.Skipped = skipped
	result.RetrievedChunks = retrieved

	contextAdded := pb.addContextNodes(panel, vectorDim, questionVec, seen)
	result.AddedContext = contextAdded

	if len(panel.Vectors) > panel.Capacity {
		panel.Prune(panel.Capacity)
	}
	result.Panel = panel
	return result, nil
}

func (pb *PanelBuilder) addQuestionEmbedding(ctx context.Context, panel *LatentPanel, vectorDim int, req PanelBuildRequest, seen map[string]struct{}) ([]float32, bool) {
	var vector []float32
	if len(req.QuestionVector) >= 1 {
		vector = alignVector(req.QuestionVector, vectorDim)
	}
	if vector == nil {
		question := strings.TrimSpace(req.Question)
		if pb.embed == nil || question == "" {
			return nil, false
		}
		embedCtx, cancel := context.WithTimeout(ctx, embedTimeout)
		defer cancel()
		resp, err := pb.embed.Encode(embedCtx, &embeddingpb.EmbedRequest{Text: question})
		if err != nil {
			logging.Logger.Sugar().Warnf("question embedding failed: %v", err)
			return nil, false
		}
		vector = alignVector(resp.GetVector(), vectorDim)
	}

	if vector == nil {
		return nil, false
	}
	meta := PanelMeta{Source: "question", Score: 1.0, Turn: 0, ChunkID: "question"}
	if err := addVectorWithPrune(panel, vector, meta); err != nil {
		logging.Logger.Sugar().Warnf("add question vector: %v", err)
		return vector, false
	}
	seen[meta.ChunkID] = struct{}{}
	return vector, true
}

func (pb *PanelBuilder) addWarpChunks(ctx context.Context, panel *LatentPanel, vectorDim int, req PanelBuildRequest, seen map[string]struct{}, questionVec []float32) (added int, skipped int, retrieved int) {
	if req.TopK <= 0 {
		return 0, 0, 0
	}
	if add, skip, retr, handled := pb.tryAddWarpChunksFromStore(panel, vectorDim, req.TopK, questionVec, seen); handled {
		return add, skip, retr
	}
	if pb.retriever == nil {
		return 0, req.TopK, 0
	}
	retrCtx, cancel := context.WithTimeout(ctx, retrieverTimeout)
	defer cancel()
	resp, err := pb.retriever.Retrieve(retrCtx, &orchestratorpb.RetrievalRequest{
		QueryText: req.Question,
		TopK:      int32(req.TopK),
	})
	if err != nil {
		logging.Logger.Sugar().Warnf("warp retrieval failed: %v", err)
		return 0, req.TopK, 0
	}
	fallback := FallbackSummaryFromEnergy(resp.GetEnergy())
	results := resp.GetResults()
	retrieved = len(results)
	for _, doc := range results {
		if doc == nil {
			continue
		}
		docID := strings.TrimSpace(doc.GetDocId())
		if docID == "" {
			skipped++
			continue
		}
		if _, ok := seen[docID]; ok {
			continue
		}
		vec := pb.fetchWarpVector(docID, vectorDim)
		if vec == nil && pb.embed != nil {
			vec = pb.embedDocument(ctx, doc.GetContent(), vectorDim)
		}
		if vec == nil {
			skipped++
			continue
		}
		meta := PanelMeta{Source: "warp_chunk", Score: 0.8, Turn: 0, ChunkID: docID, FallbackUsed: fallback.Used, FallbackDetail: fallback.Detail}
		if err := addVectorWithPrune(panel, vec, meta); err != nil {
			logging.Logger.Sugar().Warnf("add chunk %s: %v", docID, err)
			skipped++
			continue
		}
		seen[docID] = struct{}{}
		added++
	}
	return added, skipped, retrieved
}

func (pb *PanelBuilder) tryAddWarpChunksFromStore(panel *LatentPanel, vectorDim int, topK int, questionVec []float32, seen map[string]struct{}) (added int, skipped int, retrieved int, handled bool) {
	if pb == nil || pb.warp == nil || topK <= 0 {
		return 0, 0, 0, false
	}
	if len(questionVec) != vectorDim {
		return 0, 0, 0, false
	}
	if !pb.warp.IsLoaded() {
		return 0, 0, 0, false
	}
	ids, err := pb.warp.Query(questionVec, topK)
	if err != nil {
		logging.Logger.Sugar().Debugf("warp query for panel build failed: %v", err)
		return 0, 0, 0, false
	}
	if len(ids) == 0 {
		return 0, 0, 0, false
	}
	retrieved = len(ids)
	bounds, err := pb.warp.DistanceBounds(questionVec, ids)
	if err != nil {
		logging.Logger.Sugar().Debugf("warp distance bounds failed: %v", err)
	}
	boundMap := make(map[int]warpstore.CandidateBound, len(bounds))
	for _, b := range bounds {
		boundMap[b.LeafID] = b
	}
	for idx, id := range ids {
		docID := fmt.Sprintf("warp_%d", id)
		if _, ok := seen[docID]; ok {
			continue
		}
		vec := pb.fetchWarpVector(docID, vectorDim)
		if vec == nil {
			skipped++
			continue
		}
		score := scoreForCandidate(boundMap, id, idx)
		meta := PanelMeta{Source: "warp_chunk", Score: score, Turn: 0, ChunkID: docID}
		if err := addVectorWithPrune(panel, vec, meta); err != nil {
			logging.Logger.Sugar().Warnf("add chunk %s: %v", docID, err)
			skipped++
			continue
		}
		seen[docID] = struct{}{}
		added++
	}
	return added, skipped, retrieved, true
}

func scoreForCandidate(bounds map[int]warpstore.CandidateBound, id int, rank int) float32 {
	if bounds != nil {
		if b, ok := bounds[id]; ok {
			upper := b.Upper
			if upper <= 0 {
				upper = b.Lower
			}
			if upper < 0 {
				upper = 0
			}
			score := float32(1.0 / (1.0 + float64(upper)))
			if score > 1 {
				score = 1
			}
			return score
		}
	}
	if rank < 0 {
		rank = 0
	}
	return float32(1.0 / float64(rank+1))
}

func alignVector(vector []float32, vectorDim int) []float32 {
	if vectorDim <= 0 {
		return nil
	}
	if len(vector) == 0 {
		return nil
	}
	if len(vector) == vectorDim {
		return vector
	}
	aligned := make([]float32, vectorDim)
	if len(vector) > vectorDim {
		copy(aligned, vector[:vectorDim])
	} else {
		copy(aligned, vector)
	}
	return aligned
}

func (pb *PanelBuilder) embedDocument(ctx context.Context, content string, vectorDim int) []float32 {
	if strings.TrimSpace(content) == "" {
		return nil
	}
	if pb.embed == nil {
		return nil
	}
	embedCtx, cancel := context.WithTimeout(ctx, embedTimeout)
	defer cancel()
	resp, err := pb.embed.BatchEncode(embedCtx, &embeddingpb.BatchEmbedRequest{Texts: []string{content}})
	if err != nil {
		logging.Logger.Sugar().Warnf("chunk embedding failed: %v", err)
		return nil
	}
	outs := resp.GetOutputs()
	if len(outs) == 0 {
		return nil
	}
	vec := outs[0].GetVector()
	if len(vec) != vectorDim {
		logging.Logger.Sugar().Warnf("chunk embedding dim mismatch: got %d want %d", len(vec), vectorDim)
		return nil
	}
	return vec
}

func (pb *PanelBuilder) fetchWarpVector(docID string, vectorDim int) []float32 {
	if pb.warp == nil || !strings.HasPrefix(docID, "warp_") {
		return nil
	}
	id, err := parseWarpDocID(docID)
	if err != nil {
		logging.Logger.Sugar().Debugf("parse warp doc id %s: %v", docID, err)
		return nil
	}
	vec, err := pb.warp.GetVector(id)
	if err != nil {
		logging.Logger.Sugar().Debugf("warp get vector %s: %v", docID, err)
		return nil
	}
	if len(vec) != vectorDim {
		logging.Logger.Sugar().Debugf("warp vector dim mismatch: got %d want %d (doc=%s); aligning", len(vec), vectorDim, docID)
		vec = alignVector(vec, vectorDim)
	}
	return vec
}

func (pb *PanelBuilder) addContextNodes(panel *LatentPanel, vectorDim int, questionVec []float32, seen map[string]struct{}) int {
	if pb.warp == nil || len(questionVec) == 0 {
		return 0
	}
	limit := pb.contextLimit
	if limit <= 0 {
		base := math.Max(1.0, float64(panel.Capacity)/4.0)
		limit = int(math.Ceil(math.Sqrt(base)))
		if limit < 1 {
			limit = 1
		}
		if limit > 8 {
			limit = 8
		}
	}
	if _, err := pb.warp.RetrieveTokens(questionVec, limit); err != nil {
		logging.Logger.Sugar().Debugf("retrieve context tokens: %v", err)
		return 0
	}
	cands := pb.warp.LastCandidates()
	if len(cands) == 0 {
		return 0
	}
	added := 0
	usedLeaves := 0
	for _, cand := range cands {
		if usedLeaves >= limit {
			break
		}
		if len(cand.Tokens) == 0 {
			continue
		}
		chunkID := fmt.Sprintf("warp_leaf_%d", cand.LeafID)
		if _, ok := seen[chunkID]; ok {
			continue
		}
		avg := pb.averageLeafVector(cand.Tokens, vectorDim)
		if avg == nil {
			continue
		}
		score := float32(math.Exp(-float64(cand.Distance)))
		meta := PanelMeta{
			Source:  "warp_context_leaf",
			Score:   score,
			Turn:    0,
			ChunkID: chunkID,
			Path:    cand.Path,
		}
		if err := addVectorWithPrune(panel, avg, meta); err != nil {
			logging.Logger.Sugar().Debugf("add context leaf %d: %v", cand.LeafID, err)
			continue
		}
		seen[chunkID] = struct{}{}
		added++
		usedLeaves++
	}
	return added
}

func (pb *PanelBuilder) averageLeafVector(tokens []int, vectorDim int) []float32 {
	if pb.warp == nil || len(tokens) == 0 {
		return nil
	}
	limit := maxTokensPerLeaf
	if limit > len(tokens) {
		limit = len(tokens)
	}
	sum := make([]float32, vectorDim)
	var count int
	for i := 0; i < limit; i++ {
		vec, err := pb.warp.GetVector(tokens[i])
		if err != nil || len(vec) != vectorDim {
			continue
		}
		for j := 0; j < vectorDim; j++ {
			sum[j] += vec[j]
		}
		count++
	}
	if count == 0 {
		return nil
	}
	inv := float32(1.0 / float64(count))
	for j := range sum {
		sum[j] *= inv
	}
	return sum
}

func addVectorWithPrune(panel *LatentPanel, vector []float32, meta PanelMeta) error {
	if panel == nil {
		return errors.New("nil panel")
	}
	if err := panel.Add(vector, meta); err != nil {
		if !errors.Is(err, ErrPanelFull) {
			return err
		}
		if panel.Capacity > 0 {
			panel.Prune(panel.Capacity - 1)
		}
		if err := panel.Add(vector, meta); err != nil {
			return err
		}
	}
	return nil
}

func parseWarpDocID(docID string) (int, error) {
	trimmed := strings.TrimSpace(docID)
	if !strings.HasPrefix(trimmed, "warp_") {
		return 0, fmt.Errorf("not warp id")
	}
	value := strings.TrimPrefix(trimmed, "warp_")
	id, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid warp id %s: %w", docID, err)
	}
	if id < 0 {
		return 0, fmt.Errorf("invalid warp id %s: negative", docID)
	}
	return id, nil
}
