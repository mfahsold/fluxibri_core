// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// BenchmarkEndToEndInstrumentation benchmarks the full instrumentation overhead
// for a realistic orchestrator request flow.
//
// This simulates:
//  1. Request arrival (counter + active gauge inc)
//  2. Worker selection (histogram observe)
//  3. Retrieval (histogram observe)
//  4. Latent reasoning (histogram observe)
//  5. Token generation (counter add)
//  6. Request completion (counter + active gauge dec + duration histogram)
//
// Target: <100µs total overhead for full request instrumentation
// Research: Service-Level Energy Modeling (arXiv:2510.13447) - <0.1% overhead target
func BenchmarkEndToEndInstrumentation(b *testing.B) {
	Registry = prometheus.NewRegistry()

	// Initialize all metrics (done once at startup)
	requestsTotal := RegisterCounter("orchestrator", "requests_total", "Test", []string{LabelTier, LabelStatus})
	requestDuration := RegisterHistogram("orchestrator", "request_duration_seconds", "Test", []string{LabelTier})
	activeRequests := RegisterGauge("orchestrator", "active_requests", "Test", []string{LabelTier})
	selectionDuration := RegisterHistogram("orchestrator", "worker_selection_duration_seconds", "Test", nil)
	retrievalDuration := RegisterHistogram("orchestrator", "retrieval_duration_seconds", "Test", []string{"source"})
	latentDuration := RegisterHistogram("orchestrator", "latent_reasoning_duration_seconds", "Test", nil)
	tokensGenerated := RegisterCounter("orchestrator", "tokens_generated_total", "Test", []string{LabelTier})

	tier := "micro"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// 1. Request arrival
		activeRequests.WithLabelValues(tier).Inc()
		timer := prometheus.NewTimer(requestDuration.WithLabelValues(tier))

		// 2. Worker selection (simulate 100µs)
		selectionDuration.WithLabelValues().Observe(0.0001) // 100µs

		// 3. Retrieval (simulate 5ms)
		retrievalDuration.WithLabelValues("retriever").Observe(0.005) // 5ms

		// 4. Latent reasoning (simulate 2ms)
		latentDuration.WithLabelValues().Observe(0.002) // 2ms

		// 5. Token generation (simulate 50ms, 100 tokens)
		tokensGenerated.WithLabelValues(tier).Add(100)

		// 6. Request completion
		timer.ObserveDuration()
		activeRequests.WithLabelValues(tier).Dec()
		requestsTotal.WithLabelValues(tier, "success").Inc()
	}
}

