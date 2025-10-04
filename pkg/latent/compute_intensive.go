// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package latent

import (
	"math"
	"math/rand"
	"runtime"
	"sync"
)

// ComputeIntensiveReasoning performs CPU-intensive matrix operations to simulate
// real neural network inference. This generates actual CPU load for benchmarking
// parallel orchestration and demonstrates realistic compute patterns.
//
// Architecture simulated:
// 1. Query embedding generation (sentence transformer style)
// 2. Multi-head attention mechanism (Q, K, V matrices)
// 3. Feed-forward layers with activation functions
// 4. Layer normalization and residual connections
// 5. Output projection and confidence scoring
func ComputeIntensiveReasoning(query string, contextDocs []string, hiddenDim int, numHeads int, numLayers int) (embedding []float32, confidence float32) {
	if hiddenDim <= 0 {
		hiddenDim = 768 // Default transformer hidden size
	}
	if numHeads <= 0 {
		numHeads = 12 // Default number of attention heads
	}
	if numLayers <= 0 {
		numLayers = 6 // Default transformer layers
	}

	// Step 1: Generate query embedding (simulate sentence-transformers)
	queryEmbed := generateDenseEmbedding(query, hiddenDim)

	// Step 2: Generate context embeddings
	contextEmbeds := make([][]float32, len(contextDocs))
	for i, doc := range contextDocs {
		contextEmbeds[i] = generateDenseEmbedding(doc, hiddenDim)
	}

	// Step 3: Multi-layer transformer processing
	hidden := queryEmbed
	for layer := 0; layer < numLayers; layer++ {
		// Multi-head self-attention
		attended := multiHeadAttention(hidden, contextEmbeds, numHeads, hiddenDim)

		// Residual connection + layer norm
		hidden = layerNorm(addVectors(hidden, attended))

		// Feed-forward network (2 dense layers with GeLU activation)
		ff := feedForward(hidden, hiddenDim*4, hiddenDim)

		// Residual connection + layer norm
		hidden = layerNorm(addVectors(hidden, ff))
	}

	// Step 4: Output projection and confidence scoring
	confidence = computeConfidence(hidden, queryEmbed, contextEmbeds)

	return hidden, confidence
}

// generateDenseEmbedding simulates sentence-transformers embedding generation
// Uses character-level features + positional encoding + random projection
func generateDenseEmbedding(text string, dim int) []float32 {
	embed := make([]float32, dim)

	// Character-level features (simulate tokenization + embedding lookup)
	for i, char := range text {
		hash := int(char) * (i + 1)
		for d := 0; d < dim; d++ {
			embed[d] += float32(math.Sin(float64(hash+d)*0.01)) * 0.1
		}
	}

	// Add positional encoding
	for i := 0; i < dim; i++ {
		if i%2 == 0 {
			embed[i] += float32(math.Sin(float64(len(text)) / math.Pow(10000, float64(i)/float64(dim))))
		} else {
			embed[i] += float32(math.Cos(float64(len(text)) / math.Pow(10000, float64(i-1)/float64(dim))))
		}
	}

	// L2 normalization (expensive sqrt + division operations)
	norm := float32(0)
	for _, v := range embed {
		norm += v * v
	}
	norm = float32(math.Sqrt(float64(norm)))
	if norm > 0 {
		for i := range embed {
			embed[i] /= norm
		}
	}

	return embed
}

// multiHeadAttention performs multi-head scaled dot-product attention
// This is CPU-intensive: matrix multiplications, softmax, weighted sums
func multiHeadAttention(query []float32, keys [][]float32, numHeads int, dim int) []float32 {
	headDim := dim / numHeads
	output := make([]float32, dim)

	// Process each attention head in parallel (simulate multi-head parallelism)
	var wg sync.WaitGroup
	headOutputs := make([][]float32, numHeads)

	for h := 0; h < numHeads; h++ {
		wg.Add(1)
		go func(head int) {
			defer wg.Done()

			headOutput := make([]float32, headDim)
			startIdx := head * headDim
			endIdx := startIdx + headDim

			// Extract head-specific query slice
			qHead := query[startIdx:endIdx]

			// Compute attention scores for each key
			scores := make([]float32, len(keys))
			for i, key := range keys {
				// Scaled dot-product: Q·K^T / sqrt(d_k)
				score := float32(0)
				for j := 0; j < headDim && startIdx+j < len(key); j++ {
					score += qHead[j] * key[startIdx+j]
				}
				scores[i] = score / float32(math.Sqrt(float64(headDim)))
			}

			// Softmax normalization (expensive exp operations)
			expSum := float32(0)
			for i := range scores {
				scores[i] = float32(math.Exp(float64(scores[i])))
				expSum += scores[i]
			}
			if expSum > 0 {
				for i := range scores {
					scores[i] /= expSum
				}
			}

			// Weighted sum of values (attention output)
			for i, key := range keys {
				weight := scores[i]
				for j := 0; j < headDim && startIdx+j < len(key); j++ {
					headOutput[j] += weight * key[startIdx+j]
				}
			}

			headOutputs[head] = headOutput
		}(h)
	}

	wg.Wait()

	// Concatenate head outputs
	for h, headOut := range headOutputs {
		copy(output[h*headDim:(h+1)*headDim], headOut)
	}

	return output
}

