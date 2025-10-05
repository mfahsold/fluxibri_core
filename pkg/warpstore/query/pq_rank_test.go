package query

import "testing"

func BenchmarkRankCandidatesByPQ(b *testing.B) {
	const (
		m          = 8
		centroids  = 256
		numVectors = 4096
		limit      = 16
	)

	candidateIDs := make([]int, numVectors)
	for i := range candidateIDs {
		candidateIDs[i] = i
	}

	pqCodes := make([][]uint8, numVectors)
	for i := range pqCodes {
		codes := make([]uint8, m)
		for j := 0; j < m; j++ {
			codes[j] = uint8((i + j*17) % centroids)
		}
		pqCodes[i] = codes
	}

	distanceTables := make([][]float32, m)
	for i := 0; i < m; i++ {
		table := make([]float32, centroids)
		for j := 0; j < centroids; j++ {
			table[j] = float32(i)*0.1 + float32(j)*0.01
		}
		distanceTables[i] = table
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = rankCandidatesByPQ(candidateIDs, pqCodes, distanceTables, m, limit)
	}
}
