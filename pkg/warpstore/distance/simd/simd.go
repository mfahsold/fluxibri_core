package simd

// SIMD distance computation functions for vector search

// DetectedBackend returns the detected SIMD backend
func DetectedBackend() string {
	return "Generic" // Stub implementation
}

// CosineSimilarity computes cosine similarity between two vectors
func CosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0.0
	}

	var dotProduct, normA, normB float32
	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0.0
	}

	return dotProduct / (normA*normB + 1e-8) // Add small epsilon to avoid division by zero
}

// EuclideanDistance computes Euclidean distance between two vectors
func EuclideanDistance(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0.0
	}

	var sum float32
	for i := range a {
		diff := a[i] - b[i]
		sum += diff * diff
	}
	return sum
}

// DotProduct computes dot product between two vectors
func DotProduct(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0.0
	}

	var sum float32
	for i := range a {
		sum += a[i] * b[i]
	}
	return sum
}
