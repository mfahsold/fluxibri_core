// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

import (
	"context"
	"errors"
	"strings"
	"testing"

	json "github.com/goccy/go-json"
	"github.com/prometheus/client_golang/prometheus"
	promtestutil "github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
	"github.com/spf13/viper"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	"github.com/gomodule/redigo/redis"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type mockConn struct {
	cmd   string
	args  []interface{}
	reply interface{}
	err   error
}

func (m *mockConn) Do(cmd string, args ...interface{}) (interface{}, error) {
	if cmd != "" {
		m.cmd = cmd
		m.args = args
	}
	if m.err != nil {
		return nil, m.err
	}
	if m.reply == nil {
		m.reply = []interface{}{int64(0)}
	}
	return m.reply, nil
}
func (m *mockConn) Close() error                      { return nil }
func (m *mockConn) Err() error                        { return m.err }
func (m *mockConn) Send(string, ...interface{}) error { return nil }
func (m *mockConn) Flush() error                      { return nil }
func (m *mockConn) Receive() (interface{}, error)     { return nil, nil }

func newTestService(reply interface{}, err error) (*Service, *mockConn) {
	mc := &mockConn{reply: reply, err: err}
	pool := &redis.Pool{Dial: func() (redis.Conn, error) { return mc, nil }}
	client := redisearch.NewClientFromPool(pool, "idx")
	backend := &redisBackend{client: client}
	return &Service{backends: []Backend{backend}}, mc
}

func TestRetrieveDefaultTopK(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test service")
	svc, conn := newTestService([]interface{}{int64(0)}, nil)
	logger.SectionEnd("Setup test service")

	logger.SectionStart("Test retrieve with default topK")
	_, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi"})
	testutil.AssertNoError(t, err, "retrieve should not error")
	logger.SectionEnd("Test retrieve with default topK")

	logger.SectionStart("Verify Redis command")
	testutil.AssertEqual(t, "FT.SEARCH", conn.cmd, "expected FT.SEARCH command")
	testutil.AssertTrue(t, len(conn.args) >= 5, "expected args length >=5")
	testutil.AssertEqual(t, "LIMIT", conn.args[2], "expected LIMIT keyword")
	testutil.AssertEqual(t, 0, conn.args[3], "expected LIMIT offset 0")
	testutil.AssertEqual(t, 5, conn.args[4], "expected LIMIT count 5")
	logger.Metric("command", conn.cmd, "redis_command")
	logger.Metric("args_count", len(conn.args), "arguments")
	logger.Success("Default topK retrieval working correctly")
	logger.SectionEnd("Verify Redis command")
}

func TestRetrieveMapsDocuments(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test data and service")
	reply := []interface{}{
		int64(1),
		[]byte("d1"),
		[]interface{}{
			[]byte("text"), []byte("hello"),
			[]byte("title"), []byte("doc"),
		},
	}
	metrics.RetrieverSuccesses.Reset()
	svc, _ := newTestService(reply, nil)
	logger.SectionEnd("Setup test data and service")

	logger.SectionStart("Test document retrieval and mapping")
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	testutil.AssertNoError(t, err, "retrieve should not error")
	testutil.AssertEqual(t, 1, len(resp.GetResults()), "expected 1 result")
	doc := resp.GetResults()[0]
	testutil.AssertEqual(t, "d1", doc.GetDocId(), "document ID should match")
	testutil.AssertEqual(t, "hello", doc.GetContent(), "document content should match")
	logger.SectionEnd("Test document retrieval and mapping")

	logger.SectionStart("Verify metadata parsing")
	var meta map[string]interface{}
	err = json.Unmarshal([]byte(doc.GetMetadata()), &meta)
	testutil.AssertNoError(t, err, "metadata should unmarshal correctly")
	testutil.AssertEqual(t, "hello", meta["text"], "text metadata should match")
	testutil.AssertEqual(t, "doc", meta["title"], "title metadata should match")
	logger.SectionEnd("Verify metadata parsing")

	logger.SectionStart("Verify metrics")
	successMetric := promtestutil.ToFloat64(metrics.RetrieverSuccesses.WithLabelValues("redissearch"))
	testutil.AssertEqual(t, 1.0, successMetric, "success metric should be 1")
	logger.Metric("results_count", len(resp.GetResults()), "documents")
	logger.Metric("success_metric", successMetric, "metric_value")
	logger.Success("Document mapping and metrics working correctly")
	logger.SectionEnd("Verify metrics")
}

func TestRetrieveZeroResultsIncrementsMetric(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Reset metrics")
	metrics.RetrieverZeroHits.Reset()
	metrics.RetrieverLatencySeconds.Reset()
	logger.SectionEnd("Reset metrics")

	logger.SectionStart("Create test service")
	svc, _ := newTestService([]interface{}{int64(0)}, nil)
	logger.SectionEnd("Create test service")

	logger.SectionStart("Retrieve with zero results")
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 2})
	testutil.AssertNoError(t, err, "retrieve should not error")
	testutil.AssertNotNil(t, resp, "response should not be nil")
	logger.SectionEnd("Retrieve with zero results")

	logger.SectionStart("Verify zero-hit metric")
	zeroHitsMetric := promtestutil.ToFloat64(metrics.RetrieverZeroHits.WithLabelValues("redissearch"))
	testutil.AssertEqual(t, 1.0, zeroHitsMetric, "zero-hit metric should be 1")
	logger.Metric("zero_hits_metric", zeroHitsMetric, "count")
	logger.SectionEnd("Verify zero-hit metric")

	logger.SectionStart("Verify latency histogram")
	metric := &dto.Metric{}
	obs := metrics.RetrieverLatencySeconds.WithLabelValues("redissearch")
	hist, ok := obs.(prometheus.Metric)
	testutil.AssertTrue(t, ok, "latency observer should implement prometheus.Metric")
	err = hist.Write(metric)
	testutil.AssertNoError(t, err, "histogram write should not error")
	sampleCount := metric.GetHistogram().GetSampleCount()
	testutil.AssertEqual(t, uint64(1), sampleCount, "latency sample count should be 1")
	logger.Metric("latency_samples", sampleCount, "count")
	logger.Success("Zero results metrics working correctly")
	logger.SectionEnd("Verify latency histogram")
}