// feedForward simulates a 2-layer feed-forward network with GeLU activation
// Pattern: Linear(dim -> ffnDim) -> GeLU -> Linear(ffnDim -> dim)
func feedForward(input []float32, ffnDim int, dim int) []float32 {
	// First linear layer (expansion)
	hidden := make([]float32, ffnDim)
	for i := 0; i < ffnDim; i++ {
		// Simulate weight matrix multiplication
		for j := 0; j < len(input); j++ {
			weight := float32(rand.NormFloat64() * 0.02) // Simulate learned weights
			hidden[i] += input[j] * weight
		}
		// GeLU activation: x * Φ(x) where Φ is Gaussian CDF
		x := hidden[i]
		x64 := float64(x)
		hidden[i] = x * 0.5 * (1.0 + float32(math.Tanh(math.Sqrt(2.0/math.Pi)*(x64+0.044715*math.Pow(x64, 3)))))
	}

	// Second linear layer (projection back)
	output := make([]float32, dim)
	for i := 0; i < dim; i++ {
		for j := 0; j < ffnDim; j++ {
			weight := float32(rand.NormFloat64() * 0.02)
			output[i] += hidden[j] * weight
		}
	}

	return output
}

// layerNorm performs layer normalization: (x - mean) / sqrt(var + eps)
func layerNorm(input []float32) []float32 {
	eps := float32(1e-5)

	// Compute mean
	mean := float32(0)
	for _, v := range input {
		mean += v
	}
	mean /= float32(len(input))

	// Compute variance
	variance := float32(0)
	for _, v := range input {
		diff := v - mean
		variance += diff * diff
	}
	variance /= float32(len(input))

	// Normalize
	output := make([]float32, len(input))
	stddev := float32(math.Sqrt(float64(variance + eps)))
	for i, v := range input {
		output[i] = (v - mean) / stddev
	}

	return output
}

// addVectors performs element-wise addition (residual connection)
func addVectors(a, b []float32) []float32 {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}

	output := make([]float32, len(a))
	copy(output, a)

	for i := 0; i < minLen; i++ {
		output[i] += b[i]
	}

	return output
}

// computeConfidence calculates reasoning confidence based on embedding similarity
// Uses cosine similarity between output and inputs, plus entropy of attention
func computeConfidence(output []float32, query []float32, contexts [][]float32) float32 {
	// Cosine similarity with query
	querySim := cosineSimilarity(output, query)

	// Average cosine similarity with contexts
	contextSim := float32(0)
	for _, ctx := range contexts {
		contextSim += cosineSimilarity(output, ctx)
	}
	if len(contexts) > 0 {
		contextSim /= float32(len(contexts))
	}

	// Combine similarities (query more important)
	confidence := 0.6*querySim + 0.4*contextSim

	// Clamp to [0, 1]
	if confidence < 0 {
		confidence = 0
	}
	if confidence > 1 {
		confidence = 1
	}

	return confidence
}

// cosineSimilarity computes cosine similarity between two vectors
func cosineSimilarity(a, b []float32) float32 {
	dotProduct := float32(0)
	normA := float32(0)
	normB := float32(0)

	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}

	for i := 0; i < minLen; i++ {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	denominator := float32(math.Sqrt(float64(normA * normB)))
	if denominator == 0 {
		return 0
	}

	return dotProduct / denominator
}

// ParallelComputeIntensiveReasoning runs compute-intensive reasoning using
// multiple CPU cores for true parallel processing
func ParallelComputeIntensiveReasoning(query string, contextDocs []string, hiddenDim int, numHeads int, numLayers int) (embedding []float32, confidence float32) {
	numCores := runtime.NumCPU()
	runtime.GOMAXPROCS(numCores) // Ensure we use all available cores

	// Run standard compute-intensive reasoning (internally uses goroutines for attention heads)
	return ComputeIntensiveReasoning(query, contextDocs, hiddenDim, numHeads, numLayers)
}
