package warpstore

import (
	"context"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/query"
)

// refinementStrategy encapsulates a concrete refinement implementation.
type refinementStrategy interface {
	Name() string
	Refine(ctx context.Context, req refinementRequest) ([]int, error)
}

type refinementRequest struct {
	Query        []float32
	CandidateIDs []int
	K            int
	Profile      energy.Profile
}

type refinementStrategies struct {
	ycbcr      refinementStrategy
	hybrid     refinementStrategy
	pqOnly     refinementStrategy
	threeStage refinementStrategy
	exact      refinementStrategy
}

func newRefinementStrategies(store *Store) *refinementStrategies {
	return &refinementStrategies{
		ycbcr:      &ycbcrStrategy{store: store},
		hybrid:     &hybridStrategy{store: store},
		pqOnly:     &pqOnlyStrategy{store: store},
		threeStage: &threeStageStrategy{store: store},
		exact:      &exactStrategy{store: store},
	}
}

func (r *refinementStrategies) selectStrategy(store *Store, profile energy.Profile, candidateCount, k int) refinementStrategy {
	hasPQ := store.pqRefiner != nil && len(store.pqCodes) > 0
	hasAVQ := store.HasAVQ()
	hasExact := store.HasRawVectors()
	mode := ""
	if store.cfg != nil {
		mode = store.cfg.RefinerMode
	}

	exactCfg := query.ExactStrategyConfig{}
	if store != nil {
		exactCfg = store.exactStrategyConfig()
	}
	strategy := query.SelectStrategy(candidateCount, k, profile, hasPQ, hasAVQ, hasExact, mode, exactCfg)
	switch strategy {
	case query.StrategyThreeStage:
		return r.threeStage
	case query.StrategyHybrid:
		return r.hybrid
	case query.StrategyPQOnly:
		return r.pqOnly
	case query.StrategyExact:
		return r.exact
	default:
		return r.ycbcr
	}
}

// ycbcrStrategy executes the single-stage YCbCr refinement path.
type ycbcrStrategy struct {
	store *Store
}

func (s *ycbcrStrategy) Name() string { return "ycbcr" }

func (s *ycbcrStrategy) Refine(_ context.Context, req refinementRequest) ([]int, error) {
	return s.store.refineWithYCbCr(req.Query, req.CandidateIDs, req.K)
}

// pqOnlyStrategy relies exclusively on PQ distance tables (eco profile).
type pqOnlyStrategy struct {
	store *Store
}

func (s *pqOnlyStrategy) Name() string { return "pq_only" }

func (s *pqOnlyStrategy) Refine(_ context.Context, req refinementRequest) ([]int, error) {
	if res, err := s.store.refineWithPQ(req.Query, req.CandidateIDs, req.K); err == nil && len(res) > 0 {
		return res, nil
	}
	// Fallback to baseline refinement on error or empty result
	return s.store.refineWithYCbCr(req.Query, req.CandidateIDs, req.K)
}

// hybridStrategy performs the PQ → YCbCr two-stage refinement.
type hybridStrategy struct {
	store *Store
}

func (s *hybridStrategy) Name() string { return "hybrid" }

func (s *hybridStrategy) Refine(_ context.Context, req refinementRequest) ([]int, error) {
	return s.store.refineWithHybrid(req.Query, req.CandidateIDs, req.K, req.Profile)
}

// threeStageStrategy executes the PQ → AVQ → YCbCr pipeline.
type threeStageStrategy struct {
	store *Store
}

func (s *threeStageStrategy) Name() string { return "three_stage" }

func (s *threeStageStrategy) Refine(_ context.Context, req refinementRequest) ([]int, error) {
	return s.store.refineWithThreeStage(req.Query, req.CandidateIDs, req.K, req.Profile)
}

// exactStrategy executes full-vector reranking using persisted raw embeddings.
type exactStrategy struct {
	store *Store
}

func (s *exactStrategy) Name() string { return "exact" }

func (s *exactStrategy) Refine(_ context.Context, req refinementRequest) ([]int, error) {
	return s.store.refineWithExact(req.Query, req.CandidateIDs, req.K)
}