func TestRetrieveSearchError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create test service with error")
	svc, _ := newTestService(nil, errors.New("boom"))
	logger.SectionEnd("Create test service with error")

	logger.SectionStart("Attempt retrieve with error")
	_, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	testutil.AssertNotNil(t, err, "expected error from retrieve")
	logger.SectionEnd("Attempt retrieve with error")

	logger.SectionStart("Verify error type")
	st, ok := status.FromError(err)
	testutil.AssertTrue(t, ok, "error should be a gRPC status")
	testutil.AssertEqual(t, codes.Internal, st.Code(), "error should be internal status")
	logger.Metric("error_code", int(st.Code()), "grpc_code")
	logger.Success("Search error handling working correctly")
	logger.SectionEnd("Verify error type")
}

type stubBackend struct {
	name      string
	result    *SearchResult
	err       error
	callCount int
}

func (s *stubBackend) Search(context.Context, string, int) (*SearchResult, error) {
	s.callCount++
	if s.err != nil {
		return nil, s.err
	}
	if s.result != nil {
		return s.result, nil
	}
	return &SearchResult{Documents: nil}, nil
}

func (s *stubBackend) Name() string { return s.name }

type healthStubBackend struct {
	*stubBackend
	healthErr error
}

func (h *healthStubBackend) HealthCheck(context.Context) error {
	return h.healthErr
}

