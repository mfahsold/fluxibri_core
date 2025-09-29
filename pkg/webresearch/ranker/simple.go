// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranker

import (
    "sort"
    "strings"

    "github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// SimpleRanker offers a lightweight lexical score based on term frequency.
type SimpleRanker struct{}

// RankBM25 implements webresearch.Ranker using a heuristic frequency score.
func (SimpleRanker) RankBM25(query string, docs []webresearch.Document) []webresearch.ScoredDocument {
    tokens := tokenize(query)
    if len(tokens) == 0 {
        out := make([]webresearch.ScoredDocument, len(docs))
        for i, d := range docs {
            out[i] = webresearch.ScoredDocument{Doc: d, Score: 0, Rank: i + 1}
        }
        return out
    }
    scored := make([]webresearch.ScoredDocument, len(docs))
    for i, doc := range docs {
        score := float32(0)
        text := strings.ToLower(doc.Content)
        if text == "" {
            text = strings.ToLower(doc.Excerpt)
        }
        for _, token := range tokens {
            score += float32(strings.Count(text, token))
        }
        scored[i] = webresearch.ScoredDocument{Doc: doc, Score: score}
    }
    sort.SliceStable(scored, func(i, j int) bool {
        if scored[i].Score == scored[j].Score {
            return scored[i].Doc.Title < scored[j].Doc.Title
        }
        return scored[i].Score > scored[j].Score
    })
    for i := range scored {
        scored[i].Rank = i + 1
    }
    return scored
}

func tokenize(q string) []string {
    fields := strings.Fields(strings.ToLower(q))
    tokens := make([]string, 0, len(fields))
    for _, f := range fields {
        f = strings.Trim(f, ".,;:/\\-_\"'()[]{}")
        if len(f) < 2 {
            continue
        }
        tokens = append(tokens, f)
    }
    return tokens
}

var _ webresearch.Ranker = SimpleRanker{}
