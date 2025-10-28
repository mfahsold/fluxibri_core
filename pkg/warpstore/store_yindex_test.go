package warpstore

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/index"
)

func TestNearestByYUsesModuleWhenAvailable(t *testing.T) {
	store := &Store{}

	// Baseline data (sorted arrays kept for fallback).
	store.sortedY = []float32{1, 3, 5, 7, 9}
	store.sortedIDs = []int{0, 1, 2, 3, 4}

	// Build linear index via modular package to simulate improved Y-index.
	yIdx, err := index.Build(store.sortedY, store.sortedIDs, &index.Config{Mode: "linear"})
	require.NoError(t, err)
	store.yIndexModule = yIdx

	// Query near value 6 should return closest IDs {2,3} (values 5 and 7).
	got := store.nearestByY(6, 2, nil)
	require.Equal(t, []int{2, 3}, got)
}

func TestNearestByYFallbackWithoutModule(t *testing.T) {
	store := &Store{}
	store.sortedY = []float32{1, 3, 5, 7, 9}
	store.sortedIDs = []int{0, 1, 2, 3, 4}

	got := store.nearestByY(6, 2, nil)
	require.Equal(t, []int{2, 3}, got)
}

func TestInitYIndexLearnedMode(t *testing.T) {
	store := &Store{}
	store.indexY = []float32{1, 3, 5, 7, 9}
	store.rebuildSortedIndex()

	store.initYIndex(yIndexConfig{Mode: "learned", MaxErr: 2, Window: 6, Adaptive: true})

	require.NotNil(t, store.yIndexModule)
	stats := store.yIndexModule.Stats()
	require.Equal(t, "learned", stats.Mode)
	got := store.nearestByY(6, 2, nil)
	require.Equal(t, []int{2, 3}, got)
	require.True(t, store.yIndexAdaptive)

	t.Run("stats exposure", func(t *testing.T) {
		yStats := store.YIndexStats()
		require.Equal(t, "learned", yStats.Mode)
		require.Greater(t, yStats.NumAnchors, 0)
		require.Equal(t, store.yIndexMaxErr, yStats.MaxError)
		require.Equal(t, store.yIndexWindow, yStats.SearchWindow)
	})

	t.Run("adaptive toggle", func(t *testing.T) {
		store.initYIndex(yIndexConfig{Mode: "learned", MaxErr: 2, Window: 6, Adaptive: false})
		require.False(t, store.yIndexAdaptive)
	})
}

func TestYIndexStatsLinearFallback(t *testing.T) {
	store := &Store{}
	store.sortedY = []float32{1, 2, 3}
	store.sortedIDs = []int{10, 20, 30}
	store.yIndexMaxErr = 123

	stats := store.YIndexStats()
	require.Equal(t, "linear", stats.Mode)
	require.Equal(t, 3, stats.NumVectors)
	require.Equal(t, 123, stats.MaxError)
}