func TestRetrieveAnnotatesFallbackEnergy(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Reset fallback metrics")
	metrics.RetrieverFallbacks.Reset()
	logger.SectionEnd("Reset fallback metrics")

	logger.SectionStart("Create stub backends")
	first := &stubBackend{name: "warp-core", result: &SearchResult{Documents: nil, Energy: &pb.EnergyHint{Mode: "balanced", Detail: "tau=0.30"}}}
	second := &stubBackend{name: "redissearch", result: &SearchResult{Documents: []*pb.Document{{DocId: "redis:1", Content: "result"}}}}
	svc := &Service{backends: []Backend{first, second}, health: make(map[string]backendHealth)}
	logger.Metric("backends_count", 2, "count")
	logger.SectionEnd("Create stub backends")

	logger.SectionStart("Perform retrieve with fallback")
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	testutil.AssertNoError(t, err, "retrieve should succeed")
	logger.SectionEnd("Perform retrieve with fallback")

	logger.SectionStart("Verify backend calls")
	testutil.AssertEqual(t, 1, first.callCount, "first backend should be called once")
	testutil.AssertEqual(t, 1, second.callCount, "second backend should be called once")
	logger.Metric("first_backend_calls", first.callCount, "count")
	logger.Metric("second_backend_calls", second.callCount, "count")
	logger.SectionEnd("Verify backend calls")

	logger.SectionStart("Verify energy hint population")
	testutil.AssertNotNil(t, resp.Energy, "energy hint should be populated")
	testutil.AssertEqual(t, "balanced", resp.Energy.GetMode(), "energy mode should match")
	logger.SectionEnd("Verify energy hint population")

	logger.SectionStart("Verify fallback detail")
	detail := resp.Energy.GetDetail()
	testutil.AssertTrue(t, strings.Contains(detail, "fallback:warp-core->redissearch reason=zero_results"), "detail should contain fallback info")
	testutil.AssertTrue(t, strings.Contains(detail, "tau=0.30"), "detail should preserve original tau value")
	logger.SectionEnd("Verify fallback detail")

	logger.SectionStart("Verify fallback flags")
	testutil.AssertTrue(t, resp.Energy.GetFallbackUsed(), "fallback used flag should be set")
	logger.SectionEnd("Verify fallback flags")

	logger.SectionStart("Verify fallback trace")
	fallbacks := resp.Energy.GetFallbacks()
	testutil.AssertEqual(t, 1, len(fallbacks), "should have one fallback trace")
	fb := fallbacks[0]
	testutil.AssertEqual(t, "warp-core", fb.GetFrom(), "fallback from should match")
	testutil.AssertEqual(t, "redissearch", fb.GetTo(), "fallback to should match")
	testutil.AssertEqual(t, "zero_results", fb.GetReason(), "fallback reason should match")
	logger.Metric("fallback_traces", len(fallbacks), "count")
	logger.SectionEnd("Verify fallback trace")

	logger.SectionStart("Verify fallback metric")
	fallbackMetric := promtestutil.ToFloat64(metrics.RetrieverFallbacks.WithLabelValues("warp-core", "redissearch", "zero_results"))
	testutil.AssertEqual(t, 1.0, fallbackMetric, "fallback metric should be incremented")
	logger.Metric("fallback_metric", fallbackMetric, "count")
	logger.Success("Fallback energy annotation working correctly")
	logger.SectionEnd("Verify fallback metric")
}

