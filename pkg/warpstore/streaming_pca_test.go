package warpstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestShouldSuggestRebuild(t *testing.T) {
	spca := NewStreamingPCA(4, 3)

	// When variance never dropped, no rebuild suggestion.
	require.False(t, spca.ShouldSuggestRebuild(10*time.Minute))

	// Simulate sustained variance drop.
	spca.mu.Lock()
	spca.yVarianceBelowSince = time.Now().Add(-15 * time.Minute)
	spca.mu.Unlock()
	require.True(t, spca.ShouldSuggestRebuild(10*time.Minute))

	// Short durations should not trigger.
	require.False(t, spca.ShouldSuggestRebuild(30*time.Minute))

	// Reset and verify suggestion clears.
	spca.mu.Lock()
	spca.yVarianceBelowSince = time.Time{}
	spca.mu.Unlock()
	require.False(t, spca.ShouldSuggestRebuild(10*time.Minute))
}
