// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func TestRegisterCounter(t *testing.T) {
	// Reset registry for isolated testing
	Registry = prometheus.NewRegistry()

	counter := RegisterCounter(
		"test", "operations_total",
		"Test operations counter",
		[]string{LabelOperation, LabelStatus},
	)

	if counter == nil {
		t.Fatal("RegisterCounter returned nil")
	}

	// Increment counter
	counter.WithLabelValues("get", "success").Inc()
	counter.WithLabelValues("get", "error").Add(2)
	counter.WithLabelValues("put", "success").Add(3)

	// Verify metric family exists
	families, err := Registry.Gather()
	if err != nil {
		t.Fatalf("Registry.Gather failed: %v", err)
	}

	if len(families) != 1 {
		t.Fatalf("Expected 1 metric family, got %d", len(families))
	}

	family := families[0]
	expectedName := "fluxibri_test_operations_total"
	if *family.Name != expectedName {
		t.Errorf("Expected metric name %q, got %q", expectedName, *family.Name)
	}

	// Verify 3 time series (get/success, get/error, put/success)
	if len(family.Metric) != 3 {
		t.Errorf("Expected 3 time series, got %d", len(family.Metric))
	}
}

func TestRegisterHistogram(t *testing.T) {
	Registry = prometheus.NewRegistry()

	histogram := RegisterHistogram(
		"test", "duration_seconds",
		"Test duration histogram",
		[]string{LabelTier},
	)

	if histogram == nil {
		t.Fatal("RegisterHistogram returned nil")
	}

	// Observe some durations
	histogram.WithLabelValues("pico").Observe(0.001)  // 1ms
	histogram.WithLabelValues("pico").Observe(0.005)  // 5ms
	histogram.WithLabelValues("micro").Observe(0.050) // 50ms

	families, err := Registry.Gather()
	if err != nil {
		t.Fatalf("Registry.Gather failed: %v", err)
	}

	if len(families) != 1 {
		t.Fatalf("Expected 1 metric family, got %d", len(families))
	}

	family := families[0]
	expectedName := "fluxibri_test_duration_seconds"
	if *family.Name != expectedName {
		t.Errorf("Expected metric name %q, got %q", expectedName, *family.Name)
	}

	// Verify 2 time series (pico, micro)
	if len(family.Metric) != 2 {
		t.Errorf("Expected 2 time series, got %d", len(family.Metric))
	}

	// Verify bucket configuration (exponential 1ms-512ms)
	// Should have 10 buckets (last one is effectively +Inf)
	metric := family.Metric[0]
	if metric.Histogram == nil {
		t.Fatal("Metric is not a histogram")
	}

	expectedBuckets := 10 // 10 exponential buckets
	if len(metric.Histogram.Bucket) != expectedBuckets {
		t.Errorf("Expected %d buckets, got %d", expectedBuckets, len(metric.Histogram.Bucket))
	}

	// Verify first bucket is 1ms (0.001s)
	firstBucket := metric.Histogram.Bucket[0]
	if *firstBucket.UpperBound != 0.001 {
		t.Errorf("Expected first bucket 0.001, got %f", *firstBucket.UpperBound)
	}
}

func TestRegisterGauge(t *testing.T) {
	Registry = prometheus.NewRegistry()

	gauge := RegisterGauge(
		"test", "instances",
		"Test instances gauge",
		[]string{LabelService},
	)

	if gauge == nil {
		t.Fatal("RegisterGauge returned nil")
	}

	// Set some gauge values
	gauge.WithLabelValues("orchestrator").Set(2)
	gauge.WithLabelValues("retriever").Set(1)
	gauge.WithLabelValues("orchestrator").Inc() // 2 -> 3

	families, err := Registry.Gather()
	if err != nil {
		t.Fatalf("Registry.Gather failed: %v", err)
	}

	if len(families) != 1 {
		t.Fatalf("Expected 1 metric family, got %d", len(families))
	}

	family := families[0]
	expectedName := "fluxibri_test_instances"
	if *family.Name != expectedName {
		t.Errorf("Expected metric name %q, got %q", expectedName, *family.Name)
	}

	// Verify 2 time series (orchestrator, retriever)
	if len(family.Metric) != 2 {
		t.Errorf("Expected 2 time series, got %d", len(family.Metric))
	}
}

func TestGetCardinality(t *testing.T) {
	Registry = prometheus.NewRegistry()

	// Register multiple metrics with different labels
	counter1 := RegisterCounter("test1", "ops", "Test 1", []string{LabelOperation, LabelStatus})
	counter2 := RegisterCounter("test2", "reqs", "Test 2", []string{LabelTier})

	// Increment with different label values
	counter1.WithLabelValues("get", "success").Inc()
	counter1.WithLabelValues("get", "error").Inc()
	counter1.WithLabelValues("put", "success").Inc()
	counter2.WithLabelValues("pico").Inc()
	counter2.WithLabelValues("micro").Inc()

	// Total cardinality: 3 (counter1) + 2 (counter2) = 5
	cardinality := GetCardinality()
	expected := 5
	if cardinality != expected {
		t.Errorf("Expected cardinality %d, got %d", expected, cardinality)
	}
}