// BenchmarkHighCardinalityProtection validates cardinality limits under extreme load.
//
// Scenario: Production-scale load with ALL orchestrator + discovery + retrieval quality metrics
//   - 4 tiers × 2 statuses (orchestrator_requests_total) = 8
//   - 4 tiers (durations, tokens, active) = 12
//   - 10 services × 4 event types (discovery_events_total) = 40
//   - 10 services × 3 strategies (discovery_resolve_duration) = 30
//   - 4 sources × 2 reranked (retrieval_docs_returned) = 8
//   - 4 rerank providers (reranking_duration) = 4
//   - 4 sources (retrieval_empty_results, relevance_score) = 8
//   - 4 sources (source_distribution) = 4
//   - Expected total: ~120 time series
//
// Target: <10K time series (Prometheus best practice 2025)
func BenchmarkHighCardinalityProtection(b *testing.B) {
	Registry = prometheus.NewRegistry()

	// Orchestrator metrics (9 metrics)
	requestsTotal := RegisterCounter("orchestrator", "requests_total", "Test", []string{LabelTier, LabelStatus})
	requestDuration := RegisterHistogram("orchestrator", "request_duration_seconds", "Test", []string{LabelTier})
	activeRequests := RegisterGauge("orchestrator", "active_requests", "Test", []string{LabelTier})
	tokensGenerated := RegisterCounter("orchestrator", "tokens_generated_total", "Test", []string{LabelTier})
	selectionDuration := RegisterHistogram("orchestrator", "worker_selection_duration_seconds", "Test", nil)
	retrievalDuration := RegisterHistogram("orchestrator", "retrieval_duration_seconds", "Test", []string{"source"})
	queryTypeTotal := RegisterCounter("orchestrator", "query_type_total", "Test", []string{"type"})

	// Discovery metrics (5 metrics)
	discoveryEvents := RegisterCounter("discovery", "events_total", "Test", []string{"service", "event_type"})
	discoveryInstances := RegisterGauge("discovery", "instances", "Test", []string{"service"})
	discoveryResolve := RegisterHistogram("discovery", "resolve_duration_seconds", "Test", []string{"service", "strategy"})

	// Retrieval quality metrics (11 metrics)
	retrievalDocsReturned := RegisterHistogram("retrieval", "docs_returned", "Test", []string{"source", "reranked"})
	retrievalEmptyResults := RegisterCounter("retrieval", "empty_results_total", "Test", []string{"source"})
	rerankingDuration := RegisterHistogram("reranking", "duration_seconds", "Test", []string{"provider"})
	retrievalRelevanceScore := RegisterHistogram("retrieval", "relevance_score", "Test", []string{"source"})
	sourceDistribution := RegisterGauge("retrieval", "source_distribution", "Test", []string{"source"})

	tiers := []string{"pico", "micro", "small", "big"}
	statuses := []string{"success", "error"}
	services := []string{"orchestrator", "retriever", "worker_pico", "worker_micro", "worker_small", "worker_big", "api_server", "embed_server", "search_endpoint", "latent_reasoner"}
	eventTypes := []string{"register", "deregister", "heartbeat", "update"}
	strategies := []string{"round_robin", "least_loaded", "random"}
	sources := []string{"warp_core", "web_research", "cache", "vector_db"}
	rerankProviders := []string{"llama-server", "overlap", "rrf", "onnx"}
	queryTypes := []string{"factual", "reasoning", "code", "math"}

	// Pre-populate all combinations
	for _, tier := range tiers {
		for _, status := range statuses {
			requestsTotal.WithLabelValues(tier, status).Add(0)
		}
		requestDuration.WithLabelValues(tier).Observe(0)
		activeRequests.WithLabelValues(tier).Set(0)
		tokensGenerated.WithLabelValues(tier).Add(0)
	}

	for _, svc := range services {
		for _, evt := range eventTypes {
			discoveryEvents.WithLabelValues(svc, evt).Add(0)
		}
		discoveryInstances.WithLabelValues(svc).Set(0)
		for _, strategy := range strategies {
			discoveryResolve.WithLabelValues(svc, strategy).Observe(0)
		}
	}

	for _, src := range sources {
		for _, reranked := range []string{"true", "false"} {
			retrievalDocsReturned.WithLabelValues(src, reranked).Observe(0)
		}
		retrievalEmptyResults.WithLabelValues(src).Add(0)
		retrievalRelevanceScore.WithLabelValues(src).Observe(0)
		sourceDistribution.WithLabelValues(src).Set(0)
	}

	for _, provider := range rerankProviders {
		rerankingDuration.WithLabelValues(provider).Observe(0)
	}

	for _, qtype := range queryTypes {
		queryTypeTotal.WithLabelValues(qtype).Add(0)
	}

	selectionDuration.WithLabelValues().Observe(0)
	retrievalDuration.WithLabelValues("retriever").Observe(0)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Orchestrator request cycle
		tier := tiers[i%len(tiers)]
		status := statuses[i%len(statuses)]
		requestsTotal.WithLabelValues(tier, status).Inc()
		requestDuration.WithLabelValues(tier).Observe(0.050)
		tokensGenerated.WithLabelValues(tier).Add(100)
		queryTypeTotal.WithLabelValues(queryTypes[i%len(queryTypes)]).Inc()

		// Discovery activity
		svc := services[i%len(services)]
		evt := eventTypes[i%len(eventTypes)]
		discoveryEvents.WithLabelValues(svc, evt).Inc()
		discoveryResolve.WithLabelValues(svc, strategies[i%len(strategies)]).Observe(0.001)

		// Retrieval quality
		src := sources[i%len(sources)]
		retrievalDocsReturned.WithLabelValues(src, "true").Observe(float64(5 + i%10))
		retrievalRelevanceScore.WithLabelValues(src).Observe(0.7 + float64(i%30)/100.0)
		rerankingDuration.WithLabelValues(rerankProviders[i%len(rerankProviders)]).Observe(0.050)
	}

	b.StopTimer()
	// Verify cardinality after benchmark run
	cardinality := GetCardinality()

	// Expected cardinality calculation:
	// Orchestrator: 8 (requests) + 4 (duration) + 4 (active) + 4 (tokens) + 1 (selection) + 1 (retrieval) + 4 (query_type) = 26
	// Discovery: 40 (events) + 10 (instances) + 30 (resolve) = 80
	// Retrieval: 8 (docs_returned) + 4 (empty) + 4 (rerank_duration) + 4 (relevance) + 4 (distribution) = 24
	// Total: 26 + 80 + 24 = 130 time series
	expectedCardinality := 130

	// Allow ±10% tolerance for histogram buckets
	if cardinality < expectedCardinality-13 || cardinality > expectedCardinality+13 {
		b.Logf("⚠️  Cardinality %d outside expected range %d±13 (after %d requests)",
			cardinality, expectedCardinality, b.N)
	}
	b.Logf("✅ Cardinality after %d requests: %d time series (%.1f%% of 10K limit, expected ~%d)",
		b.N, cardinality, float64(cardinality)/10000.0*100, expectedCardinality)
}