func TestRetrieveFallbackOnErrorAnnotatesEnergy(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Reset fallback metrics")
	metrics.RetrieverFallbacks.Reset()
	logger.SectionEnd("Reset fallback metrics")

	logger.SectionStart("Create stub backends with error")
	first := &stubBackend{name: "warp-core", err: errors.New("boom")}
	second := &stubBackend{name: "redissearch", result: &SearchResult{Documents: []*pb.Document{{DocId: "redis:1", Content: "result"}}}}
	svc := &Service{backends: []Backend{first, second}}
	logger.SectionEnd("Create stub backends with error")

	logger.SectionStart("Perform retrieve with error fallback")
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	testutil.AssertNoError(t, err, "retrieve should succeed despite first backend error")
	logger.SectionEnd("Perform retrieve with error fallback")

	logger.SectionStart("Verify energy hint population")
	testutil.AssertNotNil(t, resp.Energy, "energy hint should be populated")
	logger.SectionEnd("Verify energy hint population")

	logger.SectionStart("Verify error fallback detail")
	detail := resp.Energy.GetDetail()
	testutil.AssertTrue(t, strings.Contains(detail, "fallback:warp-core->redissearch reason=error"), "detail should contain error fallback info")
	logger.SectionEnd("Verify error fallback detail")

	logger.SectionStart("Verify fallback flags")
	testutil.AssertTrue(t, resp.Energy.GetFallbackUsed(), "fallback used flag should be set")
	logger.SectionEnd("Verify fallback flags")

	logger.SectionStart("Verify error fallback trace")
	fallbacks := resp.Energy.GetFallbacks()
	testutil.AssertEqual(t, 1, len(fallbacks), "should have one fallback trace")
	fb := fallbacks[0]
	testutil.AssertEqual(t, "error", fb.GetReason(), "fallback reason should be error")
	logger.Metric("fallback_traces", len(fallbacks), "count")
	logger.SectionEnd("Verify error fallback trace")

	logger.SectionStart("Verify error fallback metric")
	fallbackMetric := promtestutil.ToFloat64(metrics.RetrieverFallbacks.WithLabelValues("warp-core", "redissearch", "error"))
	testutil.AssertEqual(t, 1.0, fallbackMetric, "error fallback metric should be incremented")
	logger.Metric("error_fallback_metric", fallbackMetric, "count")
	logger.Success("Error fallback energy annotation working correctly")
	logger.SectionEnd("Verify error fallback metric")
}

func TestRetrieveSkipsUnhealthyBackend(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Reset metrics")
	metrics.RetrieverFallbacks.Reset()
	metrics.RetrieverSuccesses.Reset()
	logger.SectionEnd("Reset metrics")

	logger.SectionStart("Create backends with health check")
	first := &healthStubBackend{stubBackend: &stubBackend{name: "warp-core"}, healthErr: errors.New("probe failed")}
	second := &stubBackend{name: "redissearch", result: &SearchResult{Documents: []*pb.Document{{DocId: "redis:1", Content: "ok"}}}}
	svc := &Service{backends: []Backend{first, second}, health: make(map[string]backendHealth)}
	svc.setBackendHealth("warp-core", false, "probe failed")
	logger.SectionEnd("Create backends with health check")

	logger.SectionStart("Perform retrieve with unhealthy backend")
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hello", TopK: 1})
	testutil.AssertNoError(t, err, "retrieve should succeed")
	testutil.AssertNotNil(t, resp, "response should not be nil")
	testutil.AssertEqual(t, 1, len(resp.GetResults()), "should have one result")
	logger.SectionEnd("Perform retrieve with unhealthy backend")

	logger.SectionStart("Verify unhealthy backend skipped")
	testutil.AssertEqual(t, 0, first.callCount, "unhealthy backend should not be called")
	testutil.AssertEqual(t, 1, second.callCount, "healthy backend should be called once")
	logger.Metric("unhealthy_calls", first.callCount, "count")
	logger.Metric("healthy_calls", second.callCount, "count")
	logger.SectionEnd("Verify unhealthy backend skipped")

	logger.SectionStart("Verify fallback flags")
	testutil.AssertTrue(t, resp.Energy.GetFallbackUsed(), "fallback flag should be set")
	logger.SectionEnd("Verify fallback flags")

	logger.SectionStart("Verify health fallback trace")
	fallbacks := resp.Energy.GetFallbacks()
	testutil.AssertEqual(t, 1, len(fallbacks), "should have one fallback trace")
	fb := fallbacks[0]
	testutil.AssertEqual(t, "warp-core", fb.GetFrom(), "fallback from should match")
	testutil.AssertEqual(t, "redissearch", fb.GetTo(), "fallback to should match")
	testutil.AssertEqual(t, "health:probe failed", fb.GetReason(), "fallback reason should include health error")
	logger.Metric("fallback_traces", len(fallbacks), "count")
	logger.SectionEnd("Verify health fallback trace")

	logger.SectionStart("Verify health fallback detail")
	detail := resp.Energy.GetDetail()
	testutil.AssertTrue(t, strings.Contains(detail, "reason=health:probe failed"), "detail should contain health reason")
	logger.SectionEnd("Verify health fallback detail")

	logger.SectionStart("Verify health fallback metric")
	fallbackMetric := promtestutil.ToFloat64(metrics.RetrieverFallbacks.WithLabelValues("warp-core", "redissearch", "health"))
	testutil.AssertEqual(t, 1.0, fallbackMetric, "health fallback metric should be incremented")
	logger.Metric("health_fallback_metric", fallbackMetric, "count")
	logger.Success("Unhealthy backend skipping working correctly")
	logger.SectionEnd("Verify health fallback metric")
}

