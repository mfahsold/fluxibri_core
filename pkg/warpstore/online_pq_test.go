package warpstore

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTrainOPQRotationOrthonormal(t *testing.T) {
	vectors := [][]float32{
		{100, 1, 0},
		{110, 2, 0},
		{90, -1, 0},
		{105, 0, 0},
	}

	rotation, err := TrainOPQRotation(vectors, 0)
	require.NoError(t, err)
	require.Equal(t, 3, len(rotation))

	// Rotation must be orthonormal: rows form an orthonormal basis.
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			var dot float64
			for k := 0; k < 3; k++ {
				dot += float64(rotation[i][k]) * float64(rotation[j][k])
			}
			if i == j {
				require.InDelta(t, 1.0, dot, 1e-6)
			} else {
				require.InDelta(t, 0.0, dot, 1e-6)
			}
		}
	}
}

func TestOnlinePQSetRotation(t *testing.T) {
	pq, err := NewOnlinePQ(3, 3, 4, true)
	require.NoError(t, err)

	rotation := [][]float32{
		{0, 1, 0},
		{1, 0, 0},
		{0, 0, 1},
	}

	require.NoError(t, pq.SetRotation(rotation))

	pq.mu.RLock()
	defer pq.mu.RUnlock()
	require.Equal(t, rotation, pq.rotation)
	require.Equal(t, int64(1), pq.rotationUpdates)
}

func TestOnlinePQSetRotationDimensionMismatch(t *testing.T) {
	pq, err := NewOnlinePQ(2, 2, 4, true)
	require.NoError(t, err)

	rotation := [][]float32{{1, 0, 0}, {0, 1, 0}}
	require.Error(t, pq.SetRotation(rotation))
}