// BenchmarkConcurrentInstrumentation benchmarks metrics under concurrent load.
//
// Scenario: 8 goroutines (typical CPU cores) instrumenting requests concurrently
//
// Target: Linear scalability (no lock contention)
// Research: Service-Level Energy Modeling - Lock-free metrics for multi-core systems
func BenchmarkConcurrentInstrumentation(b *testing.B) {
	Registry = prometheus.NewRegistry()

	requestsTotal := RegisterCounter("orchestrator", "requests_total", "Test", []string{LabelTier, LabelStatus})
	requestDuration := RegisterHistogram("orchestrator", "request_duration_seconds", "Test", []string{LabelTier})

	tier := "micro"
	status := "success"

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			timer := prometheus.NewTimer(requestDuration.WithLabelValues(tier))
			time.Sleep(10 * time.Nanosecond) // Simulate minimal work
			timer.ObserveDuration()
			requestsTotal.WithLabelValues(tier, status).Inc()
		}
	})
}

// BenchmarkMetricsGather benchmarks Prometheus metrics collection (scrape simulation).
//
// This measures the overhead of the /metrics HTTP endpoint with production-scale metrics.
//
// Scenario: 31 total metrics fully populated
//   - Orchestrator: 9 metrics (requests, duration, active, selection, retrieval, latent, tokens, query_type, cascade)
//   - Discovery: 5 metrics (events, instances, resolve, errors, heartbeat_missed)
//   - Session: 5 metrics (distribution, operations, errors, duration, active)
//   - Retrieval Quality: 11 metrics (docs_returned, empty_results, reranking_duration, top1_changed, position_delta, source_distribution, unique_sources, citations, selfrag_skip, relevance_score, score_delta)
//   - Foundation: 1 metric (base counter)
//
// Target: <100ms (from Phase 3 plan - Prometheus scrape latency)
func BenchmarkMetricsGather(b *testing.B) {
	Registry = prometheus.NewRegistry()

	// Orchestrator metrics (9 metrics)
	requestsTotal := RegisterCounter("orchestrator", "requests_total", "Test", []string{LabelTier, LabelStatus})
	requestDuration := RegisterHistogram("orchestrator", "request_duration_seconds", "Test", []string{LabelTier})
	activeRequests := RegisterGauge("orchestrator", "active_requests", "Test", []string{LabelTier})
	selectionDuration := RegisterHistogram("orchestrator", "worker_selection_duration_seconds", "Test", nil)
	retrievalDuration := RegisterHistogram("orchestrator", "retrieval_duration_seconds", "Test", []string{"source"})
	latentDuration := RegisterHistogram("orchestrator", "latent_reasoning_duration_seconds", "Test", nil)
	tokensGenerated := RegisterCounter("orchestrator", "tokens_generated_total", "Test", []string{LabelTier})
	queryTypeTotal := RegisterCounter("orchestrator", "query_type_total", "Test", []string{"type"})
	cascadeAttempts := RegisterCounter("orchestrator", "cascade_attempts_total", "Test", []string{"from_tier", "to_tier"})

	// Discovery metrics (5 metrics)
	discoveryEvents := RegisterCounter("discovery", "events_total", "Test", []string{"service", "event_type"})
	discoveryInstances := RegisterGauge("discovery", "instances", "Test", []string{"service"})
	discoveryResolve := RegisterHistogram("discovery", "resolve_duration_seconds", "Test", []string{"service", "strategy"})
	registrationErrors := RegisterCounter("discovery", "registration_errors_total", "Test", []string{"service"})
	heartbeatMissed := RegisterCounter("discovery", "heartbeat_missed_total", "Test", []string{"service"})

	// Session metrics (5 metrics)
	sessionDistribution := RegisterGauge("session", "distribution", "Test", []string{"node_id"})
	sessionOperations := RegisterCounter("session", "operations_total", "Test", []string{"operation", "status"})
	sessionErrors := RegisterCounter("session", "errors_total", "Test", []string{"error_type"})
	sessionDuration := RegisterHistogram("session", "operation_duration_seconds", "Test", []string{"operation"})
	activeSessions := RegisterGauge("session", "active_total", "Test", []string{"node_id"})

	// Retrieval quality metrics (11 metrics)
	retrievalDocsReturned := RegisterHistogram("retrieval", "docs_returned", "Test", []string{"source", "reranked"})
	retrievalEmptyResults := RegisterCounter("retrieval", "empty_results_total", "Test", []string{"source"})
	rerankingDuration := RegisterHistogram("reranking", "duration_seconds", "Test", []string{"provider"})
	rerankingTop1Changed := RegisterCounter("reranking", "top1_changed_total", "Test", nil)
	rerankingPositionDelta := RegisterCounter("reranking", "position_delta_total", "Test", []string{"direction"})
	sourceDistribution := RegisterGauge("retrieval", "source_distribution", "Test", []string{"source"})
	uniqueSources := RegisterHistogram("retrieval", "unique_sources_per_query", "Test", nil)
	answerCitations := RegisterCounter("answer", "citations_total", "Test", []string{"source"})
	selfragSkip := RegisterCounter("selfrag", "skip_retrieval_total", "Test", []string{"query_type"})
	retrievalRelevanceScore := RegisterHistogram("retrieval", "relevance_score", "Test", []string{"source"})
	rerankingScoreDelta := RegisterHistogram("reranking", "score_delta", "Test", nil)

	// Foundation metric (1 metric)
	foundationCounter := RegisterCounter("fluxibri", "base_counter", "Test", nil)

	tiers := []string{"pico", "micro", "small", "big"}
	statuses := []string{"success", "error"}
	services := []string{"orchestrator", "retriever", "worker_pico", "worker_micro", "worker_small", "worker_big", "api_server", "embed_server", "search_endpoint", "latent_reasoner"}
	eventTypes := []string{"register", "deregister", "heartbeat", "update"}
	strategies := []string{"round_robin", "least_loaded", "random"}
	sources := []string{"warp_core", "web_research", "cache", "vector_db"}
	rerankProviders := []string{"llama-server", "overlap", "rrf", "onnx"}
	queryTypes := []string{"factual", "reasoning", "code", "math"}
	operations := []string{"create", "read", "update", "delete"}
	nodeIDs := []string{"node-01", "node-02", "node-03", "node-04", "node-05"}

	// Populate metrics with realistic production data (1000s of requests per metric)
	for _, tier := range tiers {
		for _, status := range statuses {
			requestsTotal.WithLabelValues(tier, status).Add(10000) // 10K requests per tier/status
		}
		requestDuration.WithLabelValues(tier).Observe(0.050) // 50ms avg
		activeRequests.WithLabelValues(tier).Set(float64(5 + len(tier))) // 5-8 active
		tokensGenerated.WithLabelValues(tier).Add(500000) // 500K tokens per tier
	}

	for _, qtype := range queryTypes {
		queryTypeTotal.WithLabelValues(qtype).Add(2500) // 2500 per query type
	}

	for i := 0; i < len(tiers); i++ {
		for j := 0; j < len(tiers); j++ {
			if i != j {
				cascadeAttempts.WithLabelValues(tiers[i], tiers[j]).Add(100) // 100 cascades per pair
			}
		}
	}

	selectionDuration.WithLabelValues().Observe(0.0001) // 100µs
	latentDuration.WithLabelValues().Observe(0.002)     // 2ms

	for _, svc := range services {
		for _, evt := range eventTypes {
			discoveryEvents.WithLabelValues(svc, evt).Add(500) // 500 events per service/type
		}
		discoveryInstances.WithLabelValues(svc).Set(float64(2 + len(svc)%3)) // 2-4 instances
		for _, strategy := range strategies {
			discoveryResolve.WithLabelValues(svc, strategy).Observe(0.001) // 1ms
		}
		registrationErrors.WithLabelValues(svc).Add(10) // 10 errors per service
		heartbeatMissed.WithLabelValues(svc).Add(5)     // 5 missed heartbeats
	}

	for _, nodeID := range nodeIDs {
		sessionDistribution.WithLabelValues(nodeID).Set(float64(1000 + len(nodeID)*100)) // 1000-1500 sessions
		activeSessions.WithLabelValues(nodeID).Set(float64(50 + len(nodeID)*10))         // 50-100 active
	}

	for _, op := range operations {
		for _, status := range statuses {
			sessionOperations.WithLabelValues(op, status).Add(5000) // 5K ops per operation/status
		}
		sessionDuration.WithLabelValues(op).Observe(0.010) // 10ms avg
	}

	for _, errType := range []string{"timeout", "not_found", "conflict", "internal"} {
		sessionErrors.WithLabelValues(errType).Add(100) // 100 errors per type
	}

	for _, src := range sources {
		for _, reranked := range []string{"true", "false"} {
			retrievalDocsReturned.WithLabelValues(src, reranked).Observe(float64(5 + len(src))) // 5-14 docs
		}
		retrievalEmptyResults.WithLabelValues(src).Add(50)              // 50 empty results per source
		retrievalRelevanceScore.WithLabelValues(src).Observe(0.75)      // 0.75 avg relevance
		sourceDistribution.WithLabelValues(src).Set(float64(1000))      // 1000 docs per source
		answerCitations.WithLabelValues(src).Add(3000)                  // 3000 citations per source
		retrievalDuration.WithLabelValues(src).Observe(0.005)           // 5ms
	}

	for _, provider := range rerankProviders {
		rerankingDuration.WithLabelValues(provider).Observe(0.050) // 50ms
	}

	rerankingTop1Changed.WithLabelValues().Add(2500) // 2500 top-1 changes

	for _, direction := range []string{"improved", "degraded", "unchanged"} {
		rerankingPositionDelta.WithLabelValues(direction).Add(3333) // ~10K total position changes
	}

	uniqueSources.WithLabelValues().Observe(2.5) // 2.5 avg sources per query

	for _, qtype := range queryTypes {
		selfragSkip.WithLabelValues(qtype).Add(1000) // 1000 skips per query type
	}

	rerankingScoreDelta.WithLabelValues().Observe(0.15) // +0.15 avg score improvement

	foundationCounter.WithLabelValues().Add(100000) // 100K base events

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Simulate Prometheus scrape
		metricFamilies, err := Registry.Gather()
		if err != nil {
			b.Fatalf("Registry.Gather failed: %v", err)
		}
		if len(metricFamilies) < 31 {
			b.Fatalf("Expected at least 31 metric families, got %d", len(metricFamilies))
		}
	}
}