func TestNewServicePrefersWarpByDefault(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup environment")
	t.Setenv("CTX_STORE", "")
	called := make([]string, 0, 3)
	origWarp, origMemvid, origRedis, origQdrant := warpBackendFactory, memvidBackendFactory, redisBackendFactory, qdrantBackendFactory
	warpBackendFactory = func() Backend {
		called = append(called, "warp")
		return nil
	}
	memvidBackendFactory = func() Backend {
		called = append(called, "memvid")
		return &stubBackend{name: "memvid"}
	}
	redisBackendFactory = func() Backend {
		called = append(called, "redis")
		return &stubBackend{name: "redissearch"}
	}
	qdrantBackendFactory = func() Backend {
		called = append(called, "qdrant")
		return nil
	}
	t.Cleanup(func() {
		warpBackendFactory, memvidBackendFactory = origWarp, origMemvid
		redisBackendFactory, qdrantBackendFactory = origRedis, origQdrant
	})
	logger.SectionEnd("Setup environment")

	logger.SectionStart("Create service with default preferences")
	svc := NewService()
	testutil.AssertTrue(t, len(svc.backends) > 0, "expected at least one backend")
	logger.SectionEnd("Create service with default preferences")

	logger.SectionStart("Verify backend preference order")
	testutil.AssertEqual(t, "memvid", svc.backends[0].Name(), "first backend should be memvid")
	testutil.AssertTrue(t, len(called) >= 2, "expected at least two factory calls")
	testutil.AssertEqual(t, "warp", called[0], "first call should be warp")
	testutil.AssertEqual(t, "memvid", called[1], "second call should be memvid")
	testutil.AssertTrue(t, len(svc.backends) >= 2, "expected at least two backends")
	testutil.AssertEqual(t, "redissearch", svc.backends[1].Name(), "second backend should be redissearch")
	logger.Metric("backend_count", len(svc.backends), "count")
	logger.Metric("factory_calls", len(called), "count")
	logger.SectionEnd("Verify backend preference order")

	logger.Success("Warp-core default preference working correctly")
}

func TestNewServiceHonoursWarpPreference(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup environment with warp preference")
	t.Setenv("CTX_STORE", "warp")
	called := make([]string, 0, 3)
	origWarp, origMemvid, origRedis := warpBackendFactory, memvidBackendFactory, redisBackendFactory
	warpBackendFactory = func() Backend {
		called = append(called, "warp")
		return &stubBackend{name: "warp"}
	}
	memvidBackendFactory = func() Backend {
		called = append(called, "memvid")
		return &stubBackend{name: "memvid"}
	}
	redisBackendFactory = func() Backend {
		called = append(called, "redis")
		return &stubBackend{name: "redissearch"}
	}
	t.Cleanup(func() {
		warpBackendFactory, memvidBackendFactory, redisBackendFactory = origWarp, origMemvid, origRedis
	})
	logger.SectionEnd("Setup environment with warp preference")

	logger.SectionStart("Create service with warp preference")
	svc := NewService()
	testutil.AssertTrue(t, len(svc.backends) > 0, "expected at least one backend")
	logger.SectionEnd("Create service with warp preference")

	logger.SectionStart("Verify warp backend preference")
	testutil.AssertEqual(t, "warp", svc.backends[0].Name(), "first backend should be warp")
	testutil.AssertTrue(t, len(called) > 0, "expected at least one factory call")
	testutil.AssertEqual(t, "warp", called[0], "first call should be warp")
	logger.Metric("backend_count", len(svc.backends), "count")
	logger.Metric("factory_calls", len(called), "count")
	logger.SectionEnd("Verify warp backend preference")

	logger.Success("Warp preference honored correctly")
}

