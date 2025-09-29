// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranker

import (
	"context"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// BM25Reranker applies a lexical BM25 score as a secondary reranking stage.
// It reuses the configured Ranker (default SimpleRanker) and truncates the
// output to topN when requested.
type BM25Reranker struct {
	Ranker webresearch.Ranker
}

// Rerank implements webresearch.Reranker using lexical BM25 scoring.
func (r BM25Reranker) Rerank(_ context.Context, query string, docs []webresearch.Document, topN int) ([]webresearch.ScoredDocument, error) {
	ranker := r.Ranker
	if ranker == nil {
		ranker = SimpleRanker{}
	}
	scored := ranker.RankBM25(query, docs)
	if topN > 0 && len(scored) > topN {
		scored = scored[:topN]
	}
	return scored, nil
}

var _ webresearch.Reranker = BM25Reranker{}