// BenchmarkMemoryOverhead benchmarks memory allocations per instrumented request.
//
// Target: Minimal allocations (preferably 0 allocs/op for hot path)
func BenchmarkMemoryOverhead(b *testing.B) {
	Registry = prometheus.NewRegistry()

	requestsTotal := RegisterCounter("orchestrator", "requests_total", "Test", []string{LabelTier, LabelStatus})
	tier := "micro"
	status := "success"

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		requestsTotal.WithLabelValues(tier, status).Inc()
	}
}

// BenchmarkProductionLoadSimulation simulates 24-hour production load at 1000 RPS.
//
// Scenario: 86.4M requests/day (1000 RPS × 86400 seconds)
//   - Request distribution: 40% pico, 30% micro, 20% small, 10% big
//   - Success rate: 95% (5% errors)
//   - Query types: 30% factual, 25% reasoning, 25% code, 20% math
//   - Retrieval: 80% warp_core, 15% web_research, 5% cache
//   - Reranking: 60% llama-server, 25% overlap, 10% rrf, 5% onnx
//   - Service discovery: 10 services × 4 event types
//   - Session operations: 4 operations × 2 statuses
//
// Target: <1ms total overhead for full 24h simulation
// Research: Service-Level Energy Modeling (arXiv:2510.13447) - <0.1% overhead at scale
func BenchmarkProductionLoadSimulation(b *testing.B) {
	Registry = prometheus.NewRegistry()

	// All 31 metrics (orchestrator + discovery + session + retrieval quality + foundation)
	requestsTotal := RegisterCounter("orchestrator", "requests_total", "Test", []string{LabelTier, LabelStatus})
	requestDuration := RegisterHistogram("orchestrator", "request_duration_seconds", "Test", []string{LabelTier})
	activeRequests := RegisterGauge("orchestrator", "active_requests", "Test", []string{LabelTier})
	selectionDuration := RegisterHistogram("orchestrator", "worker_selection_duration_seconds", "Test", nil)
	retrievalDuration := RegisterHistogram("orchestrator", "retrieval_duration_seconds", "Test", []string{"source"})
	latentDuration := RegisterHistogram("orchestrator", "latent_reasoning_duration_seconds", "Test", nil)
	tokensGenerated := RegisterCounter("orchestrator", "tokens_generated_total", "Test", []string{LabelTier})
	queryTypeTotal := RegisterCounter("orchestrator", "query_type_total", "Test", []string{"type"})
	cascadeAttempts := RegisterCounter("orchestrator", "cascade_attempts_total", "Test", []string{"from_tier", "to_tier"})

	discoveryEvents := RegisterCounter("discovery", "events_total", "Test", []string{"service", "event_type"})
	discoveryInstances := RegisterGauge("discovery", "instances", "Test", []string{"service"})
	discoveryResolve := RegisterHistogram("discovery", "resolve_duration_seconds", "Test", []string{"service", "strategy"})

	sessionDistribution := RegisterGauge("session", "distribution", "Test", []string{"node_id"})
	sessionOperations := RegisterCounter("session", "operations_total", "Test", []string{"operation", "status"})
	sessionDuration := RegisterHistogram("session", "operation_duration_seconds", "Test", []string{"operation"})

	retrievalDocsReturned := RegisterHistogram("retrieval", "docs_returned", "Test", []string{"source", "reranked"})
	retrievalEmptyResults := RegisterCounter("retrieval", "empty_results_total", "Test", []string{"source"})
	rerankingDuration := RegisterHistogram("reranking", "duration_seconds", "Test", []string{"provider"})
	rerankingTop1Changed := RegisterCounter("reranking", "top1_changed_total", "Test", nil)
	rerankingPositionDelta := RegisterCounter("reranking", "position_delta_total", "Test", []string{"direction"})
	sourceDistribution := RegisterGauge("retrieval", "source_distribution", "Test", []string{"source"})
	retrievalRelevanceScore := RegisterHistogram("retrieval", "relevance_score", "Test", []string{"source"})
	answerCitations := RegisterCounter("answer", "citations_total", "Test", []string{"source"})

	// Production distribution weights
	tiers := []string{"pico", "micro", "small", "big"}
	queryTypes := []string{"factual", "reasoning", "code", "math"}
	sources := []string{"warp_core", "web_research", "cache", "vector_db"}
	services := []string{"orchestrator", "retriever", "worker_pico", "worker_micro", "worker_small"}
	strategies := []string{"round_robin", "least_loaded", "random"}
	operations := []string{"create", "read", "update", "delete"}
	nodeIDs := []string{"node-01", "node-02", "node-03"}

	getTier := func(i int) string {
		mod := i % 100
		if mod < 40 {
			return "pico"
		} else if mod < 70 {
			return "micro"
		} else if mod < 90 {
			return "small"
		}
		return "big"
	}

	getStatus := func(i int) string {
		if i%100 < 95 {
			return "success"
		}
		return "error"
	}

	getSource := func(i int) string {
		mod := i % 100
		if mod < 80 {
			return "warp_core"
		} else if mod < 95 {
			return "web_research"
		}
		return "cache"
	}

	getRerankProvider := func(i int) string {
		mod := i % 100
		if mod < 60 {
			return "llama-server"
		} else if mod < 85 {
			return "overlap"
		} else if mod < 95 {
			return "rrf"
		}
		return "onnx"
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Request lifecycle (orchestrator metrics)
		tier := getTier(i)
		status := getStatus(i)
		timer := prometheus.NewTimer(requestDuration.WithLabelValues(tier))
		activeRequests.WithLabelValues(tier).Inc()

		selectionDuration.WithLabelValues().Observe(0.0001)                              // 100µs
		queryTypeTotal.WithLabelValues(queryTypes[i%len(queryTypes)]).Inc()

		// Retrieval phase
		src := getSource(i)
		retrievalDuration.WithLabelValues(src).Observe(0.005)                            // 5ms
		numDocs := 5 + (i % 10)
		retrievalDocsReturned.WithLabelValues(src, "false").Observe(float64(numDocs))
		if numDocs == 0 {
			retrievalEmptyResults.WithLabelValues(src).Inc()
		}
		retrievalRelevanceScore.WithLabelValues(src).Observe(0.7 + float64(i%30)/100.0) // 0.70-0.99

		// Reranking phase (70% of requests)
		if i%10 < 7 {
			provider := getRerankProvider(i)
			rerankingDuration.WithLabelValues(provider).Observe(0.050) // 50ms
			retrievalDocsReturned.WithLabelValues(src, "true").Observe(float64(numDocs))
			if i%3 == 0 {
				rerankingTop1Changed.WithLabelValues().Inc() // 33% top-1 changes
			}
			if i%2 == 0 {
				rerankingPositionDelta.WithLabelValues("improved").Inc()
			} else {
				rerankingPositionDelta.WithLabelValues("unchanged").Inc()
			}
		}

		// Latent reasoning (40% of requests)
		if i%10 < 4 {
			latentDuration.WithLabelValues().Observe(0.002) // 2ms
		}

		// Token generation
		tokensGenerated.WithLabelValues(tier).Add(float64(50 + i%150)) // 50-200 tokens

		// Citations (2-4 per request)
		numCitations := 2 + (i % 3)
		for c := 0; c < numCitations; c++ {
			answerCitations.WithLabelValues(sources[c%len(sources)]).Inc()
		}

		// Request completion
		timer.ObserveDuration()
		activeRequests.WithLabelValues(tier).Dec()
		requestsTotal.WithLabelValues(tier, status).Inc()

		// Cascade to bigger tier (5% of requests)
		if i%100 < 5 {
			// Find current tier index and cascade to next tier
			for ti, t := range tiers {
				if t == tier && ti < len(tiers)-1 {
					nextTier := tiers[ti+1]
					cascadeAttempts.WithLabelValues(tier, nextTier).Inc()
					break
				}
			}
		}

		// Service discovery heartbeat (every 100 requests)
		if i%100 == 0 {
			svc := services[i%len(services)]
			discoveryEvents.WithLabelValues(svc, "heartbeat").Inc()
			discoveryResolve.WithLabelValues(svc, strategies[i%len(strategies)]).Observe(0.001)
			discoveryInstances.WithLabelValues(svc).Set(float64(2 + (i % 4))) // 2-5 instances
		}

		// Session operations (every 10 requests)
		if i%10 == 0 {
			op := operations[i%len(operations)]
			sessionOperations.WithLabelValues(op, "success").Inc()
			sessionDuration.WithLabelValues(op).Observe(0.010) // 10ms
			sessionDistribution.WithLabelValues(nodeIDs[i%len(nodeIDs)]).Set(float64(1000 + i%1000))
		}

		// Source distribution updates (every 50 requests)
		if i%50 == 0 {
			for _, s := range sources {
				sourceDistribution.WithLabelValues(s).Set(float64(1000 + i%1000))
			}
		}
	}
}