func TestNewServiceRespectsRedisPreference(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup viper config for redis preference")
	// Save and restore viper state
	origStore := viper.GetString("CTX_STORE")
	defer viper.Set("CTX_STORE", origStore)

	viper.Set("CTX_STORE", "redissearch")
	called := make([]string, 0, 3)
	origWarp, origMemvid, origRedis := warpBackendFactory, memvidBackendFactory, redisBackendFactory
	warpBackendFactory = func() Backend {
		called = append(called, "warp")
		return &stubBackend{name: "warp"}
	}
	memvidBackendFactory = func() Backend {
		called = append(called, "memvid")
		return &stubBackend{name: "memvid"}
	}
	redisBackendFactory = func() Backend {
		called = append(called, "redis")
		return &stubBackend{name: "redissearch"}
	}
	t.Cleanup(func() {
		warpBackendFactory, memvidBackendFactory, redisBackendFactory = origWarp, origMemvid, origRedis
	})
	logger.SectionEnd("Setup viper config for redis preference")

	logger.SectionStart("Create service with redis preference")
	svc := NewService()
	testutil.AssertTrue(t, len(svc.backends) > 0, "expected at least one backend")
	logger.SectionEnd("Create service with redis preference")

	logger.SectionStart("Verify redis backend preference")
	testutil.AssertEqual(t, "redissearch", svc.backends[0].Name(), "first backend should be redissearch")
	testutil.AssertEqual(t, 1, len(called), "expected exactly one factory call")
	testutil.AssertEqual(t, "redis", called[0], "only redis factory should be called")
	logger.Metric("backend_count", len(svc.backends), "count")
	logger.Metric("factory_calls", len(called), "count")
	logger.SectionEnd("Verify redis backend preference")

	logger.Success("Redis preference respected correctly")
}

func TestNewServiceFallsBackWhenFactoriesFail(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup viper config for warp preference with failing factories")
	// Save and restore viper state
	origStore := viper.GetString("CTX_STORE")
	defer viper.Set("CTX_STORE", origStore)

	viper.Set("CTX_STORE", "warp")
	origWarp, origMemvid, origRedis := warpBackendFactory, memvidBackendFactory, redisBackendFactory
	warpBackendFactory = func() Backend { return nil }
	memvidBackendFactory = func() Backend { return nil }
	redisBackendFactory = func() Backend { return nil }
	t.Cleanup(func() {
		warpBackendFactory, memvidBackendFactory, redisBackendFactory = origWarp, origMemvid, origRedis
	})
	logger.SectionEnd("Setup viper config for warp preference with failing factories")

	logger.SectionStart("Create service with failing factories")
	svc := NewService()
	testutil.AssertTrue(t, len(svc.backends) > 0, "expected fallback backend, got nil")
	logger.SectionEnd("Create service with failing factories")

	logger.SectionStart("Verify fallback to redissearch")
	testutil.AssertEqual(t, "redissearch", svc.backends[0].Name(), "expected redissearch fallback")
	logger.Metric("backend_count", len(svc.backends), "count")
	logger.SectionEnd("Verify fallback to redissearch")

	logger.Success("Factory failure fallback working correctly")
}

