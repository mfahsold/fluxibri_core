// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

import (
	"context"
	"errors"
	"testing"

	json "github.com/goccy/go-json"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	"github.com/gomodule/redigo/redis"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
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
	svc, conn := newTestService([]interface{}{int64(0)}, nil)
	_, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi"})
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if conn.cmd != "FT.SEARCH" {
		t.Fatalf("unexpected command %s", conn.cmd)
	}
	if len(conn.args) < 5 {
		t.Fatalf("expected args length >=5 got %v", conn.args)
	}
	if conn.args[2] != "LIMIT" || conn.args[3] != 0 || conn.args[4] != 5 {
		t.Fatalf("expected LIMIT 0 5, got %v", conn.args)
	}
}

func TestRetrieveMapsDocuments(t *testing.T) {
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
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("expected 1 result got %v", resp.GetResults())
	}
	doc := resp.GetResults()[0]
	if doc.GetDocId() != "d1" || doc.GetContent() != "hello" {
		t.Fatalf("unexpected doc %+v", doc)
	}
	var meta map[string]interface{}
	if err := json.Unmarshal([]byte(doc.GetMetadata()), &meta); err != nil {
		t.Fatalf("unmarshal metadata: %v", err)
	}
	if meta["text"] != "hello" || meta["title"] != "doc" {
		t.Fatalf("unexpected metadata %v", meta)
	}
	if got := testutil.ToFloat64(metrics.RetrieverSuccesses.WithLabelValues("redissearch")); got != 1 {
		t.Fatalf("expected success metric == 1, got %v", got)
	}
}

func TestRetrieveZeroResultsIncrementsMetric(t *testing.T) {
	metrics.RetrieverZeroHits.Reset()
	metrics.RetrieverLatencySeconds.Reset()
	svc, _ := newTestService([]interface{}{int64(0)}, nil)
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 2})
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if resp == nil {
		t.Fatalf("expected response, got nil")
	}
	if got := testutil.ToFloat64(metrics.RetrieverZeroHits.WithLabelValues("redissearch")); got != 1 {
		t.Fatalf("expected zero-hit counter == 1, got %v", got)
	}
	metric := &dto.Metric{}
	obs := metrics.RetrieverLatencySeconds.WithLabelValues("redissearch")
	hist, ok := obs.(prometheus.Metric)
	if !ok {
		t.Fatalf("latency observer does not implement prometheus.Metric")
	}
	if err := hist.Write(metric); err != nil {
		t.Fatalf("write histogram: %v", err)
	}
	if count := metric.GetHistogram().GetSampleCount(); count != 1 {
		t.Fatalf("expected latency sample count 1, got %d", count)
	}
}

func TestRetrieveSearchError(t *testing.T) {
	svc, _ := newTestService(nil, errors.New("boom"))
	_, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	if err == nil {
		t.Fatalf("expected error")
	}
	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.Internal {
		t.Fatalf("expected internal status, got %v", err)
	}
}

type stubBackend struct {
	name      string
	result    *SearchResult
	err       error
	callCount int
}