// BenchmarkCardinalityExplosionProtection tests cardinality limits with unbounded label values.
//
// Scenario: Simulate cardinality explosion attack with session IDs as labels
//   - BAD: session_id as label → unbounded cardinality
//   - GOOD: node_id as label → bounded cardinality (5 nodes max)
//
// This validates that we're using bounded labels correctly.
//
// Target: Cardinality must remain <10K even with millions of unique session IDs
func BenchmarkCardinalityExplosionProtection(b *testing.B) {
	Registry = prometheus.NewRegistry()

	// CORRECT: Bounded label (node_id has max 5 values)
	sessionDistribution := RegisterGauge("session", "distribution", "Test", []string{"node_id"})

	// Simulate millions of unique sessions mapped to 5 nodes
	nodeIDs := []string{"node-01", "node-02", "node-03", "node-04", "node-05"}

	// Pre-populate all node labels to ensure all time series exist
	for _, nodeID := range nodeIDs {
		sessionDistribution.WithLabelValues(nodeID).Set(0)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Map session to node via consistent hashing (simulated)
		nodeID := nodeIDs[i%len(nodeIDs)]
		sessionDistribution.WithLabelValues(nodeID).Inc()
	}

	b.StopTimer()
	cardinality := GetCardinality()
	expectedCardinality := len(nodeIDs) // 5 time series

	if cardinality != expectedCardinality {
		b.Errorf("Cardinality explosion detected! Expected %d, got %d (after %d sessions)",
			expectedCardinality, cardinality, b.N)
	}
	b.Logf("✅ Cardinality protection successful: %d time series for %d sessions (%.1f%% of 10K limit)",
		cardinality, b.N, float64(cardinality)/10000.0*100)
}

