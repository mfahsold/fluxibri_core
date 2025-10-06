package query

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"testing"
	"time"
)

func TestFastScanAccumulate(t *testing.T) {
	tables := [][]float32{
		{0, 1, 2},
		{0, 0.5, 1},
	}
	code := []uint8{1, 2}
	dist, ok := fastScanAccumulate(code, tables, 0)
	if !ok {
		t.Fatalf("expected valid accumulation")
	}
	if diff := math.Abs(float64(dist - 2)); diff > 1e-6 {
		t.Fatalf("unexpected distance: got %.3f want 2", dist)
	}

	bad := []uint8{1, 3}
	if _, ok := fastScanAccumulate(bad, tables, 0); ok {
		t.Fatalf("expected accumulation failure for out-of-range code")
	}

	// Early exit should still be valid when cutoff is exceeded.
	if dist, ok := fastScanAccumulate(code, tables, 1.0); !ok || dist <= 1.0 {
		t.Fatalf("expected early-exit distance > cutoff, got %.3f (ok=%v)", dist, ok)
	}
}

func TestRankCandidatesByPQMatchesReference(t *testing.T) {
	const (
		m         = 8
		centroids = 64
		n         = 512
		limit     = 20
		trials    = 16
	)

	for seed := int64(0); seed < trials; seed++ {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			rand.Seed(time.Now().UnixNano() + seed)
			candidateIDs := make([]int, n)
			for i := range candidateIDs {
				candidateIDs[i] = i
			}

			pqCodes := make([][]uint8, n)
			for i := range pqCodes {
				codes := make([]uint8, m)
				for j := 0; j < m; j++ {
					codes[j] = uint8(rand.Intn(centroids))
				}
				pqCodes[i] = codes
			}

			distanceTables := make([][]float32, m)
			for i := 0; i < m; i++ {
				table := make([]float32, centroids)
				for j := 0; j < centroids; j++ {
					table[j] = float32(i)*0.1 + float32(j)*0.05
				}
				distanceTables[i] = table
			}

			got, err := rankCandidatesByPQ(candidateIDs, pqCodes, distanceTables, m, limit)
			if err != nil {
				t.Fatalf("rankCandidatesByPQ error: %v", err)
			}

			want := referenceRankCandidatesByPQ(candidateIDs, pqCodes, distanceTables, m, limit)
			if len(got) != len(want) {
				t.Fatalf("mismatched result length: got %d want %d", len(got), len(want))
			}

			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("result mismatch at %d: got %d want %d", i, got[i], want[i])
				}
			}
		})
	}
}

func referenceRankCandidatesByPQ(candidateIDs []int, pqCodes [][]uint8, distanceTables [][]float32, m, limit int) []int {
	type score struct {
		id   int
		dist float32
	}
	acc := make([]score, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		codes := pqCodes[id]
		if len(codes) != m {
			continue
		}
		var dist float32
		valid := true
		for i := 0; i < m; i++ {
			idx := int(codes[i])
			if idx >= len(distanceTables[i]) {
				valid = false
				break
			}
			dist += distanceTables[i][idx]
		}
		if !valid {
			continue
		}
		acc = append(acc, score{id: id, dist: dist})
	}
	if len(acc) == 0 {
		return []int{}
	}
	// Stable sort equivalent to original implementation.
	sort.Slice(acc, func(i, j int) bool {
		if acc[i].dist == acc[j].dist {
			return acc[i].id < acc[j].id
		}
		return acc[i].dist < acc[j].dist
	})
	if limit <= 0 || limit > len(acc) {
		limit = len(acc)
	}
	res := make([]int, limit)
	for i := 0; i < limit; i++ {
		res[i] = acc[i].id
	}
	return res
}

func BenchmarkRankCandidatesByPQReference(b *testing.B) {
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
		_ = referenceRankCandidatesByPQ(candidateIDs, pqCodes, distanceTables, m, limit)
	}
}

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
