package warpstore

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTrainOPQRotationVarianceOrdering(t *testing.T) {
	vectors := [][]float32{
		{100, 1, 0},
		{110, 2, 0},
		{90, -1, 0},
		{105, 0, 0},
	}

	rotation, err := TrainOPQRotation(vectors, 0)
	require.NoError(t, err)
	require.Equal(t, 3, len(rotation))

	// Variance of dimension 0 should dominate, with dimension 1 second and dimension 2 last.
	require.Equal(t, []float32{1, 0, 0}, rotation[0])
	require.Equal(t, []float32{0, 1, 0}, rotation[1])
	require.Equal(t, []float32{0, 0, 1}, rotation[2])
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
