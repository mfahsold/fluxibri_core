// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package researcher

import (
	"context"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/stretchr/testify/require"
)

type searchStub struct {
	results []webresearch.SearchResult
	err     error
}

func (s searchStub) Search(context.Context, string, webresearch.SearchOpts) ([]webresearch.SearchResult, error) {
	return s.results, s.err
}

type fetchStub struct{ body []byte }

func (f fetchStub) Fetch(context.Context, string) ([]byte, string, webresearch.HTTPMeta, error) {
	return f.body, "https://example.com/article", webresearch.HTTPMeta{StatusCode: 200}, nil
}

type extractStub struct {
	doc webresearch.Document
}

func (e extractStub) Extract(context.Context, []byte, string) (webresearch.Document, error) {
	return e.doc, nil
}

type ingestStub struct {
	items []webresearch.IngestItem
}

func (i *ingestStub) Ingest(ctx context.Context, item webresearch.IngestItem) error {
	i.items = append(i.items, item)
	return nil
}

func TestDefaultResearcher(t *testing.T) {
	published := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	ing := &ingestStub{}
	r := &DefaultResearcher{
		Providers:           []webresearch.SearchProvider{searchStub{results: []webresearch.SearchResult{{URL: "https://example.com/article", Title: "Example"}}}},
		Fetcher:             fetchStub{body: []byte("<html>")},
		Extractor:           extractStub{doc: webresearch.Document{URL: "https://example.com/article", Title: "Example", Content: "Fluxibri launches web research", PublishedAt: &published}},
		Ranker:              simpleRankerStub{},
		MaxFetchPerProvider: 5,
		MaxSnippets:         3,
		Ingestor:            ing,
	}
	pack, err := r.Research(context.Background(), "fluxibri web research", 2)
	require.NoError(t, err)
	require.Len(t, pack.Snippets, 1)
	require.Equal(t, "Example", pack.Citations[0].Title)
	require.Equal(t, "live", pack.Notes["mode"])
	require.Len(t, ing.items, 1)
}

type simpleRankerStub struct{}

func (simpleRankerStub) RankBM25(_ string, docs []webresearch.Document) []webresearch.ScoredDocument {
	out := make([]webresearch.ScoredDocument, len(docs))
	for i, d := range docs {
		out[i] = webresearch.ScoredDocument{Doc: d, Score: float32(len(d.Title)), Rank: i + 1}
	}
	return out
}
