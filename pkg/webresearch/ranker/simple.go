// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranker

import (
	"math"
	"sort"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// SimpleRanker offers a lightweight lexical score based on term frequency.
type SimpleRanker struct{}

// RankBM25 implements webresearch.Ranker using a heuristic frequency score.
func (SimpleRanker) RankBM25(query string, docs []webresearch.Document) []webresearch.ScoredDocument {
	qTokens := Tokenize(query)
	if len(qTokens) == 0 {
		out := make([]webresearch.ScoredDocument, len(docs))
		for i, d := range docs {
			out[i] = webresearch.ScoredDocument{Doc: d, Score: 0, Rank: i + 1}
		}
		return out
	}
	queryFreq := make(map[string]int, len(qTokens))
	for _, tok := range qTokens {
		queryFreq[tok]++
	}
	docTermCounts := make([]map[string]int, len(docs))
	docLens := make([]int, len(docs))
	docFreq := make(map[string]int)
	avgLen := 0.0
	for i, doc := range docs {
		tokens := documentTokens(doc)
		docLens[i] = len(tokens)
		avgLen += float64(docLens[i])
		counts := make(map[string]int)
		seen := make(map[string]struct{})
		for _, tok := range tokens {
			counts[tok]++
			if _, ok := seen[tok]; !ok {
				docFreq[tok]++
				seen[tok] = struct{}{}
			}
		}
		docTermCounts[i] = counts
	}
	if len(docs) > 0 {
		avgLen /= float64(len(docs))
	}
	scored := make([]webresearch.ScoredDocument, len(docs))
	if len(docs) == 0 {
		return scored
	}
	N := float64(len(docs))
	k1 := 1.5
	b := 0.75
	for i, doc := range docs {
		counts := docTermCounts[i]
		length := float64(docLens[i])
		denomNorm := k1 * (1 - b)
		if avgLen > 0 {
			denomNorm += k1 * b * (length / avgLen)
		}
		score := 0.0
		for token, qf := range queryFreq {
			tf := float64(counts[token])
			if tf == 0 {
				continue
			}
			df := float64(docFreq[token])
			if df == 0 {
				continue
			}
			idf := math.Log((N-df+0.5)/(df+0.5) + 1)
			numerator := tf * (k1 + 1)
			denominator := tf + denomNorm
			if denominator == 0 {
				continue
			}
			score += float64(qf) * idf * (numerator / denominator)
		}
		scored[i] = webresearch.ScoredDocument{Doc: doc, Score: float32(score)}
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

func Tokenize(q string) []string {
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

func documentTokens(doc webresearch.Document) []string {
	text := doc.Content
	if strings.TrimSpace(text) == "" {
		text = doc.Excerpt
	}
	return Tokenize(text)
}

var _ webresearch.Ranker = SimpleRanker{}