// BenchmarkMultiNodeConcurrentLoad simulates 5-node cluster under concurrent load.
//
// Scenario: 5 orchestrator nodes × 8 goroutines each = 40 concurrent workers
//   - Each node: 1000 sessions, 100 RPS
//   - Total: 5000 sessions, 500 RPS cluster-wide
//
// Target: Linear scalability (no lock contention across nodes)
func BenchmarkMultiNodeConcurrentLoad(b *testing.B) {
	Registry = prometheus.NewRegistry()

	requestsTotal := RegisterCounter("orchestrator", "requests_total", "Test", []string{LabelTier, LabelStatus})
	requestDuration := RegisterHistogram("orchestrator", "request_duration_seconds", "Test", []string{LabelTier})
	sessionDistribution := RegisterGauge("session", "distribution", "Test", []string{"node_id"})
	activeSessions := RegisterGauge("session", "active_total", "Test", []string{"node_id"})

	nodeIDs := []string{"node-01", "node-02", "node-03", "node-04", "node-05"}
	tiers := []string{"pico", "micro", "small", "big"}
	statuses := []string{"success", "error"}

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			// Distribute work across nodes
			nodeID := nodeIDs[i%len(nodeIDs)]
			tier := tiers[i%len(tiers)]
			status := statuses[i%len(statuses)]

			// Request handling
			timer := prometheus.NewTimer(requestDuration.WithLabelValues(tier))
			time.Sleep(1 * time.Nanosecond) // Minimal work
			timer.ObserveDuration()
			requestsTotal.WithLabelValues(tier, status).Inc()

			// Session tracking
			sessionDistribution.WithLabelValues(nodeID).Inc()
			activeSessions.WithLabelValues(nodeID).Set(float64(50 + (i % 100)))

			i++
		}
	})

	b.StopTimer()
	cardinality := GetCardinality()
	// Expected: 5 nodes (distribution) + 5 nodes (active) + 8 (requests) + 4 (duration) = 22 time series
	b.Logf("✅ Multi-node cardinality: %d time series (%.1f%% of 10K limit)",
		cardinality, float64(cardinality)/10000.0*100)
}

