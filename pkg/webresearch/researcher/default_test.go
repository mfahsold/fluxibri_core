// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package researcher

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/ranker"
	"github.com/stretchr/testify/require"
)

type searchStub struct {
	results []webresearch.SearchResult
	err     error
}

func (s searchStub) Search(context.Context, string, webresearch.SearchOpts) ([]webresearch.SearchResult, error) {
	return s.results, s.err
}

func (searchStub) Name() string { return "stub" }

type fetchStub struct{ body []byte }

func (f fetchStub) Fetch(context.Context, string) ([]byte, string, webresearch.HTTPMeta, error) {
	return f.body, "https://example.com/article", webresearch.HTTPMeta{StatusCode: 200}, nil
}

type extractStub struct{ doc webresearch.Document }

func (e extractStub) Extract(context.Context, []byte, string) (webresearch.Document, error) {
	return e.doc, nil
}

type archiveStub struct {
	packs []webresearch.ContextPack
}

func (a *archiveStub) Store(ctx context.Context, query string, pack webresearch.ContextPack) error {
	a.packs = append(a.packs, pack)
	return nil
}

func (a *archiveStub) Search(ctx context.Context, query string, limit int) ([]webresearch.Document, error) {
	return nil, nil
}

func TestDefaultResearcherStoresPack(t *testing.T) {
	published := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	arch := &archiveStub{}
	r := &DefaultResearcher{
		Providers:           []webresearch.SearchProvider{searchStub{results: []webresearch.SearchResult{{URL: "https://example.com/article", Title: "Example"}}}},
		Fetcher:             fetchStub{body: []byte("<html>")},
		Extractor:           extractStub{doc: webresearch.Document{Title: "Example", Content: "Fluxibri launches web research module", PublishedAt: &published}},
		Ranker:              rankerSimple{},
		Reranker:            ranker.BM25Reranker{Ranker: rankerSimple{}},
		Archive:             arch,
		MaxFetchPerProvider: 5,
		MaxSnippets:         3,
	}
	pack, err := r.Research(context.Background(), webresearch.QueryRequest{Query: "fluxibri web research", TopK: 2, Tier: "balanced"})
	require.NoError(t, err)
	require.Len(t, pack.Snippets, 1)
	require.Equal(t, "Example", pack.Citations[0].Title)
	require.Equal(t, "balanced", pack.Notes["tier"])
	require.Len(t, arch.packs, 1)
}

type rankerSimple struct{}

func (rankerSimple) RankBM25(_ string, docs []webresearch.Document) []webresearch.ScoredDocument {
	out := make([]webresearch.ScoredDocument, len(docs))
	for i, d := range docs {
		out[i] = webresearch.ScoredDocument{Doc: d, Score: float32(len(d.Title)), Rank: i + 1}
	}
	return out
}

func TestProviderHealthCooldown(t *testing.T) {
	r := &DefaultResearcher{
		Providers: []webresearch.SearchProvider{searchStub{}},
	}
	r.providerState = make(map[string]*providerState)
	for i := 0; i < providerFailureThreshold; i++ {
		r.recordFailure("stub", errors.New("boom"))
	}
	statuses := r.ProviderHealth()
	require.Len(t, statuses, 1)
	require.Equal(t, "stub", statuses[0].Name)
	require.False(t, statuses[0].Available)
}