func TestRetrieveFallsBackToNextBackendOnZeroHits(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Reset metrics")
	metrics.RetrieverZeroHits.Reset()
	metrics.RetrieverFallbacks.Reset()
	metrics.RetrieverSuccesses.Reset()
	logger.SectionEnd("Reset metrics")

	logger.SectionStart("Create backends with zero results and fallback")
	first := &stubBackend{name: "warp"}
	second := &stubBackend{name: "redissearch", result: &SearchResult{
		Documents: []*pb.Document{{DocId: "1", Content: "hi"}},
	}}
	svc := &Service{backends: []Backend{first, second}}
	logger.SectionEnd("Create backends with zero results and fallback")

	logger.SectionStart("Perform retrieve with zero hits fallback")
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	testutil.AssertNoError(t, err, "retrieve should succeed")
	testutil.AssertEqual(t, 1, len(resp.GetResults()), "expected fallback result")
	logger.SectionEnd("Perform retrieve with zero hits fallback")

	logger.SectionStart("Verify backend call counts")
	testutil.AssertEqual(t, 1, first.callCount, "first backend should be called once")
	testutil.AssertEqual(t, 1, second.callCount, "second backend should be called once")
	logger.Metric("first_backend_calls", first.callCount, "count")
	logger.Metric("second_backend_calls", second.callCount, "count")
	logger.SectionEnd("Verify backend call counts")

	logger.SectionStart("Verify zero hits metric untouched")
	zeroHitsMetric := promtestutil.ToFloat64(metrics.RetrieverZeroHits.WithLabelValues("redissearch"))
	testutil.AssertEqual(t, 0.0, zeroHitsMetric, "zero-hit metric should be untouched for fallback success")
	logger.Metric("zero_hits_metric", zeroHitsMetric, "count")
	logger.SectionEnd("Verify zero hits metric untouched")

	logger.SectionStart("Verify fallback metric")
	fallbackMetric := promtestutil.ToFloat64(metrics.RetrieverFallbacks.WithLabelValues("warp", "redissearch", "zero_results"))
	testutil.AssertEqual(t, 1.0, fallbackMetric, "fallback metric should record zero-results hop")
	logger.Metric("fallback_metric", fallbackMetric, "count")
	logger.SectionEnd("Verify fallback metric")

	logger.SectionStart("Verify success metric")
	successMetric := promtestutil.ToFloat64(metrics.RetrieverSuccesses.WithLabelValues("redissearch"))
	testutil.AssertEqual(t, 1.0, successMetric, "success metric should be incremented for redissearch")
	logger.Metric("success_metric", successMetric, "count")
	logger.SectionEnd("Verify success metric")

	logger.Success("Zero hits fallback working correctly")
}

func TestRetrieveFallsBackOnError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Reset metrics")
	metrics.RetrieverZeroHits.Reset()
	metrics.RetrieverFallbacks.Reset()
	metrics.RetrieverSuccesses.Reset()
	logger.SectionEnd("Reset metrics")

	logger.SectionStart("Create backends with error and fallback")
	first := &stubBackend{name: "warp", err: errors.New("boom")}
	second := &stubBackend{name: "redissearch", result: &SearchResult{Documents: []*pb.Document{{DocId: "1"}}}}
	svc := &Service{backends: []Backend{first, second}}
	logger.SectionEnd("Create backends with error and fallback")

	logger.SectionStart("Perform retrieve with error fallback")
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	testutil.AssertNoError(t, err, "retrieve should succeed despite first backend error")
	testutil.AssertEqual(t, 1, len(resp.GetResults()), "expected fallback result")
	logger.SectionEnd("Perform retrieve with error fallback")

	logger.SectionStart("Verify backend call counts")
	testutil.AssertEqual(t, 1, first.callCount, "first backend should be called once")
	testutil.AssertEqual(t, 1, second.callCount, "second backend should be called once")
	logger.Metric("first_backend_calls", first.callCount, "count")
	logger.Metric("second_backend_calls", second.callCount, "count")
	logger.SectionEnd("Verify backend call counts")

	logger.SectionStart("Verify error fallback metric")
	fallbackMetric := promtestutil.ToFloat64(metrics.RetrieverFallbacks.WithLabelValues("warp", "redissearch", "error"))
	testutil.AssertEqual(t, 1.0, fallbackMetric, "fallback metric should record error hop")
	logger.Metric("error_fallback_metric", fallbackMetric, "count")
	logger.SectionEnd("Verify error fallback metric")

	logger.SectionStart("Verify success metric")
	successMetric := promtestutil.ToFloat64(metrics.RetrieverSuccesses.WithLabelValues("redissearch"))
	testutil.AssertEqual(t, 1.0, successMetric, "success metric should be incremented for redissearch")
	logger.Metric("success_metric", successMetric, "count")
	logger.SectionEnd("Verify success metric")

	logger.Success("Error fallback working correctly")
}