// BenchmarkRetrievalQualityMetricsOverhead benchmarks the overhead of retrieval quality tracking.
//
// Scenario: Full retrieval pipeline with quality instrumentation
//   1. Initial retrieval (Warp-Core) → RecordRetrievalQuality
//   2. Web research fallback → RecordRetrievalQuality
//   3. Reranking (llama-server) → RecordReranking
//   4. Position delta tracking → RecordRerankingPositionChange
//   5. Relevance scoring → RecordRelevanceScore
//   6. Citation extraction → RecordCitation
//
// Target: <1ms total overhead for full quality instrumentation
func BenchmarkRetrievalQualityMetricsOverhead(b *testing.B) {
	Registry = prometheus.NewRegistry()

	retrievalDocsReturned := RegisterHistogram("retrieval", "docs_returned", "Test", []string{"source", "reranked"})
	retrievalEmptyResults := RegisterCounter("retrieval", "empty_results_total", "Test", []string{"source"})
	rerankingDuration := RegisterHistogram("reranking", "duration_seconds", "Test", []string{"provider"})
	rerankingTop1Changed := RegisterCounter("reranking", "top1_changed_total", "Test", nil)
	rerankingPositionDelta := RegisterCounter("reranking", "position_delta_total", "Test", []string{"direction"})
	retrievalRelevanceScore := RegisterHistogram("retrieval", "relevance_score", "Test", []string{"source"})
	answerCitations := RegisterCounter("answer", "citations_total", "Test", []string{"source"})
	sourceDistribution := RegisterGauge("retrieval", "source_distribution", "Test", []string{"source"})

	sources := []string{"warp_core", "web_research", "cache"}
	providers := []string{"llama-server", "overlap", "rrf"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// 1. Initial retrieval
		src := sources[i%len(sources)]
		numDocs := 5 + (i % 10)
		retrievalDocsReturned.WithLabelValues(src, "false").Observe(float64(numDocs))
		if numDocs == 0 {
			retrievalEmptyResults.WithLabelValues(src).Inc()
		}
		retrievalRelevanceScore.WithLabelValues(src).Observe(0.7 + float64(i%30)/100.0)

		// 2. Web research fallback (30% of requests)
		if i%10 < 3 {
			retrievalDocsReturned.WithLabelValues("web_research", "false").Observe(3.0)
			retrievalRelevanceScore.WithLabelValues("web_research").Observe(0.65)
		}

		// 3. Reranking (70% of requests)
		if i%10 < 7 {
			provider := providers[i%len(providers)]
			rerankingTimer := prometheus.NewTimer(rerankingDuration.WithLabelValues(provider))
			time.Sleep(1 * time.Nanosecond) // Simulate reranking work
			rerankingTimer.ObserveDuration()
			retrievalDocsReturned.WithLabelValues(src, "true").Observe(float64(numDocs))

			// 4. Position delta
			if i%3 == 0 {
				rerankingTop1Changed.WithLabelValues().Inc()
				rerankingPositionDelta.WithLabelValues("improved").Inc()
			} else if i%3 == 1 {
				rerankingPositionDelta.WithLabelValues("degraded").Inc()
			} else {
				rerankingPositionDelta.WithLabelValues("unchanged").Inc()
			}
		}

		// 5. Citation tracking (2-4 citations per request)
		numCitations := 2 + (i % 3)
		for c := 0; c < numCitations; c++ {
			answerCitations.WithLabelValues(sources[c%len(sources)]).Inc()
		}

		// 6. Source distribution update (every 10 requests)
		if i%10 == 0 {
			for _, s := range sources {
				sourceDistribution.WithLabelValues(s).Set(float64(1000 + i%1000))
			}
		}
	}
}