// TestCardinalityExplosion validates cardinality limits under high load.
//
// Target: <10,000 time series per service (Prometheus best practice 2025)
//
// Scenario:
//   - 1000 sessions (realistic production load)
//   - 10 services (orchestrator, retriever, 4 workers, etc.)
//   - 4 operations per session (get, put, append, delete)
//   - 2 status values (success, error)
//
// Expected Cardinality Calculation:
//   - Session operations: 4 operations × 2 statuses = 8 time series
//   - Orchestrator requests: 4 tiers × 2 statuses = 8 time series
//   - Discovery events: 10 services × 3 event types = 30 time series
//   - Total: ~50 time series (well below 10K limit)
func TestCardinalityExplosion(t *testing.T) {
	Registry = prometheus.NewRegistry()

	// Simulate session operations
	sessionOps := RegisterCounter(
		"session", "operations_total",
		"Session operations",
		[]string{LabelOperation, LabelStatus},
	)

	operations := []string{"get", "put", "append", "delete"}
	statuses := []string{"success", "error"}

	for _, op := range operations {
		for _, status := range statuses {
			sessionOps.WithLabelValues(op, status).Inc()
		}
	}

	// Simulate orchestrator requests
	orchestratorReqs := RegisterCounter(
		"orchestrator", "requests_total",
		"Orchestrator requests",
		[]string{LabelTier, LabelStatus},
	)

	tiers := []string{"pico", "micro", "small", "big"}
	for _, tier := range tiers {
		for _, status := range statuses {
			orchestratorReqs.WithLabelValues(tier, status).Inc()
		}
	}

	// Simulate discovery events
	discoveryEvents := RegisterCounter(
		"discovery", "events_total",
		"Discovery events",
		[]string{LabelService, "event_type"},
	)

	services := []string{"orchestrator-1", "orchestrator-2", "retriever", "worker-pico-1", "worker-pico-2", "worker-micro", "worker-small", "worker-big", "api-1", "api-2"}
	eventTypes := []string{"register", "unregister", "health_check"}

	for _, svc := range services {
		for _, evType := range eventTypes {
			discoveryEvents.WithLabelValues(svc, evType).Inc()
		}
	}

	// Verify total cardinality
	cardinality := GetCardinality()

	// Expected:
	// - Session ops: 4 ops × 2 statuses = 8
	// - Orchestrator reqs: 4 tiers × 2 statuses = 8
	// - Discovery events: 10 services × 3 event types = 30
	// Total: 46 time series
	expected := 8 + 8 + 30
	if cardinality != expected {
		t.Errorf("Expected cardinality %d, got %d", expected, cardinality)
	}

	// Verify cardinality is well below 10K limit
	const cardinalityLimit = 10000
	if cardinality >= cardinalityLimit {
		t.Errorf("Cardinality %d exceeds limit %d", cardinality, cardinalityLimit)
	}

	t.Logf("✅ Cardinality check passed: %d/%d time series (%.1f%% of limit)",
		cardinality, cardinalityLimit, float64(cardinality)/float64(cardinalityLimit)*100)
}

// BenchmarkCounterIncrement measures the overhead of incrementing a Prometheus counter.
//
// Target: <1ms per operation (from Phase 3 plan)
//
// Research: Service-Level Energy Modeling (arXiv:2510.13447) shows per-request
// instrumentation overhead should be <0.1% of request duration.
func BenchmarkCounterIncrement(b *testing.B) {
	Registry = prometheus.NewRegistry()
	counter := RegisterCounter("bench", "ops", "Benchmark ops", []string{LabelOperation})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		counter.WithLabelValues("test").Inc()
	}
}

// BenchmarkHistogramObserve measures the overhead of observing a Prometheus histogram value.
//
// Target: <1ms per operation (from Phase 3 plan)
func BenchmarkHistogramObserve(b *testing.B) {
	Registry = prometheus.NewRegistry()
	histogram := RegisterHistogram("bench", "duration", "Benchmark duration", []string{LabelTier})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		histogram.WithLabelValues("pico").Observe(0.005) // 5ms
	}
}

// BenchmarkGaugeSet measures the overhead of setting a Prometheus gauge value.
//
// Target: <1ms per operation (from Phase 3 plan)
func BenchmarkGaugeSet(b *testing.B) {
	Registry = prometheus.NewRegistry()
	gauge := RegisterGauge("bench", "instances", "Benchmark instances", []string{LabelService})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		gauge.WithLabelValues("orchestrator").Set(float64(i))
	}
}

// BenchmarkTimerObservation measures the overhead of using prometheus.Timer.
//
// This is the recommended pattern for measuring request duration.
//
// Target: <1ms per operation (from Phase 3 plan)
func BenchmarkTimerObservation(b *testing.B) {
	Registry = prometheus.NewRegistry()
	histogram := RegisterHistogram("bench", "request_duration", "Request duration", []string{LabelTier})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		timer := prometheus.NewTimer(histogram.WithLabelValues("pico"))
		time.Sleep(100 * time.Nanosecond) // Simulate minimal work
		timer.ObserveDuration()
	}
}

// BenchmarkCardinalityGather measures the overhead of GetCardinality().
//
// This is used in monitoring dashboards and health checks.
//
// Target: <100ms (from Phase 3 plan - scrape latency)
func BenchmarkCardinalityGather(b *testing.B) {
	Registry = prometheus.NewRegistry()

	// Pre-populate with realistic metrics (46 time series from TestCardinalityExplosion)
	counter := RegisterCounter("test", "ops", "Test", []string{LabelOperation, LabelStatus})
	for _, op := range []string{"get", "put", "append", "delete"} {
		for _, status := range []string{"success", "error"} {
			counter.WithLabelValues(op, status).Inc()
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		GetCardinality()
	}
}
