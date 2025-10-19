// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package orchestrator

import (
	"errors"
	"fmt"
	"math"
)

var (
	ErrEmbeddingMismatch   = errors.New("embedding dimensions mismatch")
	ErrEmptyEmbeddings     = errors.New("empty embeddings")
	ErrZeroNormVector      = errors.New("zero-norm vector")
	ErrNoDocuments         = errors.New("no documents provided")
	ErrScoreWeightMismatch = errors.New("scores and weights length mismatch")
)

// EmbeddingUtils provides utility functions for embedding operations
// Based on research: Cosine similarity is the standard metric for normalized embeddings
// in retrieval-augmented generation systems (2024-2025 consensus)

// CosineSimilarity computes the cosine similarity between two embedding vectors.
// Returns a value in [-1, 1], where 1 means identical direction, 0 means orthogonal,
// and -1 means opposite direction.
//
// Research basis:
// - "Complementing Lexical Retrieval with Semantic Residual Embedding" (ECIR 2021)
// - "Improving Out-of-Distribution Generalization of Neural Rerankers" (Feb 2023)
// - "LexSemBridge: Fine-Grained Dense Representation" (ECAI 2024)
//
// For normalized embeddings, cosine similarity equals dot product.
func CosineSimilarity(a, b []float32) (float64, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("%w: %d != %d", ErrEmbeddingMismatch, len(a), len(b))
	}
	if len(a) == 0 {
		return 0, ErrEmptyEmbeddings
	}

	var dotProduct, normA, normB float64
	for i := range a {
		dotProduct += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}

	normA = math.Sqrt(normA)
	normB = math.Sqrt(normB)

	if normA == 0 || normB == 0 {
		return 0, ErrZeroNormVector
	}

	return dotProduct / (normA * normB), nil
}

// DotProduct computes the dot product of two vectors.
// For normalized embeddings, this equals cosine similarity.
func DotProduct(a, b []float32) (float64, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("%w: %d != %d", ErrEmbeddingMismatch, len(a), len(b))
	}

	var sum float64
	for i := range a {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum, nil
}

// NormalizeVector normalizes a vector to unit length.
// After normalization, cosine similarity becomes equivalent to dot product.
func NormalizeVector(v []float32) []float32 {
	var norm float64
	for _, val := range v {
		norm += float64(val) * float64(val)
	}
	norm = math.Sqrt(norm)

	if norm == 0 {
		// Return original vector if zero-norm
		return v
	}

	normalized := make([]float32, len(v))
	for i, val := range v {
		normalized[i] = float32(float64(val) / norm)
	}
	return normalized
}

// EuclideanDistance computes the Euclidean (L2) distance between two vectors.
// Less commonly used than cosine similarity for embeddings, but useful for
// certain latent space operations.
func EuclideanDistance(a, b []float32) (float64, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("%w: %d != %d", ErrEmbeddingMismatch, len(a), len(b))
	}

	var sum float64
	for i := range a {
		diff := float64(a[i]) - float64(b[i])
		sum += diff * diff
	}
	return math.Sqrt(sum), nil
}

// ManhattanDistance computes the Manhattan (L1) distance between two vectors.
func ManhattanDistance(a, b []float32) (float64, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("%w: %d != %d", ErrEmbeddingMismatch, len(a), len(b))
	}

	var sum float64
	for i := range a {
		sum += math.Abs(float64(a[i]) - float64(b[i]))
	}
	return sum, nil
}

// BatchCosineSimilarity computes cosine similarity between one query vector
// and multiple document vectors efficiently.
// Returns a slice of similarity scores, one per document.
func BatchCosineSimilarity(query []float32, docs [][]float32) ([]float64, error) {
	if len(docs) == 0 {
		return nil, ErrNoDocuments
	}

	// Precompute query norm
	var queryNorm float64
	for _, val := range query {
		queryNorm += float64(val) * float64(val)
	}
	queryNorm = math.Sqrt(queryNorm)

	if queryNorm == 0 {
		return nil, fmt.Errorf("zero-norm query vector: %w", ErrZeroNormVector)
	}

	similarities := make([]float64, len(docs))
	for i, doc := range docs {
		if len(doc) != len(query) {
			return nil, fmt.Errorf("document %d: %w: %d != %d", i, ErrEmbeddingMismatch, len(doc), len(query))
		}

		var dotProduct, docNorm float64
		for j := range doc {
			dotProduct += float64(query[j]) * float64(doc[j])
			docNorm += float64(doc[j]) * float64(doc[j])
		}
		docNorm = math.Sqrt(docNorm)

		if docNorm == 0 {
			similarities[i] = 0
			continue
		}

		similarities[i] = dotProduct / (queryNorm * docNorm)
	}

	return similarities, nil
}

// WeightedSum combines multiple similarity scores with weights.
// Used for hybrid ranking: text similarity + latent similarity.
//
// Research basis: "Graph-based RAG Enhancement via Global Query Disambiguation
// and Dependency-Aware Reranking" (June 2025) suggests 0.6:0.4 ratio for
// text:latent when both are available.
func WeightedSum(scores []float64, weights []float64) (float64, error) {
	if len(scores) != len(weights) {
		return 0, fmt.Errorf("%w: %d != %d", ErrScoreWeightMismatch, len(scores), len(weights))
	}

	var sum float64
	for i := range scores {
		sum += scores[i] * weights[i]
	}
	return sum, nil
}
