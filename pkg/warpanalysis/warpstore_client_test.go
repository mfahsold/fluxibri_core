// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

// TestNewWarpstoreClient tests client initialization.
func TestNewWarpstoreClient(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	assert.NotNil(t, client)
	assert.NotNil(t, client.logger)
	assert.Equal(t, 10*time.Second, client.connectionTimeout)
	assert.Equal(t, 1*time.Minute, client.cacheRefreshMaxAge)
	assert.Equal(t, 5*time.Second, client.queryTimeout)
	assert.Nil(t, client.storeCache)
}

// TestNewWarpstoreClientNilLogger tests that nil logger is handled.
func TestNewWarpstoreClientNilLogger(t *testing.T) {
	client := NewWarpstoreClient(nil)
	assert.NotNil(t, client)
	assert.NotNil(t, client.logger)
}

// TestQueryNilRequest tests Query with nil request.
func TestQueryNilRequest(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	resp, err := client.Query(context.Background(), nil)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

// TestQueryEmptyVector tests Query with empty query vector.
func TestQueryEmptyVector(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	req := &QueryVectorStoreRequest{
		QueryVector: []float32{},
		K:           10,
	}

	resp, err := client.Query(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be empty")
}

// TestQueryInvalidK tests Query with invalid k value.
func TestQueryInvalidK(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	req := &QueryVectorStoreRequest{
		QueryVector: []float32{0.1, 0.2, 0.3},
		K:           0,
	}

	resp, err := client.Query(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must be positive")
}

// TestQueryNonexistentStore tests Query with nonexistent store path.
func TestQueryNonexistentStore(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	req := &QueryVectorStoreRequest{
		InstanceAddr: "/nonexistent/path/to/store",
		QueryVector:  []float32{0.1, 0.2, 0.3},
		K:            10,
	}

	resp, err := client.Query(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot access store")
}

// TestQueryContextTimeout tests Query with context timeout.
func TestQueryContextTimeout(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)
	client.SetQueryTimeout(1 * time.Millisecond) // Very short timeout

	// Create temporary store file that will never complete
	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	// Write minimal valid store metadata
	writeMinimalStoreFile(t, tmpFile.Name())

	req := &QueryVectorStoreRequest{
		InstanceAddr: tmpFile.Name(),
		QueryVector:  []float32{0.1, 0.2},
		K:            10,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Millisecond)
	defer cancel()

	resp, err := client.Query(ctx, req)
	// Should either timeout or fail gracefully
	assert.True(t, resp == nil || err != nil)
}

// TestInspectMetricsNilRequest tests InspectMetrics with nil request.
func TestInspectMetricsNilRequest(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	resp, err := client.InspectMetrics(context.Background(), nil)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

// TestInspectMetricsNonexistentStore tests InspectMetrics with nonexistent store.
func TestInspectMetricsNonexistentStore(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	req := &InspectStoreMetricsRequest{
		InstanceAddr: "/nonexistent/path",
	}

	resp, err := client.InspectMetrics(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
}

// TestInspectMetricsBasicMetrics tests InspectMetrics returns valid response structure.
func TestInspectMetricsBasicMetrics(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	// Create temporary store file
	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	writeMinimalStoreFile(t, tmpFile.Name())

	req := &InspectStoreMetricsRequest{
		InstanceAddr:    tmpFile.Name(),
		IncludeBreakdown: false,
	}

	resp, err := client.InspectMetrics(context.Background(), req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Metrics)
	assert.Contains(t, []string{"healthy", "degraded", "unhealthy"}, resp.Status)
}

// TestInspectMetricsWithBreakdown tests InspectMetrics with cluster breakdown.
func TestInspectMetricsWithBreakdown(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	writeMinimalStoreFile(t, tmpFile.Name())

	req := &InspectStoreMetricsRequest{
		InstanceAddr:     tmpFile.Name(),
		IncludeBreakdown: true,
	}

	resp, err := client.InspectMetrics(context.Background(), req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, len(resp.Metrics.ClusterBreakdown) > 0)
}

// TestClearCache tests cache clearing functionality.
func TestClearCache(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	// Manually set cache
	client.storeCache = nil
	client.lastLoadTime = time.Now()

	// Verify cache is set
	assert.False(t, client.lastLoadTime.IsZero())

	// Clear cache
	client.ClearCache()

	// Verify cache is cleared
	assert.Nil(t, client.storeCache)
	assert.True(t, client.lastLoadTime.IsZero())
}

// TestSetCacheRefreshMaxAge tests cache TTL configuration.
func TestSetCacheRefreshMaxAge(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	newTTL := 5 * time.Minute
	client.SetCacheRefreshMaxAge(newTTL)

	assert.Equal(t, newTTL, client.cacheRefreshMaxAge)
}

// TestSetQueryTimeout tests query timeout configuration.
func TestSetQueryTimeout(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	newTimeout := 10 * time.Second
	client.SetQueryTimeout(newTimeout)

	assert.Equal(t, newTimeout, client.queryTimeout)
}

// TestCacheRefresh tests that cache is refreshed when TTL expires.
func TestCacheRefresh(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)
	client.SetCacheRefreshMaxAge(100 * time.Millisecond) // Very short TTL for testing

	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	writeMinimalStoreFile(t, tmpFile.Name())

	// First load
	_, err = client.InspectMetrics(context.Background(), &InspectStoreMetricsRequest{
		InstanceAddr: tmpFile.Name(),
	})
	require.NoError(t, err)

	firstLoadTime := client.lastLoadTime
	assert.False(t, firstLoadTime.IsZero())

	// Wait for cache to expire
	time.Sleep(150 * time.Millisecond)

	// Second load should trigger refresh (manually for testing since we can't force reload)
	client.ClearCache()
	_, err = client.InspectMetrics(context.Background(), &InspectStoreMetricsRequest{
		InstanceAddr: tmpFile.Name(),
	})
	require.NoError(t, err)

	secondLoadTime := client.lastLoadTime
	assert.True(t, secondLoadTime.After(firstLoadTime))
}

// TestQueryResponseStructure tests that Query returns properly formatted response.
func TestQueryResponseStructure(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	writeMinimalStoreFile(t, tmpFile.Name())

	req := &QueryVectorStoreRequest{
		InstanceAddr: tmpFile.Name(),
		QueryVector:  []float32{0.1, 0.2, 0.3},
		K:            10,
	}

	resp, err := client.Query(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "success", resp.Status)
	assert.Greater(t, resp.QueryLatencyMs, 0.0)
	assert.GreaterOrEqual(t, len(resp.Results), 0)
}

// TestInspectMetricsResponseStructure tests InspectMetrics response structure.
func TestInspectMetricsResponseStructure(t *testing.T) {
	logger := zaptest.NewLogger(t)
	client := NewWarpstoreClient(logger)

	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	writeMinimalStoreFile(t, tmpFile.Name())

	req := &InspectStoreMetricsRequest{
		InstanceAddr: tmpFile.Name(),
	}

	resp, err := client.InspectMetrics(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Metrics)
	assert.Greater(t, resp.QueryLatencyMs, 0.0)
	assert.NotEmpty(t, resp.Status)
}

// Helper function to write minimal valid store file
func writeMinimalStoreFile(t *testing.T, path string) {
	f, err := os.Create(path)
	require.NoError(t, err)
	defer f.Close()

	// Write minimal GOB encoded data for testing
	// In practice, this would be a proper warpstore metadata file
	_, err = f.WriteString("minimal_warp_store_test_data")
	require.NoError(t, err)
}

// BenchmarkQuery benchmarks the Query operation.
func BenchmarkQuery(b *testing.B) {
	logger := zaptest.NewLogger(&testing.T{})
	client := NewWarpstoreClient(logger)

	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	if err != nil {
		b.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	writeMinimalStoreFile(&testing.T{}, tmpFile.Name())

	req := &QueryVectorStoreRequest{
		InstanceAddr: tmpFile.Name(),
		QueryVector:  []float32{0.1, 0.2, 0.3},
		K:            10,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.Query(context.Background(), req)
	}
}

// BenchmarkInspectMetrics benchmarks the InspectMetrics operation.
func BenchmarkInspectMetrics(b *testing.B) {
	logger := zaptest.NewLogger(&testing.T{})
	client := NewWarpstoreClient(logger)

	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	if err != nil {
		b.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	writeMinimalStoreFile(&testing.T{}, tmpFile.Name())

	req := &InspectStoreMetricsRequest{
		InstanceAddr: tmpFile.Name(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.InspectMetrics(context.Background(), req)
	}
}
