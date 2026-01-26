// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package lora

import (
	"fmt"
	"math"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/memvid"
)

// Adapter represents a LoRA adapter as a slice of float32 weights.
type Adapter []float32

// MixAdapters merges multiple adapters using the provided mixing weights.
// All adapters must have the same length as weights.
func MixAdapters(adapters []Adapter, weights []float32) Adapter {
	if len(adapters) == 0 {
		return nil
	}
	out := make(Adapter, len(adapters[0]))
	for i := range out {
		for j, ad := range adapters {
			if i < len(ad) && j < len(weights) {
				out[i] += weights[j] * ad[i]
			}
		}
	}
	return out
}

// Searcher defines the minimal interface SelectWeights needs from a Memvid store.
type Searcher interface {
	Search(query string, topK int) []string
}

// vectorToText converts an embedding to a string representation suitable for a search query.
func vectorToText(vec []float32) string {
	parts := make([]string, len(vec))
	for i, v := range vec {
		parts[i] = fmt.Sprintf("%.3f", v)
	}
	return strings.Join(parts, " ")
}

// embed converts text into a simple letter-frequency embedding.
func embed(text string) []float32 {
	vec := make([]float32, 26)
	for _, ch := range strings.ToLower(text) {
		if ch >= 'a' && ch <= 'z' {
			vec[int(ch-'a')]++
		}
	}
	return vec
}

// cosine returns the cosine similarity between two vectors.
func cosine(a, b []float32) float32 {
	var dot, na, nb float32
	for i := range a {
		if i >= len(b) {
			break
		}
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / float32(math.Sqrt(float64(na*nb)))
}

// normalize scales all values so they sum to one.
func normalize(weights []float32) []float32 {
	var sum float32
	for _, w := range weights {
		sum += w
	}
	if sum == 0 {
		return weights
	}
	out := make([]float32, len(weights))
	for i, w := range weights {
		out[i] = w / sum
	}
	return out
}

// SelectWeights retrieves related snippets from Memvid using the target embedding
// and computes normalized cosine similarities between the aggregated context and
// candidate adapter embeddings.
func SelectWeights(target []float32, store Searcher, candidateEmbeds [][]float32) []float32 {
	query := vectorToText(target)
	snippets := store.Search(query, 5)
	ctx := strings.Join(snippets, " ")
	base := embed(ctx)
	scores := make([]float32, len(candidateEmbeds))
	for i, emb := range candidateEmbeds {
		scores[i] = cosine(base, emb)
	}
	return normalize(scores)
}

var _ Searcher = (*memvid.Store)(nil)