func (s *stubBackend) Search(string, int) (*SearchResult, error) {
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

func TestNewServicePrefersWarpByDefault(t *testing.T) {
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
	svc := NewService()
	if len(svc.backends) == 0 {
		t.Fatal("expected at least one backend")
	}
	if got := svc.backends[0].Name(); got != "memvid" {
		t.Fatalf("expected memvid backend first, got %s", got)
	}
	if len(called) < 2 || called[0] != "warp" || called[1] != "memvid" {
		t.Fatalf("unexpected call order %v", called)
	}
	if len(svc.backends) < 2 || svc.backends[1].Name() != "redissearch" {
		t.Fatalf("expected redissearch fallback, got %#v", svc.backends)
	}
}

func TestNewServiceHonoursWarpPreference(t *testing.T) {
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
	svc := NewService()
	if len(svc.backends) == 0 {
		t.Fatal("expected at least one backend")
	}
	if got := svc.backends[0].Name(); got != "warp" {
		t.Fatalf("expected warp backend, got %s", got)
	}
	if len(called) == 0 || called[0] != "warp" {
		t.Fatalf("expected warp first, order: %v", called)
	}
}

func TestNewServiceRespectsRedisPreference(t *testing.T) {
	t.Setenv("CTX_STORE", "redissearch")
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
	svc := NewService()
	if len(svc.backends) == 0 {
		t.Fatal("expected at least one backend")
	}
	if got := svc.backends[0].Name(); got != "redissearch" {
		t.Fatalf("expected redis backend, got %s", got)
	}
	if len(called) != 1 || called[0] != "redis" {
		t.Fatalf("expected redis factory only, calls: %v", called)
	}
}

func TestNewServiceFallsBackWhenFactoriesFail(t *testing.T) {
	t.Setenv("CTX_STORE", "warp")
	origWarp, origMemvid, origRedis := warpBackendFactory, memvidBackendFactory, redisBackendFactory
	warpBackendFactory = func() Backend { return nil }
	memvidBackendFactory = func() Backend { return nil }
	redisBackendFactory = func() Backend { return nil }
	t.Cleanup(func() {
		warpBackendFactory, memvidBackendFactory, redisBackendFactory = origWarp, origMemvid, origRedis
	})
	svc := NewService()
	if len(svc.backends) == 0 {
		t.Fatal("expected fallback backend, got nil")
	}
	if got := svc.backends[0].Name(); got != "redissearch" {
		t.Fatalf("expected redissearch fallback, got %s", got)
	}
}

func TestRetrieveFallsBackToNextBackendOnZeroHits(t *testing.T) {
	metrics.RetrieverZeroHits.Reset()
	metrics.RetrieverFallbacks.Reset()
	metrics.RetrieverSuccesses.Reset()
	first := &stubBackend{name: "warp"}
	second := &stubBackend{name: "redissearch", result: &SearchResult{
		Documents: []*pb.Document{{DocId: "1", Content: "hi"}},
	}}
	svc := &Service{backends: []Backend{first, second}}
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("expected fallback result, got %#v", resp.GetResults())
	}
	if first.callCount != 1 || second.callCount != 1 {
		t.Fatalf("unexpected call counts warp=%d redis=%d", first.callCount, second.callCount)
	}
	if got := testutil.ToFloat64(metrics.RetrieverZeroHits.WithLabelValues("redissearch")); got != 0 {
		t.Fatalf("expected zero-hit metric untouched for fallback success, got %v", got)
	}
	if got := testutil.ToFloat64(metrics.RetrieverFallbacks.WithLabelValues("warp", "redissearch", "zero_results")); got != 1 {
		t.Fatalf("expected fallback metric to record zero-results hop, got %v", got)
	}
	if got := testutil.ToFloat64(metrics.RetrieverSuccesses.WithLabelValues("redissearch")); got != 1 {
		t.Fatalf("expected success metric for redissearch, got %v", got)
	}
}

func TestRetrieveFallsBackOnError(t *testing.T) {
	metrics.RetrieverZeroHits.Reset()
	metrics.RetrieverFallbacks.Reset()
	metrics.RetrieverSuccesses.Reset()
	first := &stubBackend{name: "warp", err: errors.New("boom")}
	second := &stubBackend{name: "redissearch", result: &SearchResult{Documents: []*pb.Document{{DocId: "1"}}}}
	svc := &Service{backends: []Backend{first, second}}
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hi", TopK: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("expected fallback result, got %#v", resp.GetResults())
	}
	if first.callCount != 1 || second.callCount != 1 {
		t.Fatalf("unexpected call counts warp=%d redis=%d", first.callCount, second.callCount)
	}
	if got := testutil.ToFloat64(metrics.RetrieverFallbacks.WithLabelValues("warp", "redissearch", "error")); got != 1 {
		t.Fatalf("expected fallback metric to record error hop, got %v", got)
	}
	if got := testutil.ToFloat64(metrics.RetrieverSuccesses.WithLabelValues("redissearch")); got != 1 {
		t.Fatalf("expected success metric for redissearch, got %v", got)
	}
}
